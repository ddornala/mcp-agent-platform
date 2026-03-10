"""Kafka / Redpanda consumer for the Telemetry Ingestion service.

Subscribes to telemetry topics on a Kafka-compatible broker,
deserializes incoming records, and forwards them to the event bus.
Connection failures are handled gracefully -- in mock mode the
consumer simply logs a message and operates without a real broker.
"""

from __future__ import annotations

import json
import logging
from typing import Any

logger = logging.getLogger("telemetry-ingestion.kafka")

# Default topics to subscribe to when consuming telemetry data
DEFAULT_TOPICS: list[str] = [
    "telemetry.metrics.raw",
    "telemetry.logs.raw",
    "telemetry.events.raw",
]


class KafkaMetricsConsumer:
    """Consumer that reads telemetry records from Kafka / Redpanda topics.

    In mock mode the consumer skips broker connection entirely and
    behaves as a no-op, allowing the rest of the service to start
    without a running Kafka cluster.
    """

    def __init__(
        self,
        brokers: str = "localhost:9092",
        topics: list[str] | None = None,
        group_id: str = "telemetry-ingestion",
        mock_mode: bool = True,
    ) -> None:
        self._brokers = brokers
        self._topics = topics or DEFAULT_TOPICS
        self._group_id = group_id
        self._mock_mode = mock_mode
        self._consumer: Any = None
        self._running = False

    # ------------------------------------------------------------------
    # Lifecycle
    # ------------------------------------------------------------------

    async def start(self) -> None:
        """Start the Kafka consumer.

        In mock mode this logs a message and returns immediately.
        In production mode it creates a ``confluent_kafka.Consumer``
        and subscribes to the configured topics.
        """
        if self._mock_mode:
            logger.info(
                "KafkaMetricsConsumer running in mock mode (brokers=%s, topics=%s)",
                self._brokers,
                self._topics,
            )
            self._running = True
            return

        try:
            from confluent_kafka import Consumer as CKConsumer

            conf: dict[str, Any] = {
                "bootstrap.servers": self._brokers,
                "group.id": self._group_id,
                "auto.offset.reset": "latest",
                "enable.auto.commit": True,
                "session.timeout.ms": 30_000,
            }
            self._consumer = CKConsumer(conf)
            self._consumer.subscribe(self._topics)
            self._running = True
            logger.info(
                "KafkaMetricsConsumer connected to %s, subscribed to %s",
                self._brokers,
                self._topics,
            )
        except Exception:
            logger.exception(
                "Failed to connect to Kafka at %s -- consumer will not receive data",
                self._brokers,
            )
            self._running = False

    async def stop(self) -> None:
        """Stop the consumer and close the underlying connection."""
        self._running = False
        if self._consumer is not None:
            try:
                self._consumer.close()
            except Exception:
                logger.exception("Error closing Kafka consumer")
            self._consumer = None
        logger.info("KafkaMetricsConsumer stopped")

    # ------------------------------------------------------------------
    # Polling
    # ------------------------------------------------------------------

    def poll(self, timeout: float = 1.0) -> list[dict[str, Any]]:
        """Poll the broker for new messages.

        Args:
            timeout: Maximum seconds to block waiting for messages.

        Returns:
            A list of deserialized message payloads (dicts).
        """
        if not self._running or self._consumer is None:
            return []

        messages: list[dict[str, Any]] = []
        msg = self._consumer.poll(timeout)
        if msg is None:
            return messages
        if msg.error():
            logger.warning("Kafka poll error: %s", msg.error())
            return messages

        try:
            value = msg.value()
            if value is not None:
                payload: dict[str, Any] = json.loads(value.decode("utf-8"))
                payload["_kafka_topic"] = msg.topic()
                payload["_kafka_partition"] = msg.partition()
                payload["_kafka_offset"] = msg.offset()
                messages.append(payload)
        except (json.JSONDecodeError, UnicodeDecodeError):
            logger.warning("Failed to deserialize Kafka message from topic %s", msg.topic())

        return messages

    # ------------------------------------------------------------------
    # Utilities
    # ------------------------------------------------------------------

    @property
    def is_running(self) -> bool:
        """Whether the consumer is currently running."""
        return self._running

    @property
    def topics(self) -> list[str]:
        """The list of subscribed topics."""
        return list(self._topics)
