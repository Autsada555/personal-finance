from __future__ import annotations

from pydantic import BaseModel, ConfigDict, Field


class ToolResult(BaseModel):
    model_config = ConfigDict(extra="forbid")

    tool: str = Field(min_length=1, max_length=80)
    data: dict[str, str | int | bool | None]


class ExplainRequest(BaseModel):
    model_config = ConfigDict(extra="forbid")

    question: str = Field(min_length=1, max_length=2000)
    locale: str = Field(default="th", pattern="^(th|en)$")
    tool_results: list[ToolResult] = Field(default_factory=list, max_length=20)


class ExplainResponse(BaseModel):
    answer: str
    provider: str
    authoritative_calculations: bool = False

