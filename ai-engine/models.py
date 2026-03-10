"""Pydantic models for the AI Engine API.

Defines request and response schemas for telemetry analysis, anomaly detection,
action planning, and action evaluation endpoints.
"""

from __future__ import annotations

from typing import Any

from pydantic import BaseModel, Field


# ---------------------------------------------------------------------------
# Analysis
# ---------------------------------------------------------------------------

class AnalysisRequest(BaseModel):
    """Request body for the /analyze endpoint."""

    metrics: list[dict[str, Any]] = Field(
        default_factory=list,
        description="List of metric data points (name, value, timestamp, labels).",
    )
    logs: list[dict[str, Any]] = Field(
        default_factory=list,
        description="List of log entries (message, level, source, timestamp).",
    )
    context: dict[str, Any] = Field(
        default_factory=dict,
        description="Additional context such as environment, service name, or recent changes.",
    )


class AnalysisResponse(BaseModel):
    """Response body for the /analyze endpoint."""

    findings: list[dict[str, Any]] = Field(
        default_factory=list,
        description="Detected issues and observations.",
    )
    recommendations: list[str] = Field(
        default_factory=list,
        description="Actionable recommendations.",
    )
    confidence: float = Field(
        default=0.0,
        ge=0.0,
        le=1.0,
        description="Overall confidence score (0-1).",
    )
    reasoning: str = Field(
        default="",
        description="Explanation of the analysis reasoning.",
    )


# ---------------------------------------------------------------------------
# Anomaly Detection
# ---------------------------------------------------------------------------

class AnomalyPoint(BaseModel):
    """A single detected anomaly point."""

    index: int = Field(description="Index of the anomalous value in the input list.")
    value: float = Field(description="The anomalous metric value.")
    score: float = Field(description="Anomaly score (higher means more anomalous).")
    method: str = Field(description="Detection method that flagged the anomaly.")


class AnomalyRequest(BaseModel):
    """Request body for the /detect-anomalies endpoint."""

    metric_name: str = Field(description="Name of the metric being analyzed.")
    values: list[float] = Field(description="Ordered list of metric values.")
    timestamps: list[str] = Field(
        default_factory=list,
        description="Optional ISO-8601 timestamps corresponding to values.",
    )


class AnomalyResponse(BaseModel):
    """Response body for the /detect-anomalies endpoint."""

    anomalies: list[AnomalyPoint] = Field(
        default_factory=list,
        description="List of detected anomaly points.",
    )
    summary: str = Field(
        default="",
        description="Human-readable summary of anomaly detection results.",
    )


# ---------------------------------------------------------------------------
# Planning
# ---------------------------------------------------------------------------

class ActionItem(BaseModel):
    """A single action within a remediation plan."""

    type: str = Field(description="Action type (e.g. scale, restart, rollback, alert).")
    target: str = Field(description="Target resource (e.g. service name, pod, cluster).")
    params: dict[str, Any] = Field(
        default_factory=dict,
        description="Parameters for the action.",
    )
    priority: int = Field(
        default=3,
        ge=1,
        le=5,
        description="Priority level 1 (highest) to 5 (lowest).",
    )
    risk_level: str = Field(
        default="low",
        description="Risk level: low, medium, high, critical.",
    )


class PlanRequest(BaseModel):
    """Request body for the /plan endpoint."""

    findings: list[dict[str, Any]] = Field(
        default_factory=list,
        description="Findings from prior analysis.",
    )
    constraints: dict[str, Any] = Field(
        default_factory=dict,
        description="Operational constraints (budget, downtime window, etc.).",
    )


class PlanResponse(BaseModel):
    """Response body for the /plan endpoint."""

    actions: list[ActionItem] = Field(
        default_factory=list,
        description="Ordered list of recommended actions.",
    )
    reasoning: str = Field(
        default="",
        description="Explanation of the planning rationale.",
    )


# ---------------------------------------------------------------------------
# Evaluation
# ---------------------------------------------------------------------------

class EvaluateRequest(BaseModel):
    """Request body for the /evaluate endpoint."""

    action: dict[str, Any] = Field(
        description="The proposed action to evaluate.",
    )
    context: dict[str, Any] = Field(
        default_factory=dict,
        description="Current system context for evaluation.",
    )


class EvaluateResponse(BaseModel):
    """Response body for the /evaluate endpoint."""

    approved: bool = Field(
        default=False,
        description="Whether the action is approved for execution.",
    )
    risk_score: float = Field(
        default=0.0,
        ge=0.0,
        le=1.0,
        description="Estimated risk score (0 = safe, 1 = dangerous).",
    )
    reasoning: str = Field(
        default="",
        description="Explanation of the evaluation decision.",
    )
    conditions: list[str] = Field(
        default_factory=list,
        description="Conditions that must be met before executing the action.",
    )
