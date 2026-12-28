"""Environment configuration loader for FALA AI Runtime."""

from __future__ import annotations

import os
from collections.abc import Mapping
from dataclasses import dataclass, field

VALID_LOG_LEVELS = frozenset({"DEBUG", "INFO", "WARNING", "ERROR", "CRITICAL"})


@dataclass(frozen=True)
class Settings:
    """Validated runtime settings. Never stores database credentials or provider keys."""

    app_env: str
    app_version: str
    log_level: str
    port: int
    workers: int
    internal_service_token: str = field(repr=False)
    chat_timeout_seconds: float = 45.0
    test_timeout_seconds: float = 12.0
    extract_timeout_seconds: float = 8.0
    connect_timeout_seconds: float = 5.0
    max_retries: int = 2
    retry_base_delay_seconds: float = 0.5
    max_request_body_bytes: int = 512 * 1024

    @classmethod
    def from_env(cls, env: Mapping[str, str] | None = None) -> Settings:
        """Load and validate settings strictly from environment variables."""
        source = os.environ if env is None else env

        def get(key: str, default: str) -> str:
            raw = source.get(key)
            if raw is None or not raw.strip():
                return default
            return raw.strip()

        raw_token = source.get("INTERNAL_SERVICE_TOKEN", "")
        token = raw_token.strip()
        if not token:
            msg = "Required environment variable INTERNAL_SERVICE_TOKEN is missing or empty."
            raise ValueError(msg)

        port = _parse_int(get("AI_RUNTIME_PORT", "8000"), "AI_RUNTIME_PORT", 1, 65535)
        workers = _parse_int(get("AI_RUNTIME_WORKERS", "1"), "AI_RUNTIME_WORKERS", 1, 2)
        chat_timeout = _parse_float(
            get("AI_CHAT_TIMEOUT_SECONDS", "45"), "AI_CHAT_TIMEOUT_SECONDS", 1.0, 180.0
        )
        test_timeout = _parse_float(
            get("AI_TEST_TIMEOUT_SECONDS", "12"), "AI_TEST_TIMEOUT_SECONDS", 1.0, 60.0
        )
        extract_timeout = _parse_float(
            get("AI_EXTRACT_TIMEOUT_SECONDS", "8"), "AI_EXTRACT_TIMEOUT_SECONDS", 1.0, 30.0
        )
        connect_timeout = _parse_float(
            get("AI_CONNECT_TIMEOUT_SECONDS", "5"), "AI_CONNECT_TIMEOUT_SECONDS", 1.0, 30.0
        )
        max_retries = _parse_int(get("AI_MAX_RETRIES", "2"), "AI_MAX_RETRIES", 0, 3)
        retry_base_delay = _parse_float(
            get("AI_RETRY_BASE_DELAY_SECONDS", "0.5"),
            "AI_RETRY_BASE_DELAY_SECONDS",
            0.0,
            5.0,
        )

        log_level = get("LOG_LEVEL", "INFO").upper()
        if log_level == "WARN":
            log_level = "WARNING"
        if log_level not in VALID_LOG_LEVELS:
            msg = f"LOG_LEVEL must be one of {sorted(VALID_LOG_LEVELS)}."
            raise ValueError(msg)

        return cls(
            app_env=get("APP_ENV", "development"),
            app_version=get("APP_VERSION", "0.2.0-dev"),
            log_level=log_level,
            port=port,
            workers=workers,
            internal_service_token=token,
            chat_timeout_seconds=chat_timeout,
            test_timeout_seconds=test_timeout,
            extract_timeout_seconds=extract_timeout,
            connect_timeout_seconds=connect_timeout,
            max_retries=max_retries,
            retry_base_delay_seconds=retry_base_delay,
        )


def _parse_int(raw: str, name: str, min_val: int, max_val: int) -> int:
    try:
        value = int(raw)
    except ValueError as exc:
        msg = f"{name} must be an integer between {min_val} and {max_val}."
        raise ValueError(msg) from exc
    if value < min_val or value > max_val:
        msg = f"{name} must be an integer between {min_val} and {max_val}."
        raise ValueError(msg)
    return value


def _parse_float(raw: str, name: str, min_val: float, max_val: float) -> float:
    try:
        value = float(raw)
    except ValueError as exc:
        msg = f"{name} must be a number between {min_val} and {max_val}."
        raise ValueError(msg) from exc
    if value < min_val or value > max_val:
        msg = f"{name} must be a number between {min_val} and {max_val}."
        raise ValueError(msg)
    return value
