"""OpenAI-compatible REST adapter (OpenAI, OpenRouter, DeepSeek, Groq, vLLM, etc.)."""

from __future__ import annotations

from typing import Any

import httpx

from app.adapters.base import (
    AdapterUpstreamError,
    CompletionResult,
    ProviderAdapter,
    RetryPolicy,
    send_with_retry,
)
from app.schemas import ChatMessage, ProviderConfig, UsageInfo


class OpenAICompatibleAdapter(ProviderAdapter):
    """Lightweight async httpx adapter for OpenAI-compatible /chat/completions endpoints."""

    async def test_connection(
        self,
        client: httpx.AsyncClient,
        provider: ProviderConfig,
        *,
        timeout: httpx.Timeout,
        retry_policy: RetryPolicy,
    ) -> None:
        payload: dict[str, Any] = {
            "model": provider.model,
            "messages": [{"role": "user", "content": "ping"}],
            "max_tokens": 1,
        }
        response = await send_with_retry(
            lambda: client.post(
                _build_chat_url(provider.base_url),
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
        api_messages: list[dict[str, str]] = []
        if system_prompt.strip():
            api_messages.append({"role": "system", "content": system_prompt})
        for msg in messages:
            role = "user" if msg.role == "owner" else "assistant"
            api_messages.append({"role": role, "content": msg.content})

        payload: dict[str, Any] = {
            "model": provider.model,
            "messages": api_messages,
        }
        if temperature is not None:
            payload["temperature"] = temperature
        if max_tokens is not None:
            payload["max_tokens"] = max_tokens

        response = await send_with_retry(
            lambda: client.post(
                _build_chat_url(provider.base_url),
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


def _build_chat_url(base_url: str) -> str:
    cleaned = base_url.rstrip("/")
    if cleaned.endswith("/chat/completions"):
        return cleaned
    return f"{cleaned}/chat/completions"


def _build_headers(api_key: str) -> dict[str, str]:
    return {
        "Authorization": f"Bearer {api_key}",
        "Content-Type": "application/json",
        "Accept": "application/json",
    }


def _parse_json_object(response: httpx.Response) -> dict[str, Any]:
    try:
        data = response.json()
    except ValueError as exc:
        raise AdapterUpstreamError(
            "upstream provider returned invalid JSON", status_code=502
        ) from exc
    if not isinstance(data, dict):
        raise AdapterUpstreamError(
            "upstream provider returned unexpected payload shape", status_code=502
        )
    return data


def _extract_reply(body: dict[str, Any]) -> str:
    choices = body.get("choices")
    if not isinstance(choices, list) or not choices:
        raise AdapterUpstreamError("upstream provider returned no completion choices")
    first = choices[0]
    if not isinstance(first, dict):
        raise AdapterUpstreamError("upstream provider returned malformed choice")
    message = first.get("message")
    if not isinstance(message, dict):
        raise AdapterUpstreamError("upstream provider returned malformed message")
    content = message.get("content")
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        parts = [
            item["text"]
            for item in content
            if isinstance(item, dict) and isinstance(item.get("text"), str)
        ]
        if parts:
            return "".join(parts)
    raise AdapterUpstreamError("upstream provider returned empty completion content")


def _extract_usage(body: dict[str, Any]) -> UsageInfo:
    usage = body.get("usage")
    if not isinstance(usage, dict):
        return UsageInfo()
    prompt_tokens = _safe_non_neg_int(usage.get("prompt_tokens"))
    completion_tokens = _safe_non_neg_int(usage.get("completion_tokens"))
    total_tokens = _safe_non_neg_int(usage.get("total_tokens"))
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
