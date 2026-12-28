"""Tests for Phase 1 internal health endpoint, auth enforcement, config, and boundaries."""

from __future__ import annotations

from pathlib import Path

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.security import INTERNAL_TOKEN_HEADER, is_valid_internal_token

TEST_TOKEN = "unit-test-internal-service-token-abc123"


@pytest.fixture()
def client() -> TestClient:
    settings = Settings(
        app_env="test",
        app_version="0.1.0-test",
        log_level="WARNING",
        port=8000,
        workers=1,
        internal_service_token=TEST_TOKEN,
    )
    return TestClient(create_app(settings))


def test_health_with_valid_token_returns_200(client: TestClient) -> None:
    resp = client.get("/internal/v1/health", headers={INTERNAL_TOKEN_HEADER: TEST_TOKEN})
    assert resp.status_code == 200
    assert resp.json() == {
        "status": "ok",
        "service": "ai-runtime",
        "version": "0.1.0-test",
    }


def test_health_without_token_returns_401(client: TestClient) -> None:
    resp = client.get("/internal/v1/health")
    assert resp.status_code == 401
    assert resp.json() == {"detail": "Missing internal service token"}


@pytest.mark.parametrize("bad_empty", ["", "   "])
def test_health_with_empty_token_returns_401(client: TestClient, bad_empty: str) -> None:
    resp = client.get("/internal/v1/health", headers={INTERNAL_TOKEN_HEADER: bad_empty})
    assert resp.status_code == 401


@pytest.mark.parametrize(
    "wrong_token",
    [
        "wrong-token",
        TEST_TOKEN[:-1],
        f"{TEST_TOKEN}x",
        f" {TEST_TOKEN}",
    ],
)
def test_health_with_wrong_token_returns_403(client: TestClient, wrong_token: str) -> None:
    resp = client.get("/internal/v1/health", headers={INTERNAL_TOKEN_HEADER: wrong_token})
    assert resp.status_code == 403
    assert resp.json() == {"detail": "Invalid internal service token"}


def test_unknown_internal_route_denied_without_token(client: TestClient) -> None:
    resp = client.get("/internal/v1/unknown-route")
    assert resp.status_code == 401


def test_unknown_internal_route_returns_404_with_valid_token(client: TestClient) -> None:
    resp = client.post("/internal/v1/unknown-route", headers={INTERNAL_TOKEN_HEADER: TEST_TOKEN})
    assert resp.status_code == 404


@pytest.mark.parametrize("path", ["/docs", "/redoc", "/openapi.json"])
def test_openapi_endpoints_disabled(client: TestClient, path: str) -> None:
    resp = client.get(path)
    assert resp.status_code == 404


def test_constant_time_helper_rejects_empty_expected() -> None:
    assert is_valid_internal_token("", "") is False
    assert is_valid_internal_token("abc", "") is False
    assert is_valid_internal_token(None, "abc") is False
    assert is_valid_internal_token("abc", "abc") is True


def test_settings_from_env_validation_and_redaction() -> None:
    with pytest.raises(ValueError, match="INTERNAL_SERVICE_TOKEN"):
        Settings.from_env({})

    with pytest.raises(ValueError, match="INTERNAL_SERVICE_TOKEN"):
        Settings.from_env({"INTERNAL_SERVICE_TOKEN": "   "})

    with pytest.raises(ValueError, match="AI_RUNTIME_WORKERS"):
        Settings.from_env({"INTERNAL_SERVICE_TOKEN": "tok", "AI_RUNTIME_WORKERS": "3"})

    with pytest.raises(ValueError, match="AI_RUNTIME_WORKERS"):
        Settings.from_env({"INTERNAL_SERVICE_TOKEN": "tok", "AI_RUNTIME_WORKERS": "0"})

    secret = "must-not-appear-in-repr-xyz"
    settings = Settings.from_env({"INTERNAL_SERVICE_TOKEN": secret, "LOG_LEVEL": "info"})
    assert secret not in repr(settings)
    assert settings.log_level == "INFO"
    assert settings.workers == 1


def test_no_postgres_drivers_in_dependencies() -> None:
    root = Path(__file__).resolve().parent.parent
    forbidden = ("psycopg", "asyncpg", "sqlalchemy", "pg8000", "aiopg", "alembic", "sqlmodel")
    for filename in ("requirements.txt", "requirements-dev.txt", "pyproject.toml"):
        content = (root / filename).read_text(encoding="utf-8").lower()
        for pkg in forbidden:
            assert pkg not in content, f"Forbidden DB dependency '{pkg}' found in {filename}"
