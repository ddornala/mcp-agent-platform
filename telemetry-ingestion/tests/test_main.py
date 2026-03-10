"""Tests for the Telemetry Ingestion service.

Covers health checks, metric/log ingestion endpoints, and Pydantic
model validation.  All tests use the FastAPI TestClient so no real
network calls or Kafka/NATS connections are required.
"""

from __future__ import annotations

import sys
import os
from datetime import datetime, timezone

import pytest
from fastapi.testclient import TestClient

# Ensure the package root is importable
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

# Force mock mode before importing the app
os.environ["MOCK_MODE"] = "true"

from main import app  # noqa: E402
from models import IngestResponse, LogRecord, MetricPoint, TelemetryEvent  # noqa: E402


@pytest.fixture(scope="module")
def client() -> TestClient:
    """Create a TestClient with lifespan events."""
    with TestClient(app) as c:
        yield c


# ---------------------------------------------------------------------------
# Health check
# ---------------------------------------------------------------------------

class TestHealthCheck:
    """Tests for the /health endpoint."""

    def test_health_returns_200(self, client: TestClient) -> None:
        response = client.get("/health")
        assert response.status_code == 200

    def test_health_contains_service_name(self, client: TestClient) -> None:
        data = client.get("/health").json()
        assert data["service"] == "telemetry-ingestion"

    def test_health_contains_status(self, client: TestClient) -> None:
        data = client.get("/health").json()
        assert data["status"] == "healthy"

    def test_health_reports_mock_mode(self, client: TestClient) -> None:
        data = client.get("/health").json()
        assert "mock_mode" in data

    def test_health_reports_buffer_counts(self, client: TestClient) -> None:
        data = client.get("/health").json()
        assert "buffers" in data
        assert "metrics" in data["buffers"]
        assert "logs" in data["buffers"]
        assert "events" in data["buffers"]


# ---------------------------------------------------------------------------
# Metric ingestion
# ---------------------------------------------------------------------------

class TestMetricIngest:
    """Tests for the POST /api/v1/metrics/ingest endpoint."""

    def test_ingest_metric_accepted(self, client: TestClient) -> None:
        payload = {
            "name": "cpu_utilization",
            "value": 72.5,
            "unit": "percent",
            "dimensions": {"region": "us-east-1"},
            "resource_id": "vm-001",
            "provider": "aws",
        }
        response = client.post("/api/v1/metrics/ingest", json=payload)
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "accepted"
        assert data["event_id"] != ""

    def test_ingest_metric_minimal(self, client: TestClient) -> None:
        """Only the required fields (name, value) should be needed."""
        payload = {"name": "requests_total", "value": 1234.0}
        response = client.post("/api/v1/metrics/ingest", json=payload)
        assert response.status_code == 200
        assert response.json()["status"] == "accepted"

    def test_ingest_metric_missing_name(self, client: TestClient) -> None:
        """Missing required field should return 422."""
        payload = {"value": 42.0}
        response = client.post("/api/v1/metrics/ingest", json=payload)
        assert response.status_code == 422

    def test_list_metrics_after_ingest(self, client: TestClient) -> None:
        """Ingested metrics should appear in the GET listing."""
        payload = {
            "name": "test_list_metric",
            "value": 99.9,
            "unit": "test",
            "provider": "test",
        }
        client.post("/api/v1/metrics/ingest", json=payload)
        response = client.get("/api/v1/metrics", params={"limit": 100})
        assert response.status_code == 200
        data = response.json()
        assert data["count"] > 0
        names = [m["name"] for m in data["metrics"]]
        assert "test_list_metric" in names


# ---------------------------------------------------------------------------
# Log ingestion
# ---------------------------------------------------------------------------

class TestLogIngest:
    """Tests for the POST /api/v1/logs/ingest endpoint."""

    def test_ingest_log_accepted(self, client: TestClient) -> None:
        payload = {
            "message": "Service started successfully",
            "level": "info",
            "source": "api-gateway",
            "resource_id": "svc-001",
            "attributes": {"version": "1.2.3"},
        }
        response = client.post("/api/v1/logs/ingest", json=payload)
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "accepted"
        assert data["event_id"] != ""

    def test_ingest_log_minimal(self, client: TestClient) -> None:
        """Only the message field is required."""
        payload = {"message": "Hello from test"}
        response = client.post("/api/v1/logs/ingest", json=payload)
        assert response.status_code == 200
        assert response.json()["status"] == "accepted"

    def test_ingest_log_missing_message(self, client: TestClient) -> None:
        """Missing required field should return 422."""
        payload = {"level": "error"}
        response = client.post("/api/v1/logs/ingest", json=payload)
        assert response.status_code == 422


# ---------------------------------------------------------------------------
# Model validation
# ---------------------------------------------------------------------------

class TestModels:
    """Tests for Pydantic model validation and defaults."""

    def test_metric_point_defaults(self) -> None:
        m = MetricPoint(name="test", value=1.0)
        assert m.unit == ""
        assert m.dimensions == {}
        assert m.provider == "unknown"
        assert m.resource_id == ""
        assert isinstance(m.timestamp, datetime)

    def test_metric_point_full(self) -> None:
        ts = datetime(2025, 1, 15, 12, 0, 0, tzinfo=timezone.utc)
        m = MetricPoint(
            name="mem_used",
            value=8192.0,
            unit="megabytes",
            dimensions={"region": "eu-west-1", "az": "a"},
            timestamp=ts,
            resource_id="vm-100",
            provider="azure",
        )
        assert m.name == "mem_used"
        assert m.value == 8192.0
        assert m.dimensions["region"] == "eu-west-1"
        assert m.provider == "azure"

    def test_log_record_defaults(self) -> None:
        r = LogRecord(message="test log")
        assert r.level == "info"
        assert r.source == ""
        assert r.attributes == {}
        assert isinstance(r.timestamp, datetime)

    def test_telemetry_event_auto_id(self) -> None:
        e = TelemetryEvent(type="test")
        assert e.id != ""
        assert len(e.id) == 36  # UUID v4

    def test_telemetry_event_preserves_id(self) -> None:
        e = TelemetryEvent(id="custom-id-123", type="alert")
        assert e.id == "custom-id-123"

    def test_ingest_response_fields(self) -> None:
        r = IngestResponse(status="accepted", event_id="abc-123", message="OK")
        assert r.status == "accepted"
        assert r.event_id == "abc-123"
        assert r.message == "OK"

    def test_metric_point_serialization(self) -> None:
        m = MetricPoint(name="test", value=42.0, unit="count")
        data = m.model_dump(mode="json")
        assert isinstance(data, dict)
        assert data["name"] == "test"
        assert data["value"] == 42.0
        assert "timestamp" in data

    def test_telemetry_event_data_dict(self) -> None:
        e = TelemetryEvent(
            type="scaling",
            data={"action": "scale-up", "replicas": 5},
            metadata={"provider": "aws"},
        )
        assert e.data["action"] == "scale-up"
        assert e.metadata["provider"] == "aws"
