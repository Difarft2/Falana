"""Base adapter interface, bounded retry logic, and upstream error sanitization."""

from __future__ import annotations

import asyncio
import re
from abc import ABC, abstractmethod
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

import httpx

from app.schemas import ChatMessage, ProviderConfig, UsageInfo

_MAX_ERROR_LEN = 240
_KEY_PATTERN = re.compile(
    r"(?:Bearer\s+[A-Za-z0-9._\-]+|sk-[A-Za-z0-9._\-]+|AIza[0-9A-Za-z\-_]+|key=[A-Za-z0-9._\-]+)",
    re.IGNORECASE,
)


@dataclass(frozen=True)
class RetryPolicy:
    """Bounded exponential backoff settings for transient upstream failures."""

    max_retries: int = 2
    base_delay_seconds: float = 0.5


@dataclass(frozen=True)
class CompletionResult:
    """Normalized adapter completion output."""

    reply: str
    usage: UsageInfo


class AdapterError(Exception):
    """Base sanitized error raised by AI provider adapters."""

    def __init__(
        self,
        message: str,
        *,
        status_code: int | None = None,
        retryable: bool = False,
    ) -> None:
        super().__init__(message)
        self.message = message
        self.status_code = status_code
        self.retryable = retryable


class AdapterTimeoutError(AdapterError):
    """Raised when an upstream provider call times out after bounded retries."""

    def __init__(self, message: str = "upstream provider request timed out") -> None:
        super().__init__(message, status_code=504, retryable=True)


class AdapterUpstreamError(AdapterError):
    """Raised when an upstream provider returns an error or invalid payload."""


def sanitize_error_message(raw: str, api_key: str) -> str:
    """Scrub API keys, auth tokens, and excessive detail from upstream error strings."""
    cleaned = raw.strip()
    if api_key:
        cleaned = cleaned.replace(api_key, "[REDACTED]")
    cleaned = _KEY_PATTERN.sub("[REDACTED]", cleaned)
    cleaned = " ".join(cleaned.split())
    if len(cleaned) > _MAX_ERROR_LEN:
        cleaned = cleaned[: _MAX_ERROR_LEN - 3] + "..."
    return cleaned or "upstream provider error"


def is_retryable_status(status_code: int) -> bool:
    """Retry ONLY HTTP 429 and 5xx; never retry 400/401/403/404/422."""
    return status_code == 429 or 500 <= status_code <= 599


async def send_with_retry(
    send_fn: Callable[[], Awaitable[httpx.Response]],
    *,
    policy: RetryPolicy,
    api_key: str,
) -> httpx.Response:
    """Execute an httpx request with bounded exponential backoff on transient failures."""
    attempt = 0
    while True:
        try:
            response = await send_fn()
        except httpx.TimeoutException as exc:
            if attempt < policy.max_retries:
                await _backoff(policy.base_delay_seconds, attempt)
                attempt += 1
                continue
            raise AdapterTimeoutError("upstream provider request timed out") from exc
        except httpx.TransportError as exc:
            if attempt < policy.max_retries:
                await _backoff(policy.base_delay_seconds, attempt)
                attempt += 1
                continue
            raise AdapterUpstreamError(
                "unable to reach upstream provider", status_code=502, retryable=True
            ) from exc

        if is_retryable_status(response.status_code):
            if attempt < policy.max_retries:
                await response.aclose()
                await _backoff(policy.base_delay_seconds, attempt)
                attempt += 1
                continue
            detail = _extract_sanitized_http_error(response, api_key)
            raise AdapterUpstreamError(
                detail,
                status_code=response.status_code,
                retryable=True,
            )

        if response.status_code >= 400:
            detail = _extract_sanitized_http_error(response, api_key)
            raise AdapterUpstreamError(
                detail,
                status_code=response.status_code,
                retryable=False,
            )

        return response


async def _backoff(base_delay: float, attempt: int) -> None:
    if base_delay <= 0:
        return
    delay = base_delay * (2**attempt)
    await asyncio.sleep(delay)


def _extract_sanitized_http_error(response: httpx.Response, api_key: str) -> str:
    status = response.status_code
    reason = ""
    try:
        data = response.json()
        if isinstance(data, dict):
            err_obj = data.get("error")
            if isinstance(err_obj, dict) and isinstance(err_obj.get("message"), str):
                reason = err_obj["message"]
            elif isinstance(err_obj, str):
                reason = err_obj
            elif isinstance(data.get("message"), str):
                reason = data["message"]
    except ValueError:
        reason = ""

    if status in (401, 403):
        return f"upstream provider authentication failed (HTTP {status})"
    if status == 404:
        return "upstream provider endpoint or model not found (HTTP 404)"
    if status == 429:
        return "upstream provider rate limit exceeded (HTTP 429)"
    if reason:
        safe_reason = sanitize_error_message(reason, api_key)
        return f"upstream provider error (HTTP {status}): {safe_reason}"
    return f"upstream provider returned HTTP {status}"


class ProviderAdapter(ABC):
    """Contract implemented by all Wave 1 AI provider adapters."""

    @abstractmethod
    async def test_connection(
        self,
        client: httpx.AsyncClient,
        provider: ProviderConfig,
        *,
        timeout: httpx.Timeout,
        retry_policy: RetryPolicy,
    ) -> None:
        """Execute a minimal lightweight probe to verify credentials and model access."""

    @abstractmethod
    async def complete_chat(
        self,
        client: httpx.AsyncClient,
        provider: ProviderConfig,
        system_prompt: str,
        messages: list[ChatMessage],
        *,
        timeout: httpx.Timeout,
        retry_policy: RetryPolicy,
        temperature: float | None = None,
        max_tokens: int | None = None,
    ) -> CompletionResult:
        """Execute a synchronous chat completion call and return normalized reply + usage."""
