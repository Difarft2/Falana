"""Unit and endpoint tests for Phase 3 AI Runtime adapters, retries, auth, and sanitization."""

from __future__ import annotations

import json
import logging

import httpx
import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.security import INTERNAL_TOKEN_HEADER

TEST_TOKEN = "unit-test-internal-service-token-phase3"
AUTH_HEADERS = {INTERNAL_TOKEN_HEADER: TEST_TOKEN}


def _make_client(
    handler: httpx.MockTransport | None = None,
    *,
    max_retries: int = 2,
    max_body_bytes: int = 512 * 1024,
) -> TestClient:
    settings = Settings(
        app_env="test",
        app_version="0.3.0-test",
        log_level="INFO",
        port=8000,
        workers=1,
        internal_service_token=TEST_TOKEN,
        chat_timeout_seconds=10.0,
        test_timeout_seconds=5.0,
        connect_timeout_seconds=2.0,
        max_retries=max_retries,
        retry_base_delay_seconds=0.0,
        max_request_body_bytes=max_body_bytes,
    )
    app = create_app(settings=settings, http_transport=handler)
    return TestClient(app)


def test_internal_endpoints_reject_missing_and_wrong_token() -> None:
    with _make_client(httpx.MockTransport(lambda _: httpx.Response(200, json={}))) as client:
        for path in ("/internal/v1/providers/test", "/internal/v1/chat/complete"):
            missing = client.post(path, json={})
            assert missing.status_code == 401

            wrong = client.post(path, json={}, headers={INTERNAL_TOKEN_HEADER: "wrong-token"})
            assert wrong.status_code == 403


def test_openai_compatible_chat_complete_success() -> None:
    captured: dict[str, object] = {}
    api_key = "sk-test-openai-secret-987654"

    def transport_handler(request: httpx.Request) -> httpx.Response:
        captured["url"] = str(request.url)
        captured["auth"] = request.headers.get("authorization")
        captured["body"] = json.loads(request.content.decode("utf-8"))
        return httpx.Response(
            200,
            json={
                "choices": [{"message": {"role": "assistant", "content": "Hello from OpenAI"}}],
                "usage": {"prompt_tokens": 12, "completion_tokens": 5, "total_tokens": 17},
            },
        )

    with _make_client(httpx.MockTransport(transport_handler)) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=AUTH_HEADERS,
            json={
                "system_prompt": "Be concise.",
                "messages": [
                    {"role": "owner", "content": "Hi"},
                    {"role": "assistant", "content": "Hello!"},
                    {"role": "owner", "content": "How are you?"},
                ],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": api_key,
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
            },
        )

    assert resp.status_code == 200
    data = resp.json()
    assert data["reply"] == "Hello from OpenAI"
    assert data["usage"] == {"prompt_tokens": 12, "completion_tokens": 5, "total_tokens": 17}
    assert data["memory_candidates"] == []
    assert isinstance(data["latency_ms"], int) and data["latency_ms"] >= 0

    assert captured["url"] == "https://api.example.com/v1/chat/completions"
    assert captured["auth"] == f"Bearer {api_key}"
    assert captured["body"] == {
        "model": "gpt-4o-mini",
        "messages": [
            {"role": "system", "content": "Be concise."},
            {"role": "user", "content": "Hi"},
            {"role": "assistant", "content": "Hello!"},
            {"role": "user", "content": "How are you?"},
        ],
    }


def test_openai_compatible_retries_429_and_5xx_then_succeeds() -> None:
    attempts = {"count": 0}

    def transport_handler(_: httpx.Request) -> httpx.Response:
        attempts["count"] += 1
        if attempts["count"] == 1:
            return httpx.Response(429, json={"error": {"message": "rate limited"}})
        if attempts["count"] == 2:
            return httpx.Response(503, json={"error": {"message": "overloaded"}})
        return httpx.Response(
            200,
            json={
                "choices": [{"message": {"content": "Recovered reply"}}],
                "usage": {"prompt_tokens": 4, "completion_tokens": 2, "total_tokens": 6},
            },
        )

    with _make_client(httpx.MockTransport(transport_handler), max_retries=2) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=AUTH_HEADERS,
            json={
                "system_prompt": "",
                "messages": [{"role": "owner", "content": "Test retry"}],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": "sk-test-retry-1234",
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
            },
        )

    assert resp.status_code == 200
    assert resp.json()["reply"] == "Recovered reply"
    assert attempts["count"] == 3


def test_openai_compatible_does_not_retry_401_and_sanitizes_secret(
    caplog: pytest.LogCaptureFixture,
) -> None:
    secret_key = "sk-super-secret-do-not-leak-7777"
    attempts = {"count": 0}

    def transport_handler(_: httpx.Request) -> httpx.Response:
        attempts["count"] += 1
        return httpx.Response(
            401,
            json={"error": {"message": f"Incorrect API key provided: {secret_key}"}},
        )

    with (
        caplog.at_level(logging.INFO),
        _make_client(httpx.MockTransport(transport_handler), max_retries=2) as client,
    ):
        resp = client.post(
            "/internal/v1/providers/test",
            headers=AUTH_HEADERS,
            json={
                "adapter_type": "openai_compatible",
                "base_url": "https://api.example.com/v1",
                "api_key": secret_key,
                "model": "gpt-4o-mini",
            },
        )

    assert resp.status_code == 200
    body = resp.json()
    assert body["ok"] is False
    assert "authentication failed" in body["error"].lower()
    assert attempts["count"] == 1
    assert secret_key not in resp.text
    assert secret_key not in caplog.text


def test_openai_compatible_sanitizes_500_body_echoing_api_key() -> None:
    secret_key = "sk-echoed-secret-key-99999"

    def transport_handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(
            500,
            json={"error": {"message": f"upstream failure for key {secret_key}"}},
        )

    with _make_client(httpx.MockTransport(transport_handler), max_retries=0) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=AUTH_HEADERS,
            json={
                "system_prompt": "",
                "messages": [{"role": "owner", "content": "Hello"}],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": secret_key,
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
            },
        )

    assert resp.status_code == 502
    assert secret_key not in resp.text
    assert "[REDACTED]" in resp.text


def test_gemini_native_uses_header_never_query_param_and_maps_roles() -> None:
    captured: dict[str, object] = {}
    api_key = "AIzaSyTestSecretKeyForGeminiHeaderOnly99"

    def transport_handler(request: httpx.Request) -> httpx.Response:
        captured["url"] = str(request.url)
        captured["query"] = request.url.query.decode("utf-8")
        captured["header_key"] = request.headers.get("x-goog-api-key")
        captured["body"] = json.loads(request.content.decode("utf-8"))
        return httpx.Response(
            200,
            json={
                "candidates": [
                    {
                        "content": {
                            "role": "model",
                            "parts": [{"text": "Hello from Gemini"}],
                        }
                    }
                ],
                "usageMetadata": {
                    "promptTokenCount": 14,
                    "candidatesTokenCount": 6,
                    "totalTokenCount": 20,
                },
            },
        )

    with _make_client(httpx.MockTransport(transport_handler)) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=AUTH_HEADERS,
            json={
                "system_prompt": "Neutral operational instruction.",
                "messages": [
                    {"role": "owner", "content": "Halo"},
                    {"role": "assistant", "content": "Halo juga"},
                    {"role": "owner", "content": "Apa kabar?"},
                ],
                "provider": {
                    "adapter_type": "gemini_native",
                    "base_url": "https://generativelanguage.googleapis.com",
                    "api_key": api_key,
                    "model": "gemini-2.5-flash",
                },
                "extract_memory_candidates": False,
            },
        )

    assert resp.status_code == 200
    data = resp.json()
    assert data["reply"] == "Hello from Gemini"
    assert data["usage"] == {"prompt_tokens": 14, "completion_tokens": 6, "total_tokens": 20}
    assert data["memory_candidates"] == []

    # Security assertion: API key MUST be in x-goog-api-key header, NEVER in URL query string
    assert captured["header_key"] == api_key
    assert captured["query"] == ""
    assert api_key not in str(captured["url"])
    assert (
        captured["url"]
        == "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent"
    )
    assert captured["body"] == {
        "systemInstruction": {"parts": [{"text": "Neutral operational instruction."}]},
        "contents": [
            {"role": "user", "parts": [{"text": "Halo"}]},
            {"role": "model", "parts": [{"text": "Halo juga"}]},
            {"role": "user", "parts": [{"text": "Apa kabar?"}]},
        ],
    }


def test_gemini_native_provider_test_and_retry_behavior() -> None:
    attempts = {"count": 0}
    api_key = "AIzaSyGeminiProbeSecret12345"

    def transport_handler(request: httpx.Request) -> httpx.Response:
        attempts["count"] += 1
        assert request.headers.get("x-goog-api-key") == api_key
        assert request.url.query == b""
        if attempts["count"] == 1:
            return httpx.Response(500, json={"error": {"message": "transient error"}})
        return httpx.Response(
            200,
            json={"candidates": [{"content": {"parts": [{"text": "ok"}]}}]},
        )

    with _make_client(httpx.MockTransport(transport_handler), max_retries=2) as client:
        resp = client.post(
            "/internal/v1/providers/test",
            headers=AUTH_HEADERS,
            json={
                "adapter_type": "gemini_native",
                "base_url": "https://generativelanguage.googleapis.com/v1beta",
                "api_key": api_key,
                "model": "models/gemini-2.5-flash",
            },
        )

    assert resp.status_code == 200
    data = resp.json()
    assert data["ok"] is True
    assert data["error"] is None
    assert attempts["count"] == 2


def test_timeout_returns_504_on_chat_and_ok_false_on_provider_test() -> None:
    def timeout_handler(request: httpx.Request) -> httpx.Response:
        raise httpx.ReadTimeout("timed out", request=request)

    with _make_client(httpx.MockTransport(timeout_handler), max_retries=1) as client:
        chat_resp = client.post(
            "/internal/v1/chat/complete",
            headers=AUTH_HEADERS,
            json={
                "system_prompt": "",
                "messages": [{"role": "owner", "content": "Hello"}],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": "sk-timeout-test-1234",
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
            },
        )
        assert chat_resp.status_code == 504

        probe_resp = client.post(
            "/internal/v1/providers/test",
            headers=AUTH_HEADERS,
            json={
                "adapter_type": "openai_compatible",
                "base_url": "https://api.example.com/v1",
                "api_key": "sk-timeout-test-1234",
                "model": "gpt-4o-mini",
            },
        )
        assert probe_resp.status_code == 200
        assert probe_resp.json()["ok"] is False
        assert "timed out" in probe_resp.json()["error"].lower()


@pytest.mark.parametrize(
    "bad_url",
    [
        "ftp://api.example.com/v1",
        "file:///etc/passwd",
        "https://user:pass@api.example.com/v1",
        "http://169.254.169.254/latest/meta-data",
        "not-a-url",
    ],
)
def test_rejects_invalid_base_urls_with_422(bad_url: str) -> None:
    with _make_client(httpx.MockTransport(lambda _: httpx.Response(200, json={}))) as client:
        resp = client.post(
            "/internal/v1/providers/test",
            headers=AUTH_HEADERS,
            json={
                "adapter_type": "openai_compatible",
                "base_url": bad_url,
                "api_key": "sk-test-url-check",
                "model": "gpt-4o-mini",
            },
        )
        assert resp.status_code == 422


def test_oversized_payload_rejected_with_413() -> None:
    with _make_client(
        httpx.MockTransport(lambda _: httpx.Response(200, json={})),
        max_body_bytes=256,
    ) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=AUTH_HEADERS,
            json={
                "system_prompt": "x" * 400,
                "messages": [{"role": "owner", "content": "hi"}],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": "sk-test-size-limit",
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
            },
        )
        assert resp.status_code == 413
