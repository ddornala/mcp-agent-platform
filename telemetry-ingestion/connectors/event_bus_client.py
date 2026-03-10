"""HTTP client for the NATS-based event bus.

Provides a thin async wrapper around the event bus HTTP bridge,
supporting publish, subscribe (webhook registration), and health
checks.  Falls back gracefully when the event bus is unreachable.
"""

from __future__ import annotations

import logging
from typing import Any

import httpx

logger = logging.getLogger("telemetry-ingestion.event-bus-client")


class EventBusClient:
    """Async HTTP client for interacting with the event bus HTTP bridge.

    All methods are designed to be resilient -- network errors are
    logged but never propagated as unhandled exceptions to the caller,
    so the ingestion service can continue buffering data locally when
    the event bus is temporarily unavailable.
    """

    def __init__(
        self,
        base_url: str = "http://localhost:8080",
        timeout: float = 10.0,
    ) -> None:
        self._base_url = base_url.rstrip("/")
        self._client = httpx.AsyncClient(
            base_url=self._base_url,
            timeout=httpx.Timeout(timeout),
        )

    # ------------------------------------------------------------------
    # Public API
    # ------------------------------------------------------------------

    async def publish(self, subject: str, event: dict[str, Any]) -> bool:
        """Publish an event to a subject on the event bus.

        Args:
            subject: The NATS subject / topic to publish to.
            event: The event payload (will be JSON-serialized).

        Returns:
            ``True`` if the publish was acknowledged, ``False`` otherwise.
        """
        try:
            response = await self._client.post(
                "/api/v1/publish",
                json={"subject": subject, "data": event},
            )
            if response.status_code < 300:
                return True
            logger.warning(
                "Event bus publish to '%s' returned %d: %s",
                subject,
                response.status_code,
                response.text[:200],
            )
            return False
        except httpx.HTTPError as exc:
            logger.warning("Event bus publish to '%s' failed: %s", subject, exc)
            return False

    async def subscribe(self, subject: str, callback_url: str) -> bool:
        """Register a webhook subscription for a subject.

        Args:
            subject: The NATS subject / topic to subscribe to.
            callback_url: The URL that will receive POST callbacks
                when events are published to the subject.

        Returns:
            ``True`` if the subscription was registered successfully.
        """
        try:
            response = await self._client.post(
                "/api/v1/subscribe",
                json={"subject": subject, "callback_url": callback_url},
            )
            if response.status_code < 300:
                logger.info("Subscribed to '%s' with callback %s", subject, callback_url)
                return True
            logger.warning(
                "Event bus subscribe to '%s' returned %d: %s",
                subject,
                response.status_code,
                response.text[:200],
            )
            return False
        except httpx.HTTPError as exc:
            logger.warning("Event bus subscribe to '%s' failed: %s", subject, exc)
            return False

    async def health(self) -> bool:
        """Check whether the event bus HTTP bridge is reachable.

        Returns:
            ``True`` if the bridge responds with a 2xx status on its
            health endpoint.
        """
        try:
            response = await self._client.get("/health")
            return response.status_code < 300
        except httpx.HTTPError:
            return False

    # ------------------------------------------------------------------
    # Lifecycle
    # ------------------------------------------------------------------

    async def close(self) -> None:
        """Close the underlying HTTP client and release resources."""
        await self._client.aclose()
        logger.info("EventBusClient closed")
