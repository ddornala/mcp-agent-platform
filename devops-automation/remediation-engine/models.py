"""Data models for the Remediation Engine."""

from datetime import datetime
from enum import Enum
from typing import Any

from pydantic import BaseModel, Field


class RemediationStatus(str, Enum):
    """Status of a remediation execution."""
    PENDING = "pending"
    RUNNING = "running"
    SUCCESS = "success"
    FAILED = "failed"
    DENIED = "denied"
    DRY_RUN = "dry_run"


class RemediationRequest(BaseModel):
    """Incoming request to execute a remediation playbook."""
    playbook: str = Field(..., description="Name of the playbook to execute")
    parameters: dict[str, Any] = Field(
        default_factory=dict,
        description="Parameters for the playbook",
    )
    agent: str = Field(default="remediation-engine", description="Requesting agent")
    resource: str = Field(default="", description="Target resource identifier")
    dry_run: bool | None = Field(
        default=None,
        description="Override global dry-run setting for this request",
    )


class RemediationResult(BaseModel):
    """Result of a remediation execution."""
    id: str
    playbook: str
    status: RemediationStatus
    message: str
    details: dict[str, Any] = Field(default_factory=dict)
    started_at: datetime
    completed_at: datetime | None = None
    duration_ms: float | None = None


class PlaybookInfo(BaseModel):
    """Metadata about an available playbook."""
    name: str
    description: str
    required_parameters: list[str] = Field(default_factory=list)
    optional_parameters: list[str] = Field(default_factory=list)
    supports_dry_run: bool = True


class AuditEntry(BaseModel):
    """An entry in the remediation audit log."""
    id: str
    timestamp: datetime
    playbook: str
    agent: str
    resource: str
    parameters: dict[str, Any]
    status: RemediationStatus
    message: str
    dry_run: bool
    policy_result: dict[str, Any] | None = None


class PolicyCheckResult(BaseModel):
    """Result from the policy engine check."""
    allowed: bool
    reasons: list[str] = Field(default_factory=list)
    violations: list[dict[str, Any]] = Field(default_factory=list)
