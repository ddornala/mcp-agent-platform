"""Configuration settings for the AI Engine service.

Uses pydantic-settings for environment variable loading with sensible defaults
for local development and testing.
"""

from typing import Literal

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    """Application settings loaded from environment variables."""

    # LLM Provider configuration
    LLM_PROVIDER: Literal["openai", "anthropic"] = "anthropic"
    OPENAI_API_KEY: str = ""
    ANTHROPIC_API_KEY: str = ""
    OPENAI_MODEL: str = "gpt-4o"
    ANTHROPIC_MODEL: str = "claude-sonnet-4-20250514"

    # Messaging / event bus
    NATS_HTTP_URL: str = "http://localhost:8080"

    # Server configuration
    HOST: str = "0.0.0.0"
    PORT: int = 8090

    # Operational settings
    LOG_LEVEL: str = "INFO"
    MOCK_LLM: bool = True

    model_config = {
        "env_prefix": "",
        "case_sensitive": True,
        "env_file": ".env",
        "env_file_encoding": "utf-8",
    }


settings = Settings()
