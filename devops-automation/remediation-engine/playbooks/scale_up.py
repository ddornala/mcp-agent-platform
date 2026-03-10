"""Scale-up remediation playbook."""

import logging
from typing import Any

from playbooks.base import BasePlaybook

logger = logging.getLogger(__name__)


class ScaleUpPlaybook(BasePlaybook):
    """Playbook to scale up a deployment by increasing replica count.

    Required parameters:
        - deployment: Name of the deployment to scale.
        - replicas: Target replica count (must be >= 1 and <= 50).
        - namespace: Kubernetes namespace (defaults to "default").
    """

    def name(self) -> str:
        return "scale_up"

    def description(self) -> str:
        return "Scale up a deployment by increasing the replica count"

    def required_parameters(self) -> list[str]:
        return ["deployment", "replicas"]

    def optional_parameters(self) -> list[str]:
        return ["namespace"]

    def validate(self, parameters: dict[str, Any]) -> list[str]:
        errors: list[str] = []

        if "deployment" not in parameters:
            errors.append("missing required parameter: deployment")
        elif not isinstance(parameters["deployment"], str):
            errors.append("deployment must be a string")

        if "replicas" not in parameters:
            errors.append("missing required parameter: replicas")
        else:
            replicas = parameters["replicas"]
            if not isinstance(replicas, (int, float)):
                errors.append("replicas must be a number")
            elif int(replicas) < 1:
                errors.append("replicas must be at least 1")
            elif int(replicas) > 50:
                errors.append("replicas must not exceed 50")

        return errors

    async def execute(
        self, parameters: dict[str, Any], dry_run: bool
    ) -> dict[str, Any]:
        deployment = parameters["deployment"]
        replicas = int(parameters["replicas"])
        namespace = parameters.get("namespace", "default")

        if dry_run:
            logger.info(
                "[DRY RUN] would scale deployment %s/%s to %d replicas",
                namespace, deployment, replicas,
            )
            return {
                "action": "scale_up",
                "deployment": deployment,
                "namespace": namespace,
                "target_replicas": replicas,
                "dry_run": True,
                "message": f"Would scale {namespace}/{deployment} to {replicas} replicas",
            }

        # In a real implementation this would call the Kubernetes API.
        logger.info(
            "scaling deployment %s/%s to %d replicas",
            namespace, deployment, replicas,
        )

        return {
            "action": "scale_up",
            "deployment": deployment,
            "namespace": namespace,
            "target_replicas": replicas,
            "previous_replicas": 1,
            "dry_run": False,
            "message": f"Scaled {namespace}/{deployment} to {replicas} replicas",
        }
