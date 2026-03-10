"""Remediation Engine - FastAPI application."""

import logging
import sys

from fastapi import FastAPI, HTTPException

from config import settings
from models import (
    AuditEntry,
    PlaybookInfo,
    RemediationRequest,
    RemediationResult,
    RemediationStatus,
)
from playbooks import get_playbook, list_playbooks
from playbooks.base import BasePlaybook

# Configure logging.
logging.basicConfig(
    level=getattr(logging, settings.LOG_LEVEL, logging.INFO),
    format="%(asctime)s %(levelname)s %(name)s: %(message)s",
    stream=sys.stdout,
)
logger = logging.getLogger("remediation-engine")

app = FastAPI(
    title="Remediation Engine",
    description="Automated incident remediation via playbooks",
    version="1.0.0",
)


@app.post("/api/v1/remediate", response_model=RemediationResult)
async def remediate(request: RemediationRequest) -> RemediationResult:
    """Execute a remediation playbook.

    The engine validates parameters, checks the policy engine for
    authorization, executes the playbook (or simulates in dry-run mode),
    and records an audit entry.
    """
    playbook = get_playbook(request.playbook)
    if playbook is None:
        raise HTTPException(
            status_code=404,
            detail=f"playbook '{request.playbook}' not found",
        )

    result = await playbook.run(
        parameters=request.parameters,
        agent=request.agent,
        resource=request.resource,
        dry_run=request.dry_run,
    )
    return result


@app.get("/api/v1/playbooks", response_model=list[PlaybookInfo])
async def get_playbooks() -> list[PlaybookInfo]:
    """List all available remediation playbooks."""
    infos = list_playbooks()
    return [PlaybookInfo(**p) for p in infos]


@app.get("/api/v1/audit-log", response_model=list[AuditEntry])
async def get_audit_log(
    limit: int = 100,
    playbook: str | None = None,
    status: RemediationStatus | None = None,
) -> list[AuditEntry]:
    """Retrieve the remediation audit log.

    Supports optional filtering by playbook name and status. Returns the
    most recent entries first.
    """
    entries = BasePlaybook.get_audit_log()

    if playbook:
        entries = [e for e in entries if e.playbook == playbook]
    if status:
        entries = [e for e in entries if e.status == status]

    # Return newest first, capped at the limit.
    entries = sorted(entries, key=lambda e: e.timestamp, reverse=True)
    return entries[:limit]


@app.get("/health")
async def health() -> dict:
    """Health check endpoint."""
    playbooks_list = list_playbooks()
    return {
        "status": "healthy",
        "service": "remediation-engine",
        "dry_run_mode": settings.DRY_RUN_MODE,
        "playbooks_count": len(playbooks_list),
        "audit_log_size": len(BasePlaybook.get_audit_log()),
        "config": {
            "policy_engine_url": settings.POLICY_ENGINE_URL,
            "argocd_controller_url": settings.ARGOCD_CONTROLLER_URL,
            "terraform_controller_url": settings.TERRAFORM_CONTROLLER_URL,
            "nats_http_url": settings.NATS_HTTP_URL,
        },
    }


def main() -> None:
    """Run the server with uvicorn."""
    import uvicorn

    logger.info(
        "starting remediation engine on %s:%d (dry_run=%s)",
        settings.HOST, settings.PORT, settings.DRY_RUN_MODE,
    )
    uvicorn.run(
        "main:app",
        host=settings.HOST,
        port=settings.PORT,
        reload=False,
        log_level=settings.LOG_LEVEL.lower(),
    )


if __name__ == "__main__":
    main()
