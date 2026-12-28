"""Google Gemini Native REST adapter using x-goog-api-key header authentication."""

from __future__ import annotations

from typing import Any
from urllib.parse import quote

import httpx

from app.adapters.base import (
    AdapterUpstreamError,
    CompletionResult,
    ProviderAdapter,
    RetryPolicy,
    send_with_retry,
)
from app.schemas import ChatMessage, ProviderConfig, UsageInfo


class GeminiNativeAdapter(ProviderAdapter):
    """Lightweight async httpx adapter for Gemini generateContent REST API.

    Security rule: API key is ALWAYS passed in the `x-goog-api-key` HTTP header,
    never as a `?key=...` URL query parameter.
    """

    async def test_connection(
        self,
        client: httpx.AsyncClient,
        provider: ProviderConfig,
        *,
        timeout: httpx.Timeout,
        retry_policy: RetryPolicy,
    ) -> None:
        payload: dict[str, Any] = {
            "contents": [{"role": "user", "parts": [{"text": "ping"}]}],
            "generationConfig": {"maxOutputTokens": 1},
        }
        response = await send_with_retry(
            lambda: client.post(
                _build_generate_url(provider.base_url, provider.model),
                headers=_build_headers(provider.api_key),
                json=payload,
                timeout=timeout,
            ),
            policy=retry_policy,
            api_key=provider.api_key,
        )
        _parse_json_object(response)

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
        contents: list[dict[str, Any]] = []
        for msg in messages:
            role = "user" if msg.role == "owner" else "model"
            contents.append({"role": role, "parts": [{"text": msg.content}]})

        payload: dict[str, Any] = {"contents": contents}
        if system_prompt.strip():
            payload["systemInstruction"] = {"parts": [{"text": system_prompt}]}

        generation_config: dict[str, Any] = {}
        if temperature is not None:
            generation_config["temperature"] = temperature
        if max_tokens is not None:
            generation_config["maxOutputTokens"] = max_tokens
        if generation_config:
            payload["generationConfig"] = generation_config

        response = await send_with_retry(
            lambda: client.post(
                _build_generate_url(provider.base_url, provider.model),
                headers=_build_headers(provider.api_key),
                json=payload,
                timeout=timeout,
            ),
            policy=retry_policy,
            api_key=provider.api_key,
        )

        body = _parse_json_object(response)
        reply = _extract_reply(body)
        usage = _extract_usage(body)
        return CompletionResult(reply=reply, usage=usage)


def _build_generate_url(base_url: str, model: str) -> str:
    cleaned = base_url.rstrip("/")
    model_name = model.strip()
    if model_name.startswith("models/"):
        model_name = model_name[len("models/") :]
    encoded_model = quote(model_name, safe="")

    if cleaned.endswith("/v1beta") or cleaned.endswith("/v1"):
        return f"{cleaned}/models/{encoded_model}:generateContent"
    return f"{cleaned}/v1beta/models/{encoded_model}:generateContent"


def _build_headers(api_key: str) -> dict[str, str]:
    return {
        "x-goog-api-key": api_key,
        "Content-Type": "application/json",
        "Accept": "application/json",
    }


def _parse_json_object(response: httpx.Response) -> dict[str, Any]:
    try:
        data = response.json()
    except ValueError as exc:
        raise AdapterUpstreamError(
            "upstream Gemini provider returned invalid JSON", status_code=502
        ) from exc
    if not isinstance(data, dict):
        raise AdapterUpstreamError(
            "upstream Gemini provider returned unexpected payload shape", status_code=502
        )
    return data


def _extract_reply(body: dict[str, Any]) -> str:
    candidates = body.get("candidates")
    if not isinstance(candidates, list) or not candidates:
        raise AdapterUpstreamError("upstream Gemini provider returned no candidates")
    first = candidates[0]
    if not isinstance(first, dict):
        raise AdapterUpstreamError("upstream Gemini provider returned malformed candidate")
    content = first.get("content")
    if not isinstance(content, dict):
        raise AdapterUpstreamError("upstream Gemini provider returned empty content")
    parts = content.get("parts")
    if not isinstance(parts, list):
        raise AdapterUpstreamError("upstream Gemini provider returned no text parts")

    texts = [
        part["text"]
        for part in parts
        if isinstance(part, dict) and isinstance(part.get("text"), str)
    ]
    if not texts:
        raise AdapterUpstreamError("upstream Gemini provider returned empty text reply")
    return "".join(texts)


def _extract_usage(body: dict[str, Any]) -> UsageInfo:
    meta = body.get("usageMetadata")
    if not isinstance(meta, dict):
        return UsageInfo()
    prompt_tokens = _safe_non_neg_int(meta.get("promptTokenCount"))
    completion_tokens = _safe_non_neg_int(meta.get("candidatesTokenCount"))
    total_tokens = _safe_non_neg_int(meta.get("totalTokenCount"))
    if total_tokens == 0 and (prompt_tokens > 0 or completion_tokens > 0):
        total_tokens = prompt_tokens + completion_tokens
    return UsageInfo(
        prompt_tokens=prompt_tokens,
        completion_tokens=completion_tokens,
        total_tokens=total_tokens,
    )


def _safe_non_neg_int(value: Any) -> int:
    if isinstance(value, bool):
        return 0
    if isinstance(value, int) and value >= 0:
        return value
    return 0
