"""Tests for the LLM interface module.

Covers the MockLLMClient response structure and prompt building utilities.
"""

from __future__ import annotations

import json

import pytest
import pytest_asyncio

from llm_interface.client import LLMClient, MockLLMClient


# ---------------------------------------------------------------------------
# Fixtures
# ---------------------------------------------------------------------------


@pytest.fixture
def mock_client() -> MockLLMClient:
    """Return a fresh MockLLMClient instance."""
    return MockLLMClient()


# ---------------------------------------------------------------------------
# MockLLMClient tests
# ---------------------------------------------------------------------------


class TestMockLLMClient:
    """Verify that MockLLMClient returns well-structured responses."""

    @pytest.mark.asyncio
    async def test_analyze_returns_required_keys(
        self, mock_client: MockLLMClient
    ) -> None:
        """Analysis response must contain findings, recommendations,
        confidence, and reasoning."""
        result = await mock_client.analyze_telemetry(
            metrics=[{"name": "cpu_usage", "value": 92.5}],
            logs=[],
            context={"service": "payment-api"},
        )
        assert "findings" in result
        assert "recommendations" in result
        assert "confidence" in result
        assert "reasoning" in result
        assert isinstance(result["findings"], list)
        assert isinstance(result["recommendations"], list)
        assert 0.0 <= result["confidence"] <= 1.0

    @pytest.mark.asyncio
    async def test_analyze_findings_from_metrics(
        self, mock_client: MockLLMClient
    ) -> None:
        """Each supplied metric should produce a finding."""
        metrics = [
            {"name": "cpu_usage", "value": 95},
            {"name": "memory_usage", "value": 88},
        ]
        result = await mock_client.analyze_telemetry(metrics, [], {})
        assert len(result["findings"]) >= 2

    @pytest.mark.asyncio
    async def test_analyze_findings_from_error_logs(
        self, mock_client: MockLLMClient
    ) -> None:
        """Error-level logs should generate an error finding."""
        logs = [
            {"level": "ERROR", "message": "Connection timeout", "source": "db-pool"},
            {"level": "ERROR", "message": "OOM killed", "source": "worker"},
            {"level": "INFO", "message": "Health check OK", "source": "proxy"},
        ]
        result = await mock_client.analyze_telemetry([], logs, {})
        error_findings = [
            f for f in result["findings"] if f.get("category") == "error"
        ]
        assert len(error_findings) >= 1
        assert "2" in error_findings[0]["title"]  # "2 errors"

    @pytest.mark.asyncio
    async def test_analyze_empty_input(self, mock_client: MockLLMClient) -> None:
        """Empty input should still return a valid response with an info finding."""
        result = await mock_client.analyze_telemetry([], [], {})
        assert len(result["findings"]) >= 1
        assert result["findings"][0]["severity"] == "info"

    @pytest.mark.asyncio
    async def test_generate_plan_structure(
        self, mock_client: MockLLMClient
    ) -> None:
        """Plan response must contain actions and reasoning."""
        findings = [
            {
                "severity": "high",
                "title": "CPU spike",
                "affected_resources": ["web-server"],
            }
        ]
        result = await mock_client.generate_plan(findings, {})
        assert "actions" in result
        assert "reasoning" in result
        assert isinstance(result["actions"], list)
        assert len(result["actions"]) >= 1
        action = result["actions"][0]
        assert "type" in action
        assert "target" in action
        assert "priority" in action
        assert "risk_level" in action

    @pytest.mark.asyncio
    async def test_generate_plan_empty_findings(
        self, mock_client: MockLLMClient
    ) -> None:
        """Empty findings should still return a valid fallback plan."""
        result = await mock_client.generate_plan([], {})
        assert len(result["actions"]) >= 1

    @pytest.mark.asyncio
    async def test_evaluate_low_risk_approved(
        self, mock_client: MockLLMClient
    ) -> None:
        """Low-risk actions should be approved."""
        result = await mock_client.evaluate_action(
            {"type": "scale", "target": "web", "risk_level": "low"},
            {},
        )
        assert result["approved"] is True
        assert result["risk_score"] < 0.5
        assert "conditions" in result

    @pytest.mark.asyncio
    async def test_evaluate_high_risk_rejected(
        self, mock_client: MockLLMClient
    ) -> None:
        """High-risk actions should not be approved."""
        result = await mock_client.evaluate_action(
            {"type": "rollback", "target": "database", "risk_level": "high"},
            {},
        )
        assert result["approved"] is False
        assert result["risk_score"] > 0.5
        assert len(result["conditions"]) > 0

    @pytest.mark.asyncio
    async def test_evaluate_response_keys(
        self, mock_client: MockLLMClient
    ) -> None:
        """Evaluation response must contain all required keys."""
        result = await mock_client.evaluate_action(
            {"type": "restart", "target": "api-gateway", "risk_level": "medium"},
            {"environment": "staging"},
        )
        assert "approved" in result
        assert "risk_score" in result
        assert "reasoning" in result
        assert "conditions" in result
        assert isinstance(result["approved"], bool)
        assert 0.0 <= result["risk_score"] <= 1.0


# ---------------------------------------------------------------------------
# Prompt building tests
# ---------------------------------------------------------------------------


class TestPromptBuilding:
    """Verify that prompt templates correctly incorporate data."""

    def test_analysis_prompt_includes_metrics(self) -> None:
        """The analysis prompt should embed serialized metrics."""
        metrics = [{"name": "latency_p99", "value": 250}]
        logs = [{"level": "WARN", "message": "Slow query detected"}]
        context = {"service": "order-service", "environment": "production"}

        prompt = LLMClient._build_analysis_prompt(metrics, logs, context)

        assert "latency_p99" in prompt
        assert "250" in prompt
        assert "Slow query detected" in prompt
        assert "order-service" in prompt
        assert "production" in prompt

    def test_analysis_prompt_handles_empty_data(self) -> None:
        """The prompt should render cleanly with empty inputs."""
        prompt = LLMClient._build_analysis_prompt([], [], {})
        assert "Metrics" in prompt
        assert "Logs" in prompt
        assert "Context" in prompt

    def test_plan_prompt_includes_findings(self) -> None:
        """The plan prompt should embed serialized findings and constraints."""
        findings = [{"severity": "critical", "title": "Disk full on db-01"}]
        constraints = {"max_downtime_minutes": 5, "budget": "low"}

        prompt = LLMClient._build_plan_prompt(findings, constraints)

        assert "Disk full on db-01" in prompt
        assert "critical" in prompt
        assert "max_downtime_minutes" in prompt
        assert "5" in prompt

    def test_plan_prompt_handles_empty_data(self) -> None:
        """The prompt should render cleanly with empty inputs."""
        prompt = LLMClient._build_plan_prompt([], {})
        assert "Findings" in prompt
        assert "Constraints" in prompt

    def test_parse_json_from_code_fence(self) -> None:
        """Parser should extract JSON from markdown code fences."""
        text = 'Here is the result:\n```json\n{"key": "value"}\n```\nDone.'
        result = LLMClient._parse_structured_response(text)
        assert result == {"key": "value"}

    def test_parse_json_bare(self) -> None:
        """Parser should extract bare JSON objects."""
        text = 'The analysis is: {"findings": [], "confidence": 0.9}'
        result = LLMClient._parse_structured_response(text)
        assert result["confidence"] == 0.9

    def test_parse_json_failure(self) -> None:
        """Parser should raise ValueError when no JSON is found."""
        with pytest.raises(ValueError, match="Could not extract JSON"):
            LLMClient._parse_structured_response("No JSON here at all.")
