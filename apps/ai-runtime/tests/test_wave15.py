"""Wave 1.5 unit tests for temperature/max_tokens forwarding and fail-safe expression parsing."""

from __future__ import annotations

import json
from typing import Any

import httpx
from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app

_TEST_TOKEN = "wave15-internal-service-token"


def _settings() -> Settings:
    return Settings(
        app_env="test",
        app_version="0.5.0-dev",
        log_level="INFO",
        port=8000,
        workers=1,
        internal_service_token=_TEST_TOKEN,
        max_request_body_bytes=1024 * 1024,
        connect_timeout_seconds=2.0,
        test_timeout_seconds=5.0,
        chat_timeout_seconds=10.0,
        extract_timeout_seconds=5.0,
        max_retries=0,
        retry_base_delay_seconds=0.0,
    )


def _headers() -> dict[str, str]:
    return {"X-Internal-Service-Token": _TEST_TOKEN}


def test_openai_forwards_inference_params_and_extracts_valid_expression() -> None:
    captured: dict[str, Any] = {}

    def handler(request: httpx.Request) -> httpx.Response:
        captured["body"] = json.loads(request.content.decode("utf-8"))
        return httpx.Response(
            200,
            json={
                "choices": [{"message": {"content": "[expr:Calm] Sistem berjalan sangat lancar."}}],
                "usage": {"prompt_tokens": 12, "completion_tokens": 8, "total_tokens": 20},
            },
        )

    app = create_app(settings=_settings(), http_transport=httpx.MockTransport(handler))
    with TestClient(app) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=_headers(),
            json={
                "system_prompt": "Test system prompt",
                "messages": [{"role": "owner", "content": "Cek status"}],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": "sk-test-1234",
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
                "temperature": 0.35,
                "max_tokens": 640,
                "allowed_expressions": ["calm", "focused"],
            },
        )

    assert resp.status_code == 200
    data = resp.json()
    assert data["reply"] == "Sistem berjalan sangat lancar."
    assert data["expression"] == "calm"
    assert captured["body"]["temperature"] == 0.35
    assert captured["body"]["max_tokens"] == 640


def test_gemini_forwards_generation_config_and_rejects_unknown_expression() -> None:
    captured: dict[str, Any] = {}

    def handler(request: httpx.Request) -> httpx.Response:
        captured["url"] = str(request.url)
        captured["api_key_header"] = request.headers.get("x-goog-api-key")
        captured["body"] = json.loads(request.content.decode("utf-8"))
        return httpx.Response(
            200,
            json={
                "candidates": [
                    {
                        "content": {
                            "parts": [{"text": "[expr:unlisted_emotion] Jawaban tetap aman."}]
                        }
                    }
                ],
                "usageMetadata": {
                    "promptTokenCount": 14,
                    "candidatesTokenCount": 7,
                    "totalTokenCount": 21,
                },
            },
        )

    app = create_app(settings=_settings(), http_transport=httpx.MockTransport(handler))
    with TestClient(app) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=_headers(),
            json={
                "system_prompt": "Test system prompt",
                "messages": [{"role": "owner", "content": "Halo Gemini"}],
                "provider": {
                    "adapter_type": "gemini_native",
                    "base_url": "https://generativelanguage.googleapis.com",
                    "api_key": "AIzaTestKeyWave15",
                    "model": "gemini-2.5-flash",
                },
                "extract_memory_candidates": False,
                "temperature": 0.9,
                "max_tokens": 512,
                "allowed_expressions": ["calm", "focused"],
            },
        )

    assert resp.status_code == 200
    data = resp.json()
    assert data["reply"] == "Jawaban tetap aman."
    assert data["expression"] is None
    assert captured["api_key_header"] == "AIzaTestKeyWave15"
    assert "key=" not in captured["url"]
    assert captured["body"]["generationConfig"]["temperature"] == 0.9
    assert captured["body"]["generationConfig"]["maxOutputTokens"] == 512


def test_empty_allowed_expressions_leaves_reply_untouched() -> None:
    def handler(_request: httpx.Request) -> httpx.Response:
        return httpx.Response(
            200,
            json={
                "choices": [{"message": {"content": "[expr:calm] Literal text preserved."}}],
                "usage": {"prompt_tokens": 5, "completion_tokens": 5, "total_tokens": 10},
            },
        )

    app = create_app(settings=_settings(), http_transport=httpx.MockTransport(handler))
    with TestClient(app) as client:
        resp = client.post(
            "/internal/v1/chat/complete",
            headers=_headers(),
            json={
                "system_prompt": "Test",
                "messages": [{"role": "owner", "content": "Hi"}],
                "provider": {
                    "adapter_type": "openai_compatible",
                    "base_url": "https://api.example.com/v1",
                    "api_key": "sk-test-1234",
                    "model": "gpt-4o-mini",
                },
                "extract_memory_candidates": False,
                "allowed_expressions": [],
            },
        )

    assert resp.status_code == 200
    data = resp.json()
    assert data["reply"] == "[expr:calm] Literal text preserved."
    assert data["expression"] is None
