"""Rollback remediation playbook."""

import logging
from typing import Any

import httpx

from config import settings
from playbooks.base import BasePlaybook

logger = logging.getLogger(__name__)


class RollbackPlaybook(BasePlaybook):
    """Playbook to rollback an application to a previous revision via ArgoCD.

    Required parameters:
        - app_name: Name of the ArgoCD application to roll back.
        - revision: Target revision number to roll back to.
    """

    def name(self) -> str:
        return "rollback"

    def description(self) -> str:
        return "Rollback an application to a previous revision via the ArgoCD controller"

    def required_parameters(self) -> list[str]:
        return ["app_name", "revision"]

    def optional_parameters(self) -> list[str]:
        return []

    def validate(self, parameters: dict[str, Any]) -> list[str]:
        errors: list[str] = []

        if "app_name" not in parameters:
            errors.append("missing required parameter: app_name")
        elif not isinstance(parameters["app_name"], str):
            errors.append("app_name must be a string")

        if "revision" not in parameters:
            errors.append("missing required parameter: revision")
        else:
            revision = parameters["revision"]
            if not isinstance(revision, (int, float)):
                errors.append("revision must be a number")
            elif int(revision) < 0:
                errors.append("revision must be non-negative")

        return errors

    async def execute(
        self, parameters: dict[str, Any], dry_run: bool
    ) -> dict[str, Any]:
        app_name = parameters["app_name"]
        revision = int(parameters["revision"])

        if dry_run:
            logger.info(
                "[DRY RUN] would rollback application %s to revision %d",
                app_name, revision,
            )
            return {
                "action": "rollback",
                "app_name": app_name,
                "revision": revision,
                "dry_run": True,
                "message": f"Would rollback {app_name} to revision {revision}",
            }

        # Call the ArgoCD controller to perform the rollback.
        result = await self._trigger_argocd_rollback(app_name, revision)
        return result

    async def _trigger_argocd_rollback(
        self, app_name: str, revision: int
    ) -> dict[str, Any]:
        """Send a rollback request to the ArgoCD controller."""
        url = f"{settings.ARGOCD_CONTROLLER_URL}/api/v1/argocd/rollback"
        payload = {
            "app_name": app_name,
            "revision": revision,
        }

        try:
            async with httpx.AsyncClient(timeout=10.0) as client:
                resp = await client.post(url, json=payload)
                resp.raise_for_status()
                data = resp.json()

            logger.info(
                "rollback triggered for %s to revision %d: %s",
                app_name, revision, data.get("message", ""),
            )
            return {
                "action": "rollback",
                "app_name": app_name,
                "revision": revision,
                "dry_run": False,
                "argocd_result": data,
                "message": f"Rolled back {app_name} to revision {revision}",
            }

        except httpx.HTTPStatusError as exc:
            logger.error(
                "ArgoCD rollback failed with status %d: %s",
                exc.response.status_code, exc.response.text,
            )
            raise RuntimeError(
                f"ArgoCD rollback failed (HTTP {exc.response.status_code})"
            ) from exc

        except httpx.ConnectError as exc:
            logger.error("cannot reach ArgoCD controller: %s", exc)
            raise RuntimeError(
                f"ArgoCD controller unreachable at {settings.ARGOCD_CONTROLLER_URL}"
            ) from exc
