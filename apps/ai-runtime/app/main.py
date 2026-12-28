"""FastAPI application factory for FALA internal AI Runtime."""

from __future__ import annotations

import time
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager

import httpx
from fastapi import APIRouter, FastAPI, Request, Response, status
from fastapi.responses import JSONResponse

from app.adapters.base import AdapterError, AdapterTimeoutError, RetryPolicy
from app.adapters.factory import get_adapter
from app.config import Settings
from app.evolution_detector import detect_evolution_proposals_fail_open
from app.expression_parser import extract_expression
from app.logging_config import configure_logging
from app.memory_extractor import extract_memory_candidates_fail_open
from app.schemas import (
    ChatCompleteRequest,
    ChatCompleteResponse,
    EvolutionProposal,
    MemoryCandidate,
    ProviderTestRequest,
    ProviderTestResponse,
)
from app.security import INTERNAL_TOKEN_HEADER, is_valid_internal_token


def create_app(
    settings: Settings | None = None,
    http_transport: httpx.AsyncBaseTransport | None = None,
) -> FastAPI:
    """Build the FastAPI application for FALA AI Runtime.

    All /internal/* routes enforce default-deny X-Internal-Service-Token
    constant-time verification. Public API docs are disabled.
    """
    cfg = Settings.from_env() if settings is None else settings
    logger = configure_logging(cfg.log_level)

    @asynccontextmanager
    async def lifespan(application: FastAPI) -> AsyncIterator[None]:
        limits = httpx.Limits(max_connections=20, max_keepalive_connections=10)
        async with httpx.AsyncClient(
            transport=http_transport,
            limits=limits,
            follow_redirects=False,
        ) as client:
            application.state.http_client = client
            yield

    app = FastAPI(
        title="FALA AI Runtime (Internal)",
        version=cfg.app_version,
        docs_url=None,
        redoc_url=None,
        openapi_url=None,
        lifespan=lifespan,
    )
    app.state.settings = cfg

    @app.middleware("http")
    async def request_logging_and_internal_auth(
        request: Request,
        call_next: Callable[[Request], Awaitable[Response]],
    ) -> Response:
        start = time.perf_counter()
        response: Response | None = None
        try:
            # Default-deny on all /internal/* paths before route resolution so
            # unauthenticated callers cannot probe route existence.
            if request.url.path == "/internal" or request.url.path.startswith("/internal/"):
                provided = request.headers.get(INTERNAL_TOKEN_HEADER)
                if provided is None or not provided.strip():
                    response = JSONResponse(
                        status_code=status.HTTP_401_UNAUTHORIZED,
                        content={"detail": "Missing internal service token"},
                    )
                    return response
                if not is_valid_internal_token(provided, cfg.internal_service_token):
                    response = JSONResponse(
                        status_code=status.HTTP_403_FORBIDDEN,
                        content={"detail": "Invalid internal service token"},
                    )
                    return response

            content_length = request.headers.get("content-length")
            if content_length is not None:
                try:
                    if int(content_length) > cfg.max_request_body_bytes:
                        response = JSONResponse(
                            status_code=status.HTTP_413_CONTENT_TOO_LARGE,
                            content={"detail": "Request payload too large"},
                        )
                        return response
                except ValueError:
                    response = JSONResponse(
                        status_code=status.HTTP_400_BAD_REQUEST,
                        content={"detail": "Invalid Content-Length header"},
                    )
                    return response

            if request.method in {"POST", "PUT", "PATCH"}:
                body = await request.body()
                if len(body) > cfg.max_request_body_bytes:
                    response = JSONResponse(
                        status_code=status.HTTP_413_CONTENT_TOO_LARGE,
                        content={"detail": "Request payload too large"},
                    )
                    return response

            response = await call_next(request)
            return response
        finally:
            duration_ms = round((time.perf_counter() - start) * 1000, 2)
            # Never log request headers, tokens, API keys, or prompt payloads.
            logger.info(
                "http request",
                extra={
                    "method": request.method,
                    "path": request.url.path,
                    "status": response.status_code if response is not None else 500,
                    "duration_ms": duration_ms,
                },
            )

    internal_router = APIRouter(prefix="/internal/v1")

    @internal_router.get("/health")
    async def health() -> dict[str, str]:
        return {
            "status": "ok",
            "service": "ai-runtime",
            "version": cfg.app_version,
        }

    @internal_router.post("/providers/test", response_model=ProviderTestResponse)
    async def test_provider(
        payload: ProviderTestRequest,
        request: Request,
    ) -> ProviderTestResponse:
        start = time.perf_counter()
        adapter = get_adapter(payload.adapter_type)
        timeout = httpx.Timeout(
            connect=cfg.connect_timeout_seconds,
            read=cfg.test_timeout_seconds,
            write=cfg.test_timeout_seconds,
            pool=cfg.connect_timeout_seconds,
        )
        retry_policy = RetryPolicy(
            max_retries=cfg.max_retries,
            base_delay_seconds=cfg.retry_base_delay_seconds,
        )

        try:
            await adapter.test_connection(
                request.app.state.http_client,
                payload,
                timeout=timeout,
                retry_policy=retry_policy,
            )
            latency_ms = max(0, int(round((time.perf_counter() - start) * 1000)))
            return ProviderTestResponse(ok=True, latency_ms=latency_ms, error=None)
        except AdapterError as exc:
            latency_ms = max(0, int(round((time.perf_counter() - start) * 1000)))
            return ProviderTestResponse(ok=False, latency_ms=latency_ms, error=exc.message)

    @internal_router.post("/chat/complete", response_model=ChatCompleteResponse)
    async def complete_chat(
        payload: ChatCompleteRequest,
        request: Request,
    ) -> ChatCompleteResponse | JSONResponse:
        start = time.perf_counter()
        adapter = get_adapter(payload.provider.adapter_type)
        timeout = httpx.Timeout(
            connect=cfg.connect_timeout_seconds,
            read=cfg.chat_timeout_seconds,
            write=cfg.chat_timeout_seconds,
            pool=cfg.connect_timeout_seconds,
        )
        retry_policy = RetryPolicy(
            max_retries=cfg.max_retries,
            base_delay_seconds=cfg.retry_base_delay_seconds,
        )

        try:
            result = await adapter.complete_chat(
                request.app.state.http_client,
                payload.provider,
                payload.system_prompt,
                payload.messages,
                timeout=timeout,
                retry_policy=retry_policy,
                temperature=payload.temperature,
                max_tokens=payload.max_tokens,
            )
        except AdapterTimeoutError as exc:
            return JSONResponse(
                status_code=status.HTTP_504_GATEWAY_TIMEOUT,
                content={"detail": exc.message},
            )
        except AdapterError as exc:
            return JSONResponse(
                status_code=status.HTTP_502_BAD_GATEWAY,
                content={"detail": exc.message},
            )

        cleaned_reply, expression = extract_expression(result.reply, payload.allowed_expressions)

        candidates: list[MemoryCandidate] = []
        if payload.extract_memory_candidates:
            extract_timeout = httpx.Timeout(
                connect=cfg.connect_timeout_seconds,
                read=cfg.extract_timeout_seconds,
                write=cfg.extract_timeout_seconds,
                pool=cfg.connect_timeout_seconds,
            )
            candidates = await extract_memory_candidates_fail_open(
                adapter=adapter,
                client=request.app.state.http_client,
                provider=payload.provider,
                messages=payload.messages,
                timeout=extract_timeout,
                logger=logger,
            )

        evolution_proposals: list[EvolutionProposal] = []
        if payload.detect_evolution_proposals:
            evo_timeout = httpx.Timeout(
                connect=cfg.connect_timeout_seconds,
                read=cfg.extract_timeout_seconds,
                write=cfg.extract_timeout_seconds,
                pool=cfg.connect_timeout_seconds,
            )
            evolution_proposals = await detect_evolution_proposals_fail_open(
                adapter=adapter,
                client=request.app.state.http_client,
                provider=payload.provider,
                messages=payload.messages,
                timeout=evo_timeout,
                logger=logger,
            )

        latency_ms = max(0, int(round((time.perf_counter() - start) * 1000)))
        return ChatCompleteResponse(
            reply=cleaned_reply,
            usage=result.usage,
            latency_ms=latency_ms,
            memory_candidates=candidates,
            evolution_proposals=evolution_proposals,
            expression=expression,
        )

    app.include_router(internal_router)
    logger.info(
        "ai-runtime initialized", extra={"app_env": cfg.app_env, "version": cfg.app_version}
    )
    return app
