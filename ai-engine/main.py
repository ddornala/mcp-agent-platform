"""AI Engine -- FastAPI application entry point.

The core intelligence layer for the MCP Agent Platform, providing
LLM-powered telemetry analysis, anomaly detection, decision planning,
and action evaluation via a RESTful API.
"""

from __future__ import annotations

import logging
from contextlib import asynccontextmanager
from datetime import datetime, timezone
from typing import Any, AsyncIterator

from fastapi import FastAPI, HTTPException
from prometheus_client import Counter, Histogram, generate_latest
from starlette.responses import PlainTextResponse

from anomaly_detection.detector import AnomalyDetector
from config import settings
from decision_planner.planner import DecisionPlanner
from llm_interface.client import LLMClient, MockLLMClient
from models import (
    AnalysisRequest,
    AnalysisResponse,
    AnomalyRequest,
    AnomalyResponse,
    AnomalyPoint,
    EvaluateRequest,
    EvaluateResponse,
    PlanRequest,
    PlanResponse,
)

# ---------------------------------------------------------------------------
# Logging
# ---------------------------------------------------------------------------

logging.basicConfig(
    level=getattr(logging, settings.LOG_LEVEL.upper(), logging.INFO),
    format="%(asctime)s  %(levelname)-8s  %(name)s  %(message)s",
)
logger = logging.getLogger("ai_engine")

# ---------------------------------------------------------------------------
# Prometheus metrics
# ---------------------------------------------------------------------------

REQUEST_COUNT = Counter(
    "ai_engine_requests_total",
    "Total requests to AI Engine endpoints",
    ["endpoint", "status"],
)
REQUEST_LATENCY = Histogram(
    "ai_engine_request_duration_seconds",
    "Request latency in seconds",
    ["endpoint"],
)
ANOMALIES_DETECTED = Counter(
    "ai_engine_anomalies_detected_total",
    "Total anomalies detected",
    ["method"],
)

# ---------------------------------------------------------------------------
# Application-scoped singletons
# ---------------------------------------------------------------------------

anomaly_detector = AnomalyDetector()
llm_client: Any = None
planner: DecisionPlanner | None = None


@asynccontextmanager
async def lifespan(app: FastAPI) -> AsyncIterator[None]:
    """Application lifespan handler -- initializes LLM client and planner."""
    global llm_client, planner

    if settings.MOCK_LLM:
        logger.info("Using MockLLMClient (MOCK_LLM=True)")
        llm_client = MockLLMClient()
    else:
        logger.info(
            "Initializing LLMClient provider=%s model=%s",
            settings.LLM_PROVIDER,
            settings.ANTHROPIC_MODEL
            if settings.LLM_PROVIDER == "anthropic"
            else settings.OPENAI_MODEL,
        )
        api_key = (
            settings.ANTHROPIC_API_KEY
            if settings.LLM_PROVIDER == "anthropic"
            else settings.OPENAI_API_KEY
        )
        model = (
            settings.ANTHROPIC_MODEL
            if settings.LLM_PROVIDER == "anthropic"
            else settings.OPENAI_MODEL
        )
        llm_client = LLMClient(
            provider=settings.LLM_PROVIDER,
            api_key=api_key,
            model=model,
        )

    planner = DecisionPlanner(
        llm_client=llm_client,
        anomaly_detector=anomaly_detector,
        policy_engine_url=None,  # Will be set when policy engine is deployed.
    )

    logger.info("AI Engine started on %s:%d", settings.HOST, settings.PORT)
    yield
    logger.info("AI Engine shutting down")


# ---------------------------------------------------------------------------
# FastAPI application
# ---------------------------------------------------------------------------

app = FastAPI(
    title="AI Engine",
    description=(
        "Core intelligence layer for the MCP Agent Platform. "
        "Provides LLM-powered analysis, anomaly detection, "
        "decision planning, and action evaluation."
    ),
    version="1.0.0",
    lifespan=lifespan,
)


# ---------------------------------------------------------------------------
# Health & metrics
# ---------------------------------------------------------------------------


@app.get("/health", tags=["System"])
async def health() -> dict[str, Any]:
    """Return service health status and configuration summary."""
    return {
        "status": "healthy",
        "service": "ai-engine",
        "timestamp": datetime.now(timezone.utc).isoformat(),
        "config": {
            "llm_provider": settings.LLM_PROVIDER,
            "mock_llm": settings.MOCK_LLM,
            "model": (
                settings.ANTHROPIC_MODEL
                if settings.LLM_PROVIDER == "anthropic"
                else settings.OPENAI_MODEL
            ),
        },
    }


@app.get("/metrics", tags=["System"])
async def metrics() -> PlainTextResponse:
    """Expose Prometheus metrics."""
    return PlainTextResponse(
        content=generate_latest().decode("utf-8"),
        media_type="text/plain; version=0.0.4; charset=utf-8",
    )


# ---------------------------------------------------------------------------
# Analysis endpoint
# ---------------------------------------------------------------------------


@app.post(
    "/api/v1/analyze",
    response_model=AnalysisResponse,
    tags=["Analysis"],
    summary="Analyze telemetry data",
)
async def analyze(request: AnalysisRequest) -> AnalysisResponse:
    """Analyze telemetry data using LLM reasoning and anomaly detection.

    Accepts metrics, logs, and operational context, then returns findings,
    recommendations, a confidence score, and reasoning.
    """
    with REQUEST_LATENCY.labels(endpoint="analyze").time():
        try:
            assert planner is not None, "Planner not initialized"
            result = await planner.analyze(request)
            REQUEST_COUNT.labels(endpoint="analyze", status="success").inc()
            return result
        except Exception as exc:
            REQUEST_COUNT.labels(endpoint="analyze", status="error").inc()
            logger.exception("Analysis failed")
            raise HTTPException(status_code=500, detail=str(exc)) from exc


# ---------------------------------------------------------------------------
# Anomaly detection endpoint
# ---------------------------------------------------------------------------


@app.post(
    "/api/v1/detect-anomalies",
    response_model=AnomalyResponse,
    tags=["Anomaly Detection"],
    summary="Run anomaly detection on metrics",
)
async def detect_anomalies(request: AnomalyRequest) -> AnomalyResponse:
    """Run statistical and ML-based anomaly detection on a metric's values.

    Uses Z-score, IQR, and Isolation Forest methods, merging the results
    into a single deduplicated list.
    """
    with REQUEST_LATENCY.labels(endpoint="detect_anomalies").time():
        try:
            if len(request.values) < 3:
                raise HTTPException(
                    status_code=400,
                    detail="At least 3 values are required for anomaly detection.",
                )

            result = anomaly_detector.detect_all(request.values)
            anomaly_detector.update_thresholds(request.metric_name, request.values)

            anomalies = [
                AnomalyPoint(
                    index=a["index"],
                    value=a["value"],
                    score=a["score"],
                    method=", ".join(a["methods"]) if isinstance(a.get("methods"), list) else str(a.get("methods", "unknown")),
                )
                for a in result["anomalies"]
            ]

            for a in result["anomalies"]:
                methods = a.get("methods", [])
                if isinstance(methods, list):
                    for m in methods:
                        ANOMALIES_DETECTED.labels(method=m).inc()
                else:
                    ANOMALIES_DETECTED.labels(method=str(methods)).inc()

            summary = (
                f"Analyzed {result['total_points']} data points for metric "
                f"'{request.metric_name}'. Detected {result['total_anomalies']} "
                f"anomalies across Z-score, IQR, and Isolation Forest methods."
            )

            REQUEST_COUNT.labels(endpoint="detect_anomalies", status="success").inc()
            return AnomalyResponse(anomalies=anomalies, summary=summary)
        except HTTPException:
            raise
        except Exception as exc:
            REQUEST_COUNT.labels(endpoint="detect_anomalies", status="error").inc()
            logger.exception("Anomaly detection failed")
            raise HTTPException(status_code=500, detail=str(exc)) from exc


# ---------------------------------------------------------------------------
# Planning endpoint
# ---------------------------------------------------------------------------


@app.post(
    "/api/v1/plan",
    response_model=PlanResponse,
    tags=["Planning"],
    summary="Generate action plan from findings",
)
async def plan(request: PlanRequest) -> PlanResponse:
    """Generate a prioritized remediation plan from analysis findings.

    The planner uses LLM reasoning to create ordered actions, then
    optionally validates them against the policy engine.
    """
    with REQUEST_LATENCY.labels(endpoint="plan").time():
        try:
            assert planner is not None, "Planner not initialized"
            result = await planner.plan(request)
            REQUEST_COUNT.labels(endpoint="plan", status="success").inc()
            return result
        except Exception as exc:
            REQUEST_COUNT.labels(endpoint="plan", status="error").inc()
            logger.exception("Planning failed")
            raise HTTPException(status_code=500, detail=str(exc)) from exc


# ---------------------------------------------------------------------------
# Evaluation endpoint
# ---------------------------------------------------------------------------


@app.post(
    "/api/v1/evaluate",
    response_model=EvaluateResponse,
    tags=["Evaluation"],
    summary="Evaluate a proposed action",
)
async def evaluate(request: EvaluateRequest) -> EvaluateResponse:
    """Evaluate whether a proposed action is safe to execute.

    Returns an approval decision, risk score, reasoning, and any
    conditions that must be met before execution.
    """
    with REQUEST_LATENCY.labels(endpoint="evaluate").time():
        try:
            assert planner is not None, "Planner not initialized"
            result = await planner.evaluate(request)
            REQUEST_COUNT.labels(endpoint="evaluate", status="success").inc()
            return result
        except Exception as exc:
            REQUEST_COUNT.labels(endpoint="evaluate", status="error").inc()
            logger.exception("Evaluation failed")
            raise HTTPException(status_code=500, detail=str(exc)) from exc


# ---------------------------------------------------------------------------
# Provider listing endpoint
# ---------------------------------------------------------------------------


@app.get(
    "/api/v1/providers",
    tags=["Configuration"],
    summary="List available LLM providers",
)
async def list_providers() -> dict[str, Any]:
    """List available LLM providers and current configuration."""
    providers = []

    providers.append(
        {
            "name": "anthropic",
            "models": ["claude-sonnet-4-20250514", "claude-opus-4-20250514"],
            "configured": bool(settings.ANTHROPIC_API_KEY),
            "active": settings.LLM_PROVIDER == "anthropic" and not settings.MOCK_LLM,
        }
    )
    providers.append(
        {
            "name": "openai",
            "models": ["gpt-4o", "gpt-4o-mini", "gpt-4-turbo"],
            "configured": bool(settings.OPENAI_API_KEY),
            "active": settings.LLM_PROVIDER == "openai" and not settings.MOCK_LLM,
        }
    )
    providers.append(
        {
            "name": "mock",
            "models": ["mock-v1"],
            "configured": True,
            "active": settings.MOCK_LLM,
        }
    )

    return {
        "providers": providers,
        "current_provider": "mock" if settings.MOCK_LLM else settings.LLM_PROVIDER,
        "current_model": (
            "mock-v1"
            if settings.MOCK_LLM
            else (
                settings.ANTHROPIC_MODEL
                if settings.LLM_PROVIDER == "anthropic"
                else settings.OPENAI_MODEL
            )
        ),
    }


# ---------------------------------------------------------------------------
# Standalone runner
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    import uvicorn

    uvicorn.run(
        "main:app",
        host=settings.HOST,
        port=settings.PORT,
        reload=True,
        log_level=settings.LOG_LEVEL.lower(),
    )
