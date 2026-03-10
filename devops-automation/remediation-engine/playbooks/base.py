"""Base class for remediation playbooks."""

import logging
import time
import uuid
from abc import ABC, abstractmethod
from datetime import datetime, timezone
from typing import Any

import httpx

from config import settings
from models import (
    AuditEntry,
    PlaybookInfo,
    PolicyCheckResult,
    RemediationResult,
    RemediationStatus,
)

logger = logging.getLogger(__name__)


class BasePlaybook(ABC):
    """Abstract base class that all remediation playbooks must implement.

    Subclasses define validation logic, the actual remediation steps, and
    metadata used for discovery and documentation. The base class provides
    the orchestration layer: policy checking, dry-run support, auditing, and
    error handling.
    """

    @abstractmethod
    def name(self) -> str:
        """Return the unique name of this playbook."""

    @abstractmethod
    def description(self) -> str:
        """Return a human-readable description of this playbook."""

    @abstractmethod
    def required_parameters(self) -> list[str]:
        """Return the list of required parameter names."""

    def optional_parameters(self) -> list[str]:
        """Return the list of optional parameter names."""
        return []

    @abstractmethod
    def validate(self, parameters: dict[str, Any]) -> list[str]:
        """Validate parameters and return a list of error messages.

        An empty list indicates valid parameters.
        """

    @abstractmethod
    async def execute(
        self, parameters: dict[str, Any], dry_run: bool
    ) -> dict[str, Any]:
        """Execute the remediation action.

        When dry_run is True, the playbook must log what it *would* do
        without actually performing the action.

        Returns a dict of execution details.
        """

    def info(self) -> PlaybookInfo:
        """Return metadata about this playbook."""
        return PlaybookInfo(
            name=self.name(),
            description=self.description(),
            required_parameters=self.required_parameters(),
            optional_parameters=self.optional_parameters(),
            supports_dry_run=True,
        )

    async def run(
        self,
        parameters: dict[str, Any],
        agent: str,
        resource: str,
        dry_run: bool | None = None,
    ) -> RemediationResult:
        """Full orchestration: validate, check policy, execute, audit.

        This method should be called by the API layer rather than calling
        validate/execute directly.
        """
        run_id = str(uuid.uuid4())
        started_at = datetime.now(timezone.utc)
        effective_dry_run = dry_run if dry_run is not None else settings.DRY_RUN_MODE

        # Step 1: Validate parameters.
        errors = self.validate(parameters)
        if errors:
            result = RemediationResult(
                id=run_id,
                playbook=self.name(),
                status=RemediationStatus.FAILED,
                message=f"Validation failed: {'; '.join(errors)}",
                started_at=started_at,
                completed_at=datetime.now(timezone.utc),
            )
            self._audit(
                run_id, agent, resource, parameters,
                RemediationStatus.FAILED, result.message, effective_dry_run, None,
            )
            return result

        # Step 2: Check policy engine.
        policy_result = await self._check_policy(
            action=self.name(),
            resource=resource,
            agent=agent,
            parameters=parameters,
        )

        if policy_result is not None and not policy_result.allowed:
            reasons = "; ".join(policy_result.reasons) if policy_result.reasons else "policy denied"
            violations = [v.get("message", "") for v in policy_result.violations]
            if violations:
                reasons += " | violations: " + "; ".join(violations)

            result = RemediationResult(
                id=run_id,
                playbook=self.name(),
                status=RemediationStatus.DENIED,
                message=f"Policy denied: {reasons}",
                started_at=started_at,
                completed_at=datetime.now(timezone.utc),
            )
            self._audit(
                run_id, agent, resource, parameters,
                RemediationStatus.DENIED, result.message, effective_dry_run,
                policy_result.model_dump() if policy_result else None,
            )
            return result

        # Step 3: Execute the playbook.
        try:
            start_time = time.monotonic()
            details = await self.execute(parameters, effective_dry_run)
            elapsed_ms = (time.monotonic() - start_time) * 1000

            status = (
                RemediationStatus.DRY_RUN if effective_dry_run
                else RemediationStatus.SUCCESS
            )
            message = (
                f"[DRY RUN] {self.name()} completed" if effective_dry_run
                else f"{self.name()} completed successfully"
            )

            result = RemediationResult(
                id=run_id,
                playbook=self.name(),
                status=status,
                message=message,
                details=details,
                started_at=started_at,
                completed_at=datetime.now(timezone.utc),
                duration_ms=elapsed_ms,
            )

        except Exception as exc:
            logger.exception("playbook %s failed", self.name())
            result = RemediationResult(
                id=run_id,
                playbook=self.name(),
                status=RemediationStatus.FAILED,
                message=f"Execution failed: {exc}",
                started_at=started_at,
                completed_at=datetime.now(timezone.utc),
            )

        self._audit(
            run_id, agent, resource, parameters,
            result.status, result.message, effective_dry_run,
            policy_result.model_dump() if policy_result else None,
        )

        return result

    async def _check_policy(
        self,
        action: str,
        resource: str,
        agent: str,
        parameters: dict[str, Any],
    ) -> PolicyCheckResult | None:
        """Query the Policy Engine for an allow/deny decision.

        Returns None if the Policy Engine is unreachable (fail-open in
        dry-run mode, fail-closed otherwise).
        """
        url = f"{settings.POLICY_ENGINE_URL}/api/v1/policy/evaluate"
        payload = {
            "action": action,
            "resource": resource,
            "agent": agent,
            "parameters": parameters,
            "context": {},
        }

        try:
            async with httpx.AsyncClient(timeout=5.0) as client:
                resp = await client.post(url, json=payload)
                resp.raise_for_status()
                data = resp.json()
                return PolicyCheckResult(**data)
        except Exception as exc:
            logger.warning("policy engine unreachable: %s", exc)
            if settings.DRY_RUN_MODE:
                # Fail open in dry-run mode.
                return None
            # Fail closed in production mode.
            return PolicyCheckResult(
                allowed=False,
                reasons=[f"policy engine unreachable: {exc}"],
            )

    # --- Audit log (in-memory for now) ---

    _audit_log: list[AuditEntry] = []

    @classmethod
    def get_audit_log(cls) -> list[AuditEntry]:
        """Return all audit entries."""
        return list(cls._audit_log)

    @classmethod
    def clear_audit_log(cls) -> None:
        """Clear all audit entries."""
        cls._audit_log.clear()

    def _audit(
        self,
        run_id: str,
        agent: str,
        resource: str,
        parameters: dict[str, Any],
        status: RemediationStatus,
        message: str,
        dry_run: bool,
        policy_result: dict[str, Any] | None,
    ) -> None:
        """Record an audit entry for this execution."""
        entry = AuditEntry(
            id=run_id,
            timestamp=datetime.now(timezone.utc),
            playbook=self.name(),
            agent=agent,
            resource=resource,
            parameters=parameters,
            status=status,
            message=message,
            dry_run=dry_run,
            policy_result=policy_result,
        )
        BasePlaybook._audit_log.append(entry)
        logger.info(
            "AUDIT | id=%s playbook=%s status=%s dry_run=%s agent=%s resource=%s",
            run_id, self.name(), status.value, dry_run, agent, resource,
        )
