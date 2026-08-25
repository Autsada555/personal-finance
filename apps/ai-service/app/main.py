from __future__ import annotations

from fastapi import FastAPI, HTTPException, status

from app.config import Settings
from app.models import ExplainRequest, ExplainResponse
from app.providers import AIProvider, ProviderUnavailable, build_provider


def create_app(settings: Settings | None = None, provider: AIProvider | None = None) -> FastAPI:
    resolved_settings = settings or Settings.from_environment()
    resolved_provider = provider or build_provider(resolved_settings)
    app = FastAPI(
        title="Personal Finance AI Service",
        version="0.1.0",
        docs_url="/docs" if resolved_settings.environment != "production" else None,
        redoc_url=None,
    )

    @app.get("/health")
    async def health() -> dict[str, dict[str, str]]:
        return {"data": {"status": "ok"}}

    @app.get("/ready")
    async def ready() -> dict[str, dict[str, str]]:
        state = "disabled" if resolved_provider.name == "disabled" else "ready"
        return {"data": {"status": state, "provider": resolved_provider.name}}

    @app.post("/v1/explain", response_model=ExplainResponse)
    async def explain(request: ExplainRequest) -> ExplainResponse:
        try:
            answer = await resolved_provider.explain(request)
        except ProviderUnavailable as exc:
            raise HTTPException(
                status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
                detail={"code": "AI_UNAVAILABLE", "message": str(exc)},
            ) from exc
        return ExplainResponse(answer=answer, provider=resolved_provider.name)

    return app


app = create_app()

