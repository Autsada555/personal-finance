from __future__ import annotations

import json
from abc import ABC, abstractmethod

import httpx

from app.config import Settings
from app.models import ExplainRequest


class ProviderUnavailable(RuntimeError):
    pass


class AIProvider(ABC):
    name: str

    @abstractmethod
    async def explain(self, request: ExplainRequest) -> str:
        """Explain backend-computed data without performing authoritative arithmetic."""


class DisabledProvider(AIProvider):
    name = "disabled"

    async def explain(self, request: ExplainRequest) -> str:
        del request
        raise ProviderUnavailable("AI features are disabled")


class LocalTemplateProvider(AIProvider):
    name = "local"

    async def explain(self, request: ExplainRequest) -> str:
        if not request.tool_results:
            return (
                "ยังไม่มีข้อมูลที่คำนวณแล้วสำหรับคำถามนี้"
                if request.locale == "th"
                else "No calculated financial data was supplied for this question."
            )
        rendered = "; ".join(
            f"{result.tool}: " + ", ".join(f"{key}={value}" for key, value in result.data.items())
            for result in request.tool_results
        )
        prefix = "ข้อมูลที่ระบบคำนวณได้" if request.locale == "th" else "Backend-calculated data"
        return f"{prefix}: {rendered}"


class OpenAICompatibleProvider(AIProvider):
    name = "openai_compatible"

    def __init__(self, settings: Settings) -> None:
        self._settings = settings

    async def explain(self, request: ExplainRequest) -> str:
        system = (
            "You explain personal-finance values already computed by trusted backend tools. "
            "Never invent or recalculate numbers, never claim to execute transactions, and state when data is missing."
        )
        tool_payload = [result.model_dump() for result in request.tool_results]
        body = {
            "model": self._settings.model,
            "messages": [
                {"role": "system", "content": system},
                {
                    "role": "user",
                    "content": request.question + "\nComputed tool results:\n" + json.dumps(tool_payload, ensure_ascii=False),
                },
            ],
            "temperature": 0.1,
        }
        headers = {"Authorization": f"Bearer {self._settings.api_key}"}
        try:
            async with httpx.AsyncClient(timeout=self._settings.timeout_seconds) as client:
                response = await client.post(
                    f"{self._settings.base_url}/chat/completions", json=body, headers=headers
                )
                response.raise_for_status()
                payload = response.json()
                answer = payload["choices"][0]["message"]["content"]
        except (httpx.HTTPError, KeyError, IndexError, TypeError, ValueError) as exc:
            raise ProviderUnavailable("AI provider request failed") from exc
        if not isinstance(answer, str) or not answer.strip():
            raise ProviderUnavailable("AI provider returned an empty response")
        return answer.strip()


def build_provider(settings: Settings) -> AIProvider:
    if settings.provider == "local":
        return LocalTemplateProvider()
    if settings.provider == "openai_compatible":
        return OpenAICompatibleProvider(settings)
    return DisabledProvider()

