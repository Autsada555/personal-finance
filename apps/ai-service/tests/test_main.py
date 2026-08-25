from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.providers import DisabledProvider, LocalTemplateProvider


def settings(provider: str) -> Settings:
    return Settings("test", provider, "", "https://invalid.example", "", 1.0)


def test_health_and_disabled_readiness() -> None:
    client = TestClient(create_app(settings("disabled"), DisabledProvider()))
    assert client.get("/health").status_code == 200
    response = client.get("/ready")
    assert response.status_code == 200
    assert response.json()["data"]["status"] == "disabled"


def test_disabled_provider_degrades_gracefully() -> None:
    client = TestClient(create_app(settings("disabled"), DisabledProvider()))
    response = client.post("/v1/explain", json={"question": "How much did I spend?"})
    assert response.status_code == 503
    assert response.json()["detail"]["code"] == "AI_UNAVAILABLE"


def test_local_provider_only_explains_supplied_tool_results() -> None:
    client = TestClient(create_app(settings("local"), LocalTemplateProvider()))
    response = client.post(
        "/v1/explain",
        json={
            "question": "ค่าอาหารเท่าไหร่",
            "locale": "th",
            "tool_results": [{"tool": "get_expense_by_category", "data": {"amount": "4250.00", "currency": "THB"}}],
        },
    )
    assert response.status_code == 200
    assert "4250.00" in response.json()["answer"]
    assert response.json()["authoritative_calculations"] is False


def test_unknown_fields_are_rejected() -> None:
    client = TestClient(create_app(settings("local"), LocalTemplateProvider()))
    response = client.post("/v1/explain", json={"question": "test", "raw_sql": "select *"})
    assert response.status_code == 422

