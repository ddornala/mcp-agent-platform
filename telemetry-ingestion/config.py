"""Configuration for the Telemetry Ingestion service.

Uses pydantic-settings to load configuration from environment variables
with sensible defaults for local development.
"""

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    """Application settings loaded from environment variables.

    All settings can be overridden by setting the corresponding
    environment variable (case-insensitive, prefix-free).
    """

    NATS_HTTP_URL: str = "http://localhost:8080"
    KAFKA_BROKERS: str = "localhost:9092"
    OTEL_ENDPOINT: str = "http://localhost:4317"
    MOCK_MODE: bool = True
    LOG_LEVEL: str = "info"
    HOST: str = "0.0.0.0"
    PORT: int = 8092

    model_config = {
        "env_prefix": "",
        "case_sensitive": False,
    }


settings = Settings()
