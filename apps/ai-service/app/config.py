from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Settings:
    environment: str
    provider: str
    api_key: str
    base_url: str
    model: str
    timeout_seconds: float

    @classmethod
    def from_environment(cls) -> "Settings":
        environment = os.getenv("APP_ENV", "development").strip()
        provider = os.getenv("AI_PROVIDER", "disabled").strip()
        api_key = os.getenv("AI_API_KEY", "").strip()
        base_url = os.getenv("AI_BASE_URL", "https://api.openai.com/v1").rstrip("/")
        model = os.getenv("AI_MODEL", "").strip()
        try:
            timeout_seconds = float(os.getenv("AI_TIMEOUT_SECONDS", "20"))
        except ValueError as exc:
            raise ValueError("AI_TIMEOUT_SECONDS must be numeric") from exc
        if environment not in {"development", "test", "production"}:
            raise ValueError("APP_ENV is invalid")
        if provider not in {"disabled", "local", "openai_compatible"}:
            raise ValueError("AI_PROVIDER is invalid")
        if provider == "openai_compatible" and (not api_key or not model):
            raise ValueError("AI_API_KEY and AI_MODEL are required for openai_compatible")
        if timeout_seconds <= 0 or timeout_seconds > 120:
            raise ValueError("AI_TIMEOUT_SECONDS must be between 0 and 120")
        return cls(environment, provider, api_key, base_url, model, timeout_seconds)

