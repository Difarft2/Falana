"""Pydantic request/response schemas and URL validation for internal AI Runtime endpoints."""

from __future__ import annotations

from typing import Literal
from urllib.parse import urlparse

from pydantic import BaseModel, ConfigDict, Field, field_validator

AdapterType = Literal["openai_compatible", "gemini_native"]
MemoryCategory = Literal["profile", "preference", "project", "episodic", "semantic"]
EvolutionTargetLayer = Literal[
    "character_personality",
    "emotional_expression",
    "relationship_context",
    "adaptive_behavior",
]

_BLOCKED_METADATA_HOSTS = frozenset(
    {
        "169.254.169.254",
        "metadata.google.internal",
        "metadata.goog",
    }
)


def validate_provider_base_url(value: str) -> str:
    """Validate provider base_url: require http(s), valid host, no embedded credentials."""
    cleaned = value.strip()
    parsed = urlparse(cleaned)
    if parsed.scheme not in {"http", "https"}:
        msg = "base_url must use http:// or https:// scheme"
        raise ValueError(msg)
    if not parsed.hostname:
        msg = "base_url must include a valid host"
        raise ValueError(msg)
    if parsed.username is not None or parsed.password is not None:
        msg = "base_url must not contain embedded credentials"
        raise ValueError(msg)
    if parsed.hostname.lower() in _BLOCKED_METADATA_HOSTS:
        msg = "base_url host is not allowed"
        raise ValueError(msg)
    return cleaned.rstrip("/")


class ProviderConfig(BaseModel):
    """Transient provider parameters sent per request from Go Core (never persisted)."""

    model_config = ConfigDict(extra="forbid")

    adapter_type: AdapterType
    base_url: str = Field(min_length=8, max_length=512)
    api_key: str = Field(min_length=1, max_length=512, repr=False)
    model: str = Field(min_length=1, max_length=128)

    @field_validator("base_url")
    @classmethod
    def _check_base_url(cls, value: str) -> str:
        return validate_provider_base_url(value)

    @field_validator("api_key", "model")
    @classmethod
    def _strip_non_empty(cls, value: str) -> str:
        cleaned = value.strip()
        if not cleaned:
            msg = "field must not be blank"
            raise ValueError(msg)
        return cleaned


class ProviderTestRequest(ProviderConfig):
    """Request body for POST /internal/v1/providers/test."""


class ProviderTestResponse(BaseModel):
    """Structured probe response for POST /internal/v1/providers/test."""

    ok: bool
    latency_ms: int = Field(ge=0)
    error: str | None = None


class ChatMessage(BaseModel):
    """Single conversation turn in the Core -> AI Runtime contract."""

    model_config = ConfigDict(extra="forbid")

    role: Literal["owner", "assistant"]
    content: str = Field(min_length=1, max_length=32000)


class ChatCompleteRequest(BaseModel):
    """Request body for POST /internal/v1/chat/complete."""

    model_config = ConfigDict(extra="forbid")

    system_prompt: str = Field(default="", max_length=64000)
    messages: list[ChatMessage] = Field(min_length=1, max_length=200)
    provider: ProviderConfig
    extract_memory_candidates: bool = False
    detect_evolution_proposals: bool = False
    temperature: float | None = Field(default=None, ge=0.0, le=2.0)
    max_tokens: int | None = Field(default=None, ge=128, le=8192)
    allowed_expressions: list[str] = Field(default_factory=list, max_length=24)

    @field_validator("allowed_expressions")
    @classmethod
    def _clean_allowed_expressions(cls, value: list[str]) -> list[str]:
        cleaned: list[str] = []
        for item in value:
            key = item.strip()
            if key:
                cleaned.append(key[:64])
        return cleaned


class UsageInfo(BaseModel):
    """Token usage statistics returned by upstream provider."""

    prompt_tokens: int = Field(default=0, ge=0)
    completion_tokens: int = Field(default=0, ge=0)
    total_tokens: int = Field(default=0, ge=0)


class MemoryCandidate(BaseModel):
    """Validated structured memory candidate returned to Go Core for persistence."""

    model_config = ConfigDict(extra="forbid")

    category: MemoryCategory
    content: str = Field(min_length=1, max_length=500)
    confidence: float = Field(ge=0.0, le=1.0)


class EvolutionProposal(BaseModel):
    """Bounded non-core Layer 6 character adaptation proposal (Option B)."""

    model_config = ConfigDict(extra="forbid")

    target_layer: EvolutionTargetLayer
    proposed_change: str = Field(min_length=1, max_length=500)
    rationale: str = Field(default="", max_length=500)


class ChatCompleteResponse(BaseModel):
    """Response body for POST /internal/v1/chat/complete."""

    reply: str
    usage: UsageInfo
    latency_ms: int = Field(ge=0)
    memory_candidates: list[MemoryCandidate] = Field(default_factory=list)
    evolution_proposals: list[EvolutionProposal] = Field(default_factory=list)
    expression: str | None = None
