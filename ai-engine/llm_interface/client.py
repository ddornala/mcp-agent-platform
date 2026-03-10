"""LLM client abstraction for OpenAI and Anthropic providers.

Provides a unified interface for sending DevOps telemetry to an LLM and
receiving structured analysis, planning, and evaluation responses.
"""

from __future__ import annotations

import json
import logging
import re
import uuid
from datetime import datetime, timezone
from typing import Any

from llm_interface.prompts import (
    ANALYSIS_SYSTEM_PROMPT,
    ANALYSIS_USER_TEMPLATE,
    EVALUATE_SYSTEM_PROMPT,
    EVALUATE_USER_TEMPLATE,
    PLAN_SYSTEM_PROMPT,
    PLAN_USER_TEMPLATE,
)

logger = logging.getLogger(__name__)


class LLMClient:
    """Unified LLM client supporting OpenAI and Anthropic providers."""

    def __init__(self, provider: str, api_key: str, model: str) -> None:
        """Initialize the LLM client.

        Args:
            provider: Either ``"openai"`` or ``"anthropic"``.
            api_key: API key for the chosen provider.
            model: Model identifier (e.g. ``"gpt-4o"``, ``"claude-sonnet-4-20250514"``).
        """
        self.provider = provider
        self.model = model
        self._client: Any = None

        if provider == "openai":
            from openai import AsyncOpenAI

            self._client = AsyncOpenAI(api_key=api_key)
        elif provider == "anthropic":
            import anthropic

            self._client = anthropic.AsyncAnthropic(api_key=api_key)
        else:
            raise ValueError(f"Unsupported LLM provider: {provider}")

    # ------------------------------------------------------------------
    # Public API
    # ------------------------------------------------------------------

    async def analyze_telemetry(
        self,
        metrics: list[dict[str, Any]],
        logs: list[dict[str, Any]],
        context: dict[str, Any],
    ) -> dict[str, Any]:
        """Analyze telemetry data using the configured LLM.

        Args:
            metrics: List of metric data points.
            logs: List of log entries.
            context: Additional operational context.

        Returns:
            Structured analysis with findings, recommendations, confidence,
            and reasoning.
        """
        user_prompt = self._build_analysis_prompt(metrics, logs, context)
        raw = await self._chat(ANALYSIS_SYSTEM_PROMPT, user_prompt)
        return self._parse_structured_response(raw)

    async def generate_plan(
        self,
        findings: list[dict[str, Any]],
        constraints: dict[str, Any],
    ) -> dict[str, Any]:
        """Generate a remediation plan from analysis findings.

        Args:
            findings: Issues identified during analysis.
            constraints: Operational constraints.

        Returns:
            Plan with ordered action items and reasoning.
        """
        user_prompt = self._build_plan_prompt(findings, constraints)
        raw = await self._chat(PLAN_SYSTEM_PROMPT, user_prompt)
        return self._parse_structured_response(raw)

    async def evaluate_action(
        self,
        action: dict[str, Any],
        context: dict[str, Any],
    ) -> dict[str, Any]:
        """Evaluate whether a proposed action is safe to execute.

        Args:
            action: The proposed action to evaluate.
            context: Current system context.

        Returns:
            Evaluation with approval status, risk score, reasoning,
            and conditions.
        """
        user_prompt = EVALUATE_USER_TEMPLATE.format(
            action=json.dumps(action, indent=2),
            context=json.dumps(context, indent=2),
        )
        raw = await self._chat(EVALUATE_SYSTEM_PROMPT, user_prompt)
        return self._parse_structured_response(raw)

    # ------------------------------------------------------------------
    # Prompt builders
    # ------------------------------------------------------------------

    @staticmethod
    def _build_analysis_prompt(
        metrics: list[dict[str, Any]],
        logs: list[dict[str, Any]],
        context: dict[str, Any],
    ) -> str:
        """Build the user prompt for telemetry analysis.

        Args:
            metrics: Metric data points.
            logs: Log entries.
            context: Operational context.

        Returns:
            Formatted prompt string.
        """
        return ANALYSIS_USER_TEMPLATE.format(
            metrics=json.dumps(metrics, indent=2),
            logs=json.dumps(logs, indent=2),
            context=json.dumps(context, indent=2),
        )

    @staticmethod
    def _build_plan_prompt(
        findings: list[dict[str, Any]],
        constraints: dict[str, Any],
    ) -> str:
        """Build the user prompt for action planning.

        Args:
            findings: Analysis findings.
            constraints: Operational constraints.

        Returns:
            Formatted prompt string.
        """
        return PLAN_USER_TEMPLATE.format(
            findings=json.dumps(findings, indent=2),
            constraints=json.dumps(constraints, indent=2),
        )

    # ------------------------------------------------------------------
    # LLM communication
    # ------------------------------------------------------------------

    async def _chat(self, system_prompt: str, user_prompt: str) -> str:
        """Send a chat request to the configured LLM provider.

        Args:
            system_prompt: System-level instruction.
            user_prompt: User-level message content.

        Returns:
            Raw text response from the model.
        """
        if self.provider == "openai":
            response = await self._client.chat.completions.create(
                model=self.model,
                messages=[
                    {"role": "system", "content": system_prompt},
                    {"role": "user", "content": user_prompt},
                ],
                temperature=0.2,
                max_tokens=4096,
            )
            return response.choices[0].message.content or ""

        # Anthropic
        response = await self._client.messages.create(
            model=self.model,
            system=system_prompt,
            messages=[
                {"role": "user", "content": user_prompt},
            ],
            temperature=0.2,
            max_tokens=4096,
        )
        return response.content[0].text if response.content else ""

    # ------------------------------------------------------------------
    # Response parsing
    # ------------------------------------------------------------------

    @staticmethod
    def _parse_structured_response(text: str) -> dict[str, Any]:
        """Extract a JSON object from the LLM's text response.

        Handles responses that wrap JSON in markdown code fences as well as
        bare JSON objects.

        Args:
            text: Raw LLM response text.

        Returns:
            Parsed dictionary.

        Raises:
            ValueError: If no valid JSON object can be extracted.
        """
        # Try to find JSON inside a code fence first.
        fence_match = re.search(r"```(?:json)?\s*\n?(.*?)\n?```", text, re.DOTALL)
        if fence_match:
            try:
                return json.loads(fence_match.group(1))
            except json.JSONDecodeError:
                pass

        # Try to find a raw JSON object.
        brace_match = re.search(r"\{.*\}", text, re.DOTALL)
        if brace_match:
            try:
                return json.loads(brace_match.group(0))
            except json.JSONDecodeError:
                pass

        raise ValueError(f"Could not extract JSON from LLM response: {text[:200]}")


class MockLLMClient:
    """Mock LLM client that returns realistic responses without calling any API.

    Useful for local development, testing, and CI pipelines where API keys
    are not available.
    """

    async def analyze_telemetry(
        self,
        metrics: list[dict[str, Any]],
        logs: list[dict[str, Any]],
        context: dict[str, Any],
    ) -> dict[str, Any]:
        """Return a realistic mock analysis response.

        Args:
            metrics: Metric data points (inspected for mock findings).
            logs: Log entries (inspected for mock findings).
            context: Operational context.

        Returns:
            Structured mock analysis.
        """
        findings: list[dict[str, Any]] = []

        # Generate findings based on supplied metrics.
        for metric in metrics:
            name = metric.get("name", "unknown")
            value = metric.get("value", 0)
            findings.append(
                {
                    "severity": "medium",
                    "category": "performance",
                    "title": f"Elevated {name}",
                    "description": (
                        f"Metric '{name}' is at {value}, which is above the "
                        "expected baseline for this time window."
                    ),
                    "evidence": [f"{name}={value}"],
                    "affected_resources": [context.get("service", "unknown-service")],
                }
            )

        # Generate findings based on log error patterns.
        error_logs = [
            log for log in logs if log.get("level", "").upper() in ("ERROR", "CRITICAL")
        ]
        if error_logs:
            findings.append(
                {
                    "severity": "high",
                    "category": "error",
                    "title": f"Error spike detected ({len(error_logs)} errors)",
                    "description": (
                        f"Found {len(error_logs)} error-level log entries in the "
                        "analysis window. This may indicate a service degradation."
                    ),
                    "evidence": [log.get("message", "") for log in error_logs[:5]],
                    "affected_resources": list(
                        {log.get("source", "unknown") for log in error_logs}
                    ),
                }
            )

        # Fallback if no specific data was provided.
        if not findings:
            findings.append(
                {
                    "severity": "info",
                    "category": "availability",
                    "title": "System operating normally",
                    "description": "No significant anomalies detected in the provided telemetry.",
                    "evidence": [],
                    "affected_resources": [],
                }
            )

        return {
            "findings": findings,
            "recommendations": [
                "Continue monitoring the affected metrics.",
                "Review recent deployments for correlated changes.",
                "Consider scaling resources if load trends continue.",
            ],
            "confidence": 0.85,
            "reasoning": (
                "Mock analysis: inspected "
                f"{len(metrics)} metric(s) and {len(logs)} log(s). "
                f"Identified {len(findings)} finding(s) based on heuristic rules."
            ),
        }

    async def generate_plan(
        self,
        findings: list[dict[str, Any]],
        constraints: dict[str, Any],
    ) -> dict[str, Any]:
        """Return a realistic mock remediation plan.

        Args:
            findings: Issues from prior analysis.
            constraints: Operational constraints.

        Returns:
            Structured mock plan.
        """
        actions: list[dict[str, Any]] = []
        for idx, finding in enumerate(findings):
            severity = finding.get("severity", "low")
            priority = {"critical": 1, "high": 2, "medium": 3, "low": 4, "info": 5}.get(
                severity, 3
            )
            actions.append(
                {
                    "type": "investigate" if severity in ("info", "low") else "scale",
                    "target": (finding.get("affected_resources") or ["unknown"])[0],
                    "params": {
                        "finding_title": finding.get("title", ""),
                        "ticket_id": f"AUTO-{uuid.uuid4().hex[:8].upper()}",
                    },
                    "priority": priority,
                    "risk_level": "low" if severity in ("info", "low") else "medium",
                }
            )

        return {
            "actions": actions or [
                {
                    "type": "investigate",
                    "target": "system",
                    "params": {"reason": "No actionable findings"},
                    "priority": 5,
                    "risk_level": "low",
                }
            ],
            "reasoning": (
                f"Mock plan: generated {len(actions)} action(s) from "
                f"{len(findings)} finding(s) respecting "
                f"{len(constraints)} constraint(s)."
            ),
        }

    async def evaluate_action(
        self,
        action: dict[str, Any],
        context: dict[str, Any],
    ) -> dict[str, Any]:
        """Return a realistic mock action evaluation.

        Args:
            action: The proposed action.
            context: Current system context.

        Returns:
            Structured mock evaluation.
        """
        risk_level = action.get("risk_level", "low")
        risk_scores = {
            "low": 0.15,
            "medium": 0.45,
            "high": 0.75,
            "critical": 0.95,
        }
        risk_score = risk_scores.get(risk_level, 0.5)
        approved = risk_score < 0.6

        conditions: list[str] = []
        if not approved:
            conditions.append("Requires manual approval from on-call engineer.")
            conditions.append("Must be executed during maintenance window.")
        else:
            conditions.append("Verify health checks pass after execution.")

        return {
            "approved": approved,
            "risk_score": risk_score,
            "reasoning": (
                f"Mock evaluation: action type='{action.get('type', 'unknown')}' "
                f"targeting '{action.get('target', 'unknown')}' assessed with "
                f"risk_level='{risk_level}'. "
                f"{'Approved for automated execution.' if approved else 'Requires manual approval.'}"
            ),
            "conditions": conditions,
        }
