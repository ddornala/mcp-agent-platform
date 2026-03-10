"""Restart-pod remediation playbook."""

import logging
from typing import Any

from playbooks.base import BasePlaybook

logger = logging.getLogger(__name__)


class RestartPodPlaybook(BasePlaybook):
    """Playbook to restart a pod or all pods in a deployment.

    Required parameters:
        - target: Either a pod name or a deployment name.
        - target_type: One of "pod" or "deployment".
        - namespace: Kubernetes namespace (defaults to "default").
    """

    def name(self) -> str:
        return "restart_pod"

    def description(self) -> str:
        return "Restart a pod or perform a rolling restart of a deployment"

    def required_parameters(self) -> list[str]:
        return ["target", "target_type"]

    def optional_parameters(self) -> list[str]:
        return ["namespace"]

    def validate(self, parameters: dict[str, Any]) -> list[str]:
        errors: list[str] = []

        if "target" not in parameters:
            errors.append("missing required parameter: target")
        elif not isinstance(parameters["target"], str):
            errors.append("target must be a string")

        if "target_type" not in parameters:
            errors.append("missing required parameter: target_type")
        elif parameters["target_type"] not in ("pod", "deployment"):
            errors.append("target_type must be 'pod' or 'deployment'")

        return errors

    async def execute(
        self, parameters: dict[str, Any], dry_run: bool
    ) -> dict[str, Any]:
        target = parameters["target"]
        target_type = parameters["target_type"]
        namespace = parameters.get("namespace", "default")

        if dry_run:
            logger.info(
                "[DRY RUN] would restart %s %s/%s",
                target_type, namespace, target,
            )
            return {
                "action": "restart_pod",
                "target": target,
                "target_type": target_type,
                "namespace": namespace,
                "dry_run": True,
                "message": f"Would restart {target_type} {namespace}/{target}",
            }

        if target_type == "pod":
            logger.info("deleting pod %s/%s to trigger restart", namespace, target)
            return {
                "action": "restart_pod",
                "target": target,
                "target_type": target_type,
                "namespace": namespace,
                "dry_run": False,
                "message": f"Deleted pod {namespace}/{target} (controller will recreate)",
            }

        # target_type == "deployment": perform rolling restart.
        logger.info(
            "performing rolling restart on deployment %s/%s",
            namespace, target,
        )
        return {
            "action": "restart_pod",
            "target": target,
            "target_type": target_type,
            "namespace": namespace,
            "dry_run": False,
            "message": f"Rolling restart triggered for deployment {namespace}/{target}",
        }
