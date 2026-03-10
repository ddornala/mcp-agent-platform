"""Cloud telemetry connectors for the Telemetry Ingestion service.

Provides a base class and concrete implementations (stubs) for pulling
telemetry from Azure Event Hub, AWS Kinesis, and GCP Pub/Sub.
A MockCloudConnector generates synthetic data for local development.
"""

from __future__ import annotations

import abc
import logging
import random
import uuid
from datetime import datetime, timezone
from typing import Any

from models import LogRecord, MetricPoint, TelemetryEvent

logger = logging.getLogger("telemetry-ingestion.cloud-connector")

# ---------------------------------------------------------------------------
# Synthetic data constants
# ---------------------------------------------------------------------------

_REGIONS = ["us-east-1", "eu-west-1", "ap-southeast-1", "us-west-2"]
_PROVIDERS = ["azure", "aws", "gcp"]
_SERVICES = ["api-gateway", "auth-service", "payment-service", "ml-inference", "data-pipeline"]
_ERROR_MESSAGES = [
    "Connection timeout to downstream service",
    "Out of memory exception in worker pool",
    "TLS certificate validation failed",
    "Rate limit exceeded for API quota",
    "Disk I/O latency above threshold",
]
_SCALING_ACTIONS = ["scale-up", "scale-down", "rebalance"]


# ---------------------------------------------------------------------------
# Base class
# ---------------------------------------------------------------------------

class CloudConnector(abc.ABC):
    """Abstract base class for cloud telemetry connectors.

    Subclasses must implement ``connect``, ``disconnect``, and
    ``fetch_telemetry`` to bridge a specific cloud streaming service
    into the ingestion pipeline.
    """

    def __init__(self, provider: str, config: dict[str, Any] | None = None) -> None:
        self.provider = provider
        self.config = config or {}
        self._connected = False

    @abc.abstractmethod
    async def connect(self) -> None:
        """Establish a connection to the cloud telemetry source."""

    @abc.abstractmethod
    async def disconnect(self) -> None:
        """Gracefully disconnect from the cloud telemetry source."""

    @abc.abstractmethod
    async def fetch_telemetry(
        self,
    ) -> tuple[list[MetricPoint], list[LogRecord], list[TelemetryEvent]]:
        """Fetch the next batch of telemetry from the source.

        Returns:
            A tuple of (metrics, logs, events).
        """

    @property
    def is_connected(self) -> bool:
        """Whether the connector is currently connected."""
        return self._connected


# ---------------------------------------------------------------------------
# Azure Event Hub (stub)
# ---------------------------------------------------------------------------

class AzureEventHubConnector(CloudConnector):
    """Stub connector for Azure Event Hub.

    Requires an Event Hub connection string and consumer group to be
    provided via the ``config`` dictionary.  Actual SDK calls are not
    implemented -- this class exists to define the expected interface.
    """

    def __init__(self, config: dict[str, Any] | None = None) -> None:
        super().__init__(provider="azure", config=config)

    async def connect(self) -> None:
        """Connect to Azure Event Hub."""
        connection_string = self.config.get("connection_string", "")
        if not connection_string:
            logger.warning("AzureEventHubConnector: no connection_string provided")
            return
        # Production: use azure.eventhub.aio.EventHubConsumerClient
        self._connected = True
        logger.info("AzureEventHubConnector connected (stub)")

    async def disconnect(self) -> None:
        """Disconnect from Azure Event Hub."""
        self._connected = False
        logger.info("AzureEventHubConnector disconnected")

    async def fetch_telemetry(
        self,
    ) -> tuple[list[MetricPoint], list[LogRecord], list[TelemetryEvent]]:
        """Fetch telemetry from Azure Event Hub (stub -- returns empty)."""
        return [], [], []


# ---------------------------------------------------------------------------
# AWS Kinesis (stub)
# ---------------------------------------------------------------------------

class AWSKinesisConnector(CloudConnector):
    """Stub connector for AWS Kinesis Data Streams.

    Requires ``stream_name`` and ``region`` in the ``config`` dictionary.
    """

    def __init__(self, config: dict[str, Any] | None = None) -> None:
        super().__init__(provider="aws", config=config)

    async def connect(self) -> None:
        """Connect to AWS Kinesis."""
        stream_name = self.config.get("stream_name", "")
        if not stream_name:
            logger.warning("AWSKinesisConnector: no stream_name provided")
            return
        # Production: use aiobotocore / boto3 Kinesis client
        self._connected = True
        logger.info("AWSKinesisConnector connected (stub)")

    async def disconnect(self) -> None:
        """Disconnect from AWS Kinesis."""
        self._connected = False
        logger.info("AWSKinesisConnector disconnected")

    async def fetch_telemetry(
        self,
    ) -> tuple[list[MetricPoint], list[LogRecord], list[TelemetryEvent]]:
        """Fetch telemetry from AWS Kinesis (stub -- returns empty)."""
        return [], [], []


# ---------------------------------------------------------------------------
# GCP Pub/Sub (stub)
# ---------------------------------------------------------------------------

class GCPPubSubConnector(CloudConnector):
    """Stub connector for Google Cloud Pub/Sub.

    Requires ``project_id`` and ``subscription`` in the ``config`` dictionary.
    """

    def __init__(self, config: dict[str, Any] | None = None) -> None:
        super().__init__(provider="gcp", config=config)

    async def connect(self) -> None:
        """Connect to GCP Pub/Sub."""
        project_id = self.config.get("project_id", "")
        if not project_id:
            logger.warning("GCPPubSubConnector: no project_id provided")
            return
        # Production: use google.cloud.pubsub_v1.SubscriberClient
        self._connected = True
        logger.info("GCPPubSubConnector connected (stub)")

    async def disconnect(self) -> None:
        """Disconnect from GCP Pub/Sub."""
        self._connected = False
        logger.info("GCPPubSubConnector disconnected")

    async def fetch_telemetry(
        self,
    ) -> tuple[list[MetricPoint], list[LogRecord], list[TelemetryEvent]]:
        """Fetch telemetry from GCP Pub/Sub (stub -- returns empty)."""
        return [], [], []


# ---------------------------------------------------------------------------
# Mock connector
# ---------------------------------------------------------------------------

class MockCloudConnector(CloudConnector):
    """Generates synthetic telemetry data for local development and testing.

    Produces realistic-looking metrics (CPU, memory, disk), occasional
    error logs, scaling events, and cost anomaly spikes to exercise
    downstream processing without real cloud infrastructure.
    """

    def __init__(self) -> None:
        super().__init__(provider="mock")
        self._connected = True
        self._tick = 0

    async def connect(self) -> None:
        """No-op -- mock connector is always connected."""
        self._connected = True

    async def disconnect(self) -> None:
        """No-op -- mock connector has no resources to release."""
        self._connected = False

    # ------------------------------------------------------------------
    # Public interface (sync for easy integration with asyncio tasks)
    # ------------------------------------------------------------------

    def generate(
        self,
    ) -> tuple[list[MetricPoint], list[LogRecord], list[TelemetryEvent]]:
        """Generate a batch of synthetic telemetry data.

        Returns:
            A tuple of (metrics, logs, events) with randomized values.
        """
        self._tick += 1
        now = datetime.now(timezone.utc)
        metrics = self._generate_metrics(now)
        logs = self._generate_logs(now)
        events = self._generate_events(now)
        return metrics, logs, events

    async def fetch_telemetry(
        self,
    ) -> tuple[list[MetricPoint], list[LogRecord], list[TelemetryEvent]]:
        """Async wrapper around ``generate``."""
        return self.generate()

    # ------------------------------------------------------------------
    # Private generators
    # ------------------------------------------------------------------

    def _generate_metrics(self, now: datetime) -> list[MetricPoint]:
        """Generate synthetic infrastructure metrics."""
        metrics: list[MetricPoint] = []
        for provider in _PROVIDERS:
            region = random.choice(_REGIONS)
            resource_id = f"{provider}-vm-{random.randint(1, 20):03d}"

            # CPU utilization: 20-85%
            metrics.append(MetricPoint(
                name="cpu_utilization",
                value=round(random.uniform(20.0, 85.0), 2),
                unit="percent",
                dimensions={"region": region, "instance_type": "standard"},
                timestamp=now,
                resource_id=resource_id,
                provider=provider,
            ))

            # Memory utilization: 30-90%
            metrics.append(MetricPoint(
                name="memory_utilization",
                value=round(random.uniform(30.0, 90.0), 2),
                unit="percent",
                dimensions={"region": region, "instance_type": "standard"},
                timestamp=now,
                resource_id=resource_id,
                provider=provider,
            ))

            # Disk utilization: 40-80%
            metrics.append(MetricPoint(
                name="disk_utilization",
                value=round(random.uniform(40.0, 80.0), 2),
                unit="percent",
                dimensions={"region": region, "instance_type": "standard"},
                timestamp=now,
                resource_id=resource_id,
                provider=provider,
            ))

        return metrics

    def _generate_logs(self, now: datetime) -> list[LogRecord]:
        """Generate occasional error and info logs."""
        logs: list[LogRecord] = []

        # Always emit a heartbeat log
        logs.append(LogRecord(
            message=f"Heartbeat tick={self._tick} - all systems nominal",
            level="info",
            source=random.choice(_SERVICES),
            timestamp=now,
            resource_id=f"service-{random.randint(1, 10):03d}",
            attributes={"tick": self._tick},
        ))

        # ~20% chance of an error log
        if random.random() < 0.20:
            logs.append(LogRecord(
                message=random.choice(_ERROR_MESSAGES),
                level="error",
                source=random.choice(_SERVICES),
                timestamp=now,
                resource_id=f"service-{random.randint(1, 10):03d}",
                attributes={"tick": self._tick, "severity": "high"},
            ))

        return logs

    def _generate_events(self, now: datetime) -> list[TelemetryEvent]:
        """Generate scaling events and occasional cost anomalies."""
        events: list[TelemetryEvent] = []

        # ~15% chance of a scaling event
        if random.random() < 0.15:
            action = random.choice(_SCALING_ACTIONS)
            provider = random.choice(_PROVIDERS)
            events.append(TelemetryEvent(
                id=str(uuid.uuid4()),
                type="scaling",
                source=f"{provider}-autoscaler",
                data={
                    "action": action,
                    "service": random.choice(_SERVICES),
                    "from_replicas": random.randint(2, 5),
                    "to_replicas": random.randint(3, 10),
                    "reason": "load threshold exceeded" if action == "scale-up" else "load below threshold",
                },
                timestamp=now,
                metadata={"provider": provider, "region": random.choice(_REGIONS)},
            ))

        # ~5% chance of a cost anomaly spike
        if random.random() < 0.05:
            provider = random.choice(_PROVIDERS)
            normal_cost = round(random.uniform(100.0, 500.0), 2)
            spike_cost = round(normal_cost * random.uniform(2.5, 6.0), 2)
            events.append(TelemetryEvent(
                id=str(uuid.uuid4()),
                type="cost_anomaly",
                source=f"{provider}-billing",
                data={
                    "service": random.choice(_SERVICES),
                    "normal_hourly_cost": normal_cost,
                    "current_hourly_cost": spike_cost,
                    "deviation_percent": round(((spike_cost - normal_cost) / normal_cost) * 100, 1),
                    "currency": "USD",
                },
                timestamp=now,
                metadata={"provider": provider, "alert_level": "critical"},
            ))

        return events
