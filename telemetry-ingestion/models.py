"""Pydantic models for the Telemetry Ingestion service.

Defines the core data models for metrics, logs, events, and API responses
used throughout the ingestion pipeline.
"""

from __future__ import annotations

import uuid
from datetime import datetime, timezone
from typing import Any

from pydantic import BaseModel, Field


class MetricPoint(BaseModel):
    """A single metric data point from any telemetry source.

    Represents a timestamped numeric measurement with dimensional metadata,
    suitable for time-series storage and aggregation.
    """

    name: str = Field(..., description="Metric name, e.g. 'cpu_utilization'")
    value: float = Field(..., description="Numeric value of the metric")
    unit: str = Field(default="", description="Unit of measurement, e.g. 'percent', 'bytes'")
    dimensions: dict[str, str] = Field(
        default_factory=dict,
        description="Key-value pairs for metric dimensions (region, cluster, etc.)",
    )
    timestamp: datetime = Field(
        default_factory=lambda: datetime.now(timezone.utc),
        description="Timestamp of the measurement in UTC",
    )
    resource_id: str = Field(default="", description="Identifier of the resource being measured")
    provider: str = Field(default="unknown", description="Cloud provider or source system")


class LogRecord(BaseModel):
    """A structured log entry from any telemetry source.

    Captures log messages with severity, source attribution, and
    extensible attributes for correlation and filtering.
    """

    message: str = Field(..., description="Log message content")
    level: str = Field(default="info", description="Log severity level (debug, info, warn, error, fatal)")
    source: str = Field(default="", description="Origin system or service name")
    timestamp: datetime = Field(
        default_factory=lambda: datetime.now(timezone.utc),
        description="Timestamp of the log entry in UTC",
    )
    resource_id: str = Field(default="", description="Identifier of the resource that generated the log")
    attributes: dict[str, Any] = Field(
        default_factory=dict,
        description="Additional structured attributes for the log entry",
    )


class TelemetryEvent(BaseModel):
    """A generic telemetry event for the ingestion pipeline.

    Wraps arbitrary event data with standard envelope fields for
    routing, deduplication, and metadata enrichment.
    """

    id: str = Field(
        default_factory=lambda: str(uuid.uuid4()),
        description="Unique event identifier",
    )
    type: str = Field(..., description="Event type, e.g. 'metric', 'log', 'alert', 'scaling'")
    source: str = Field(default="", description="Origin system or connector name")
    data: dict[str, Any] = Field(
        default_factory=dict,
        description="Event payload data",
    )
    timestamp: datetime = Field(
        default_factory=lambda: datetime.now(timezone.utc),
        description="Event timestamp in UTC",
    )
    metadata: dict[str, Any] = Field(
        default_factory=dict,
        description="Additional metadata for routing and processing",
    )


class IngestResponse(BaseModel):
    """Standard response returned after ingesting telemetry data."""

    status: str = Field(..., description="Ingestion status: 'accepted', 'rejected', 'error'")
    event_id: str = Field(default="", description="Assigned event ID for tracking")
    message: str = Field(default="", description="Human-readable status message")
