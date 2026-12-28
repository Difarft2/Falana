"""Factory mapping adapter_type strings to concrete stateless adapter instances."""

from __future__ import annotations

from app.adapters.base import ProviderAdapter
from app.adapters.gemini_native import GeminiNativeAdapter
from app.adapters.openai_compatible import OpenAICompatibleAdapter
from app.schemas import AdapterType

_ADAPTERS: dict[AdapterType, ProviderAdapter] = {
    "openai_compatible": OpenAICompatibleAdapter(),
    "gemini_native": GeminiNativeAdapter(),
}


def get_adapter(adapter_type: AdapterType) -> ProviderAdapter:
    """Return the stateless adapter implementation for adapter_type."""
    return _ADAPTERS[adapter_type]
