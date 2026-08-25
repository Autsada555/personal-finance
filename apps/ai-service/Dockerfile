FROM python:3.13.15-slim AS build
RUN pip install --no-cache-dir uv==0.12.5
WORKDIR /src
COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev
COPY app ./app

FROM python:3.13.15-slim
RUN useradd --create-home --uid 10001 app
WORKDIR /app
COPY --from=build /src/.venv /app/.venv
COPY --from=build /src/app /app/app
USER app
ENV PATH="/app/.venv/bin:$PATH"
EXPOSE 8000
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8000", "--no-access-log"]

