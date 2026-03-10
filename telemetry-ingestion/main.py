"""Telemetry Ingestion Service - FastAPI application.

Collects telemetry data (metrics, logs, events) from multiple sources
and publishes them to the event bus for downstream processing.
"""

from __future__ import annotations

import asyncio
import logging
import uuid
from collections import deque
from contextlib import asynccontextmanager
from datetime import datetime, timezone
from typing import Any, AsyncGenerator

from fastapi import FastAPI, HTTPException

from config import settings
from connectors.cloud_connector import MockCloudConnector
from connectors.event_bus_client import EventBusClient
from collectors.kafka_consumer import KafkaMetricsConsumer
from collectors.otel_collector import OTelCollector
from models import IngestResponse, LogRecord, MetricPoint, TelemetryEvent

logger = logging.getLogger("telemetry-ingestion")

# In-memory stores for recent telemetry (bounded ring buffers)
recent_metrics: deque[dict[str, Any]] = deque(maxlen=1000)
recent_logs: deque[dict[str, Any]] = deque(maxlen=1000)
recent_events: deque[dict[str, Any]] = deque(maxlen=1000)

# Global references to long-running components
_event_bus_client: EventBusClient | None = None
_kafka_consumer: KafkaMetricsConsumer | None = None
_otel_collector: OTelCollector | None = None
_mock_connector: MockCloudConnector | None = None
_mock_task: asyncio.Task[None] | None = None
_connected_sources: list[dict[str, Any]] = []


async def _run_mock_generator(connector: MockCloudConnector, bus: EventBusClient) -> None:
    """Continuously generate mock telemetry data and publish to the event bus."""
    while True:
        try:
            metrics, logs, events = connector.generate()

            for metric in metrics:
                payload = metric.model_dump(mode="json")
                recent_metrics.append(payload)
                await bus.publish("telemetry.metrics", payload)

            for log_record in logs:
                payload = log_record.model_dump(mode="json")
                recent_logs.append(payload)
                await bus.publish("telemetry.logs", payload)

            for event in events:
                payload = event.model_dump(mode="json")
                recent_events.append(payload)
                await bus.publish("telemetry.events", payload)

        except Exception:
            logger.exception("Error in mock telemetry generator")

        await asyncio.sleep(5)


@asynccontextmanager
async def lifespan(app: FastAPI) -> AsyncGenerator[None, None]:
    """Manage application startup and shutdown lifecycle."""
    global _event_bus_client, _kafka_consumer, _otel_collector
    global _mock_connector, _mock_task, _connected_sources

    logging.basicConfig(
        level=getattr(logging, settings.LOG_LEVEL.upper(), logging.INFO),
        format="%(asctime)s | %(name)s | %(levelname)s | %(message)s",
    )
    logger.info("Starting Telemetry Ingestion service")

    # Initialize event bus client
    _event_bus_client = EventBusClient(base_url=settings.NATS_HTTP_URL)
    _connected_sources.append({
        "name": "event-bus",
        "type": "nats-http-bridge",
        "url": settings.NATS_HTTP_URL,
        "status": "connected",
    })

    # Initialize Kafka consumer
    _kafka_consumer = KafkaMetricsConsumer(
        brokers=settings.KAFKA_BROKERS,
        mock_mode=settings.MOCK_MODE,
    )
    await _kafka_consumer.start()
    _connected_sources.append({
        "name": "kafka",
        "type": "kafka-consumer",
        "brokers": settings.KAFKA_BROKERS,
        "status": "connected" if not settings.MOCK_MODE else "mock",
    })

    # Initialize OpenTelemetry collector
    _otel_collector = OTelCollector(
        endpoint=settings.OTEL_ENDPOINT,
        event_bus=_event_bus_client,
        mock_mode=settings.MOCK_MODE,
    )
    await _otel_collector.start()
    _connected_sources.append({
        "name": "otel-collector",
        "type": "opentelemetry",
        "endpoint": settings.OTEL_ENDPOINT,
        "status": "connected" if not settings.MOCK_MODE else "mock",
    })

    # Start mock data generators if enabled
    if settings.MOCK_MODE:
        logger.info("Mock mode enabled - starting synthetic telemetry generators")
        _mock_connector = MockCloudConnector()
        _mock_task = asyncio.create_task(_run_mock_generator(_mock_connector, _event_bus_client))
        _connected_sources.append({
            "name": "mock-cloud",
            "type": "mock-connector",
            "status": "generating",
        })

    logger.info(
        "Telemetry Ingestion service started on %s:%d (mock_mode=%s)",
        settings.HOST,
        settings.PORT,
        settings.MOCK_MODE,
    )

    yield

    # Shutdown
    logger.info("Shutting down Telemetry Ingestion service")

    if _mock_task is not None:
        _mock_task.cancel()
        try:
            await _mock_task
        except asyncio.CancelledError:
            pass

    if _kafka_consumer is not None:
        await _kafka_consumer.stop()

    if _otel_collector is not None:
        await _otel_collector.stop()

    if _event_bus_client is not None:
        await _event_bus_client.close()

    logger.info("Telemetry Ingestion service stopped")


app = FastAPI(
    title="Telemetry Ingestion Service",
    description="Collects telemetry from multiple sources and publishes to the event bus.",
    version="1.0.0",
    lifespan=lifespan,
)


# ---------------------------------------------------------------------------
# Health
# ---------------------------------------------------------------------------

@app.get("/health")
async def health() -> dict[str, Any]:
    """Return service health status and component states."""
    bus_healthy = False
    if _event_bus_client is not None:
        bus_healthy = await _event_bus_client.health()

    return {
        "status": "healthy",
        "service": "telemetry-ingestion",
        "timestamp": datetime.now(timezone.utc).isoformat(),
        "event_bus": "reachable" if bus_healthy else "unreachable",
        "mock_mode": settings.MOCK_MODE,
        "buffers": {
            "metrics": len(recent_metrics),
            "logs": len(recent_logs),
            "events": len(recent_events),
        },
    }


# ---------------------------------------------------------------------------
# Metrics
# ---------------------------------------------------------------------------

@app.get("/api/v1/metrics")
async def list_metrics(limit: int = 50) -> dict[str, Any]:
    """Return the most recent ingested metrics.

    Args:
        limit: Maximum number of metrics to return (default 50, max 1000).
    """
    limit = min(max(limit, 1), 1000)
    items = list(recent_metrics)[-limit:]
    return {
        "count": len(items),
        "metrics": items,
    }


@app.post("/api/v1/metrics/ingest", response_model=IngestResponse)
async def ingest_metric(point: MetricPoint) -> IngestResponse:
    """Ingest a single metric data point.

    The metric is stored in the recent-metrics buffer and published
    to the ``telemetry.metrics`` subject on the event bus.
    """
    event_id = str(uuid.uuid4())
    payload = point.model_dump(mode="json")
    recent_metrics.append(payload)

    if _event_bus_client is not None:
        try:
            await _event_bus_client.publish("telemetry.metrics", payload)
        except Exception as exc:
            logger.warning("Failed to publish metric to event bus: %s", exc)
            return IngestResponse(
                status="accepted",
                event_id=event_id,
                message="Metric buffered locally; event bus publish failed",
            )

    return IngestResponse(
        status="accepted",
        event_id=event_id,
        message="Metric ingested successfully",
    )


# ---------------------------------------------------------------------------
# Logs
# ---------------------------------------------------------------------------

@app.post("/api/v1/logs/ingest", response_model=IngestResponse)
async def ingest_log(record: LogRecord) -> IngestResponse:
    """Ingest a single log record.

    The log is stored in the recent-logs buffer and published
    to the ``telemetry.logs`` subject on the event bus.
    """
    event_id = str(uuid.uuid4())
    payload = record.model_dump(mode="json")
    recent_logs.append(payload)

    if _event_bus_client is not None:
        try:
            await _event_bus_client.publish("telemetry.logs", payload)
        except Exception as exc:
            logger.warning("Failed to publish log to event bus: %s", exc)
            return IngestResponse(
                status="accepted",
                event_id=event_id,
                message="Log buffered locally; event bus publish failed",
            )

    return IngestResponse(
        status="accepted",
        event_id=event_id,
        message="Log ingested successfully",
    )


# ---------------------------------------------------------------------------
# Events
# ---------------------------------------------------------------------------

@app.post("/api/v1/events/ingest", response_model=IngestResponse)
async def ingest_event(event: TelemetryEvent) -> IngestResponse:
    """Ingest a raw telemetry event.

    The event is stored in the recent-events buffer and published
    to the ``telemetry.events`` subject on the event bus.
    """
    payload = event.model_dump(mode="json")
    recent_events.append(payload)

    if _event_bus_client is not None:
        try:
            await _event_bus_client.publish("telemetry.events", payload)
        except Exception as exc:
            logger.warning("Failed to publish event to event bus: %s", exc)
            return IngestResponse(
                status="accepted",
                event_id=event.id,
                message="Event buffered locally; event bus publish failed",
            )

    return IngestResponse(
        status="accepted",
        event_id=event.id,
        message="Event ingested successfully",
    )


# ---------------------------------------------------------------------------
# Sources
# ---------------------------------------------------------------------------

@app.get("/api/v1/sources")
async def list_sources() -> dict[str, Any]:
    """List all connected telemetry sources and their statuses."""
    return {
        "count": len(_connected_sources),
        "sources": _connected_sources,
    }


# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    import uvicorn

    uvicorn.run(
        "main:app",
        host=settings.HOST,
        port=settings.PORT,
        log_level=settings.LOG_LEVEL.lower(),
        reload=False,
    )
