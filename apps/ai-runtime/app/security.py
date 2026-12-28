"""Default-deny internal service authentication using constant-time comparison."""

from __future__ import annotations

import hmac

INTERNAL_TOKEN_HEADER = "X-Internal-Service-Token"  # noqa: S105


def is_valid_internal_token(provided: str | None, expected: str) -> bool:
    """Return True only when both tokens are non-empty and match in constant time."""
    if not provided or not expected:
        return False
    return hmac.compare_digest(provided.encode("utf-8"), expected.encode("utf-8"))
