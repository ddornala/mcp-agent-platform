"""OpenTelemetry collector for the Telemetry Ingestion service.

Receives OTLP metrics, traces, and logs and converts them to the
internal MetricPoint / LogRecord format before publishing to the
event bus via the HTTP bridge.
"""

from __future__ import annotations

import logging
from datetime import datetime, timezone
from typing import Any

from models import LogRecord, MetricPoint
from connectors.event_bus_client import EventBusClient

logger = logging.getLogger("telemetry-ingestion.otel")


class OTelCollector:
    """Collector that bridges OpenTelemetry OTLP data into the platform.

    In production mode it would start a gRPC server on the configured
    OTEL endpoint to receive OTLP exports.  In mock mode it simply logs
    readiness without opening any ports.
    """

    def __init__(
        self,
        endpoint: str,
        event_bus: EventBusClient,
        mock_mode: bool = True,
    ) -> None:
        self._endpoint = endpoint
        self._event_bus = event_bus
        self._mock_mode = mock_mode
        self._running = False

    # ------------------------------------------------------------------
    # Lifecycle
    # ------------------------------------------------------------------

    async def start(self) -> None:
        """Start the collector.

        In mock mode this is a no-op.  In production mode it would
        initialize the OTLP gRPC receiver.
        """
        if self._mock_mode:
            logger.info("OTelCollector running in mock mode (endpoint=%s)", self._endpoint)
        else:
            logger.info("OTelCollector connecting to OTLP endpoint %s", self._endpoint)
            # Production: initialize opentelemetry-sdk TracerProvider,
            # MeterProvider, and LoggerProvider with OTLP exporters.
        self._running = True

    async def stop(self) -> None:
        """Stop the collector and release resources."""
        self._running = False
        logger.info("OTelCollector stopped")

    # ------------------------------------------------------------------
    # OTLP conversion helpers
    # ------------------------------------------------------------------

    def convert_metric(self, otlp_metric: dict[str, Any]) -> MetricPoint:
        """Convert an OTLP metric payload to the internal MetricPoint model.

        Args:
            otlp_metric: Dictionary following the OTLP Metric schema.

        Returns:
            A ``MetricPoint`` instance ready for event-bus publishing.
        """
        # Extract common fields with safe fallbacks
        name: str = otlp_metric.get("name", "unknown")
        value: float = float(otlp_metric.get("value", 0.0))
        unit: str = otlp_metric.get("unit", "")

        dimensions: dict[str, str] = {}
        for attr in otlp_metric.get("attributes", []):
            key = attr.get("key", "")
            val = attr.get("value", {})
            if isinstance(val, dict):
                dimensions[key] = str(val.get("stringValue", val.get("intValue", "")))
            else:
                dimensions[key] = str(val)

        resource_id = dimensions.pop("resource_id", otlp_metric.get("resource_id", ""))
        provider = dimensions.pop("provider", otlp_metric.get("provider", "otel"))

        timestamp_ns: int | None = otlp_metric.get("time_unix_nano")
        if timestamp_ns is not None:
            ts = datetime.fromtimestamp(timestamp_ns / 1e9, tz=timezone.utc)
        else:
            ts = datetime.now(timezone.utc)

        return MetricPoint(
            name=name,
            value=value,
            unit=unit,
            dimensions=dimensions,
            timestamp=ts,
            resource_id=resource_id,
            provider=provider,
        )

    def convert_log(self, otlp_log: dict[str, Any]) -> LogRecord:
        """Convert an OTLP log record to the internal LogRecord model.

        Args:
            otlp_log: Dictionary following the OTLP LogRecord schema.

        Returns:
            A ``LogRecord`` instance ready for event-bus publishing.
        """
        severity_map: dict[int, str] = {
            1: "debug",
            5: "debug",
            9: "info",
            13: "warn",
            17: "error",
            21: "fatal",
        }

        severity_number = otlp_log.get("severity_number", 9)
        level = severity_map.get(severity_number, "info")

        body = otlp_log.get("body", {})
        if isinstance(body, dict):
            message = body.get("stringValue", str(body))
        else:
            message = str(body)

        attributes: dict[str, Any] = {}
        for attr in otlp_log.get("attributes", []):
            key = attr.get("key", "")
            val = attr.get("value", {})
            if isinstance(val, dict):
                attributes[key] = val.get("stringValue", val.get("intValue", ""))
            else:
                attributes[key] = val

        timestamp_ns: int | None = otlp_log.get("time_unix_nano")
        if timestamp_ns is not None:
            ts = datetime.fromtimestamp(timestamp_ns / 1e9, tz=timezone.utc)
        else:
            ts = datetime.now(timezone.utc)

        return LogRecord(
            message=message,
            level=level,
            source=otlp_log.get("source", "otel"),
            timestamp=ts,
            resource_id=otlp_log.get("resource_id", ""),
            attributes=attributes,
        )

    # ------------------------------------------------------------------
    # Ingest pipeline
    # ------------------------------------------------------------------

    async def ingest_metrics(self, otlp_metrics: list[dict[str, Any]]) -> int:
        """Convert and publish a batch of OTLP metrics.

        Args:
            otlp_metrics: List of OTLP metric dictionaries.

        Returns:
            The number of metrics successfully published.
        """
        published = 0
        for raw in otlp_metrics:
            try:
                metric = self.convert_metric(raw)
                await self._event_bus.publish(
                    "telemetry.metrics",
                    metric.model_dump(mode="json"),
                )
                published += 1
            except Exception:
                logger.exception("Failed to ingest OTLP metric")
        return published

    async def ingest_logs(self, otlp_logs: list[dict[str, Any]]) -> int:
        """Convert and publish a batch of OTLP log records.

        Args:
            otlp_logs: List of OTLP log record dictionaries.

        Returns:
            The number of logs successfully published.
        """
        published = 0
        for raw in otlp_logs:
            try:
                log = self.convert_log(raw)
                await self._event_bus.publish(
                    "telemetry.logs",
                    log.model_dump(mode="json"),
                )
                published += 1
            except Exception:
                logger.exception("Failed to ingest OTLP log")
        return published
