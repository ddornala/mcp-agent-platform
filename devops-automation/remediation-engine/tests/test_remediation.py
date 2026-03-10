"""Tests for the Remediation Engine."""

import sys
from pathlib import Path

import pytest
from fastapi.testclient import TestClient

# Ensure the remediation-engine package is on the path.
ENGINE_DIR = Path(__file__).resolve().parent.parent
if str(ENGINE_DIR) not in sys.path:
    sys.path.insert(0, str(ENGINE_DIR))

from main import app  # noqa: E402
from models import RemediationStatus  # noqa: E402
from playbooks.base import BasePlaybook  # noqa: E402
from playbooks.restart_pod import RestartPodPlaybook  # noqa: E402
from playbooks.scale_up import ScaleUpPlaybook  # noqa: E402

client = TestClient(app)


# ---- Utility ----

@pytest.fixture(autouse=True)
def _clear_audit_log():
    """Clear the audit log before each test."""
    BasePlaybook.clear_audit_log()
    yield
    BasePlaybook.clear_audit_log()


# ---- Health ----

def test_health():
    resp = client.get("/health")
    assert resp.status_code == 200
    data = resp.json()
    assert data["status"] == "healthy"
    assert data["service"] == "remediation-engine"
    assert "playbooks_count" in data


# ---- Playbook listing ----

def test_list_playbooks():
    resp = client.get("/api/v1/playbooks")
    assert resp.status_code == 200
    playbooks = resp.json()
    assert isinstance(playbooks, list)
    assert len(playbooks) >= 3

    names = {p["name"] for p in playbooks}
    assert "scale_up" in names
    assert "restart_pod" in names
    assert "rollback" in names


# ---- ScaleUp playbook validation ----

def test_scale_up_validation_missing_params():
    pb = ScaleUpPlaybook()
    errors = pb.validate({})
    assert len(errors) >= 2
    assert any("deployment" in e for e in errors)
    assert any("replicas" in e for e in errors)


def test_scale_up_validation_invalid_replicas():
    pb = ScaleUpPlaybook()
    errors = pb.validate({"deployment": "web", "replicas": 0})
    assert any("at least 1" in e for e in errors)


def test_scale_up_validation_too_many_replicas():
    pb = ScaleUpPlaybook()
    errors = pb.validate({"deployment": "web", "replicas": 100})
    assert any("exceed 50" in e.lower() or "not exceed 50" in e.lower() for e in errors)


def test_scale_up_validation_valid():
    pb = ScaleUpPlaybook()
    errors = pb.validate({"deployment": "web", "replicas": 5})
    assert errors == []


# ---- RestartPod playbook validation ----

def test_restart_pod_validation_missing_params():
    pb = RestartPodPlaybook()
    errors = pb.validate({})
    assert len(errors) >= 2


def test_restart_pod_validation_invalid_target_type():
    pb = RestartPodPlaybook()
    errors = pb.validate({"target": "web-abc", "target_type": "service"})
    assert any("target_type" in e for e in errors)


def test_restart_pod_validation_valid():
    pb = RestartPodPlaybook()
    errors = pb.validate({"target": "web-abc", "target_type": "pod"})
    assert errors == []


# ---- API: remediate endpoint ----

def test_remediate_unknown_playbook():
    resp = client.post("/api/v1/remediate", json={
        "playbook": "nonexistent",
        "parameters": {},
    })
    assert resp.status_code == 404


def test_remediate_scale_up_dry_run():
    resp = client.post("/api/v1/remediate", json={
        "playbook": "scale_up",
        "parameters": {"deployment": "api-server", "replicas": 3},
        "agent": "test-agent",
        "resource": "deployment/api-server",
        "dry_run": True,
    })
    assert resp.status_code == 200
    data = resp.json()
    # In dry-run mode without a running policy engine, status should be
    # either dry_run (policy engine unreachable, fail open) or denied.
    assert data["status"] in (
        RemediationStatus.DRY_RUN.value,
        RemediationStatus.DENIED.value,
    )
    assert data["playbook"] == "scale_up"


def test_remediate_validation_failure():
    resp = client.post("/api/v1/remediate", json={
        "playbook": "scale_up",
        "parameters": {},
        "dry_run": True,
    })
    assert resp.status_code == 200
    data = resp.json()
    assert data["status"] == RemediationStatus.FAILED.value
    assert "Validation failed" in data["message"]


def test_remediate_restart_pod_dry_run():
    resp = client.post("/api/v1/remediate", json={
        "playbook": "restart_pod",
        "parameters": {
            "target": "web-pod-xyz",
            "target_type": "pod",
            "namespace": "production",
        },
        "dry_run": True,
    })
    assert resp.status_code == 200
    data = resp.json()
    assert data["playbook"] == "restart_pod"


# ---- Audit log ----

def test_audit_log_recorded():
    # Perform a remediation to generate an audit entry.
    client.post("/api/v1/remediate", json={
        "playbook": "scale_up",
        "parameters": {"deployment": "web", "replicas": 2},
        "dry_run": True,
    })

    resp = client.get("/api/v1/audit-log")
    assert resp.status_code == 200
    entries = resp.json()
    assert len(entries) >= 1
    assert entries[0]["playbook"] == "scale_up"


def test_audit_log_filtering():
    # Generate entries for different playbooks.
    client.post("/api/v1/remediate", json={
        "playbook": "scale_up",
        "parameters": {"deployment": "web", "replicas": 2},
        "dry_run": True,
    })
    client.post("/api/v1/remediate", json={
        "playbook": "restart_pod",
        "parameters": {"target": "pod1", "target_type": "pod"},
        "dry_run": True,
    })

    resp = client.get("/api/v1/audit-log?playbook=scale_up")
    assert resp.status_code == 200
    entries = resp.json()
    assert all(e["playbook"] == "scale_up" for e in entries)


# ---- PlaybookInfo ----

def test_playbook_info():
    pb = ScaleUpPlaybook()
    info = pb.info()
    assert info.name == "scale_up"
    assert "deployment" in info.required_parameters
    assert "replicas" in info.required_parameters
    assert info.supports_dry_run is True
