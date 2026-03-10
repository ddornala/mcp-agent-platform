"""Playbook registry for the Remediation Engine."""

from playbooks.base import BasePlaybook
from playbooks.restart_pod import RestartPodPlaybook
from playbooks.rollback import RollbackPlaybook
from playbooks.scale_up import ScaleUpPlaybook

# Global registry mapping playbook names to their classes.
PLAYBOOK_REGISTRY: dict[str, type[BasePlaybook]] = {
    "scale_up": ScaleUpPlaybook,
    "restart_pod": RestartPodPlaybook,
    "rollback": RollbackPlaybook,
}


def get_playbook(name: str) -> BasePlaybook | None:
    """Retrieve a playbook instance by name.

    Returns None if no playbook matches the given name.
    """
    cls = PLAYBOOK_REGISTRY.get(name)
    if cls is None:
        return None
    return cls()


def list_playbooks() -> list[dict]:
    """Return metadata for all registered playbooks."""
    result = []
    for name, cls in PLAYBOOK_REGISTRY.items():
        instance = cls()
        info = instance.info()
        result.append(info.model_dump())
    return result
