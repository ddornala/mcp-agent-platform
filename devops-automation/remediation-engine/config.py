"""Configuration for the Remediation Engine."""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    """Application settings loaded from environment variables."""

    # NATS / Event Bus connection
    NATS_HTTP_URL: str = "http://localhost:8090"

    # Policy Engine connection
    POLICY_ENGINE_URL: str = "http://localhost:8091"

    # ArgoCD Controller connection
    ARGOCD_CONTROLLER_URL: str = "http://localhost:8094"

    # Terraform Controller connection
    TERRAFORM_CONTROLLER_URL: str = "http://localhost:8092"

    # Dry-run mode: when enabled, playbooks log actions without executing them.
    DRY_RUN_MODE: bool = True

    # Server configuration
    HOST: str = "0.0.0.0"
    PORT: int = 8093

    # Logging
    LOG_LEVEL: str = "INFO"

    model_config = {"env_prefix": "REMEDIATION_"}


settings = Settings()
