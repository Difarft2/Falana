"""Fail-safe structured expression tag parser for assistant replies."""

from __future__ import annotations

import re

_EXPR_PREFIX_PATTERN = re.compile(r"^\s*\[expr\s*:\s*([A-Za-z0-9_-]{1,64})\]\s*", re.IGNORECASE)


def extract_expression(reply: str, allowed_expressions: list[str]) -> tuple[str, str | None]:
    """Extract and strip a leading `[expr:<key>]` tag strictly bounded to `allowed_expressions`.

    - When `allowed_expressions` is empty, the reply is returned untouched with `None`.
    - When a leading `[expr:<key>]` tag is present, it is stripped cleanly from the reply.
      If `<key>` matches an allowed expression (case-insensitive), the canonical allowed key
      is returned; otherwise `None` is returned (fail-safe).
    """
    if not allowed_expressions:
        return reply, None

    allowed_map: dict[str, str] = {}
    for item in allowed_expressions:
        cleaned = item.strip()
        if cleaned:
            allowed_map[cleaned.lower()] = cleaned

    if not allowed_map:
        return reply, None

    match = _EXPR_PREFIX_PATTERN.match(reply)
    if not match:
        return reply, None

    raw_key = match.group(1).strip().lower()
    stripped_reply = reply[match.end() :].lstrip()
    final_reply = stripped_reply if stripped_reply else reply

    matched_key = allowed_map.get(raw_key)
    return final_reply, matched_key
