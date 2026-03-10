"""Decision planner combining LLM intelligence with statistical anomaly detection.

Orchestrates the full analysis pipeline: anomaly detection on raw metrics,
LLM-powered reasoning, finding merging, and policy validation.
"""

from __future__ import annotations

import logging
from typing import Any, Protocol

import httpx

from anomaly_detection.detector import AnomalyDetector
from models import (
    ActionItem,
    AnalysisRequest,
    AnalysisResponse,
    AnomalyPoint,
    EvaluateRequest,
    EvaluateResponse,
    PlanRequest,
    PlanResponse,
)

logger = logging.getLogger(__name__)


class LLMClientProtocol(Protocol):
    """Protocol describing the methods required from an LLM client."""

    async def analyze_telemetry(
        self,
        metrics: list[dict[str, Any]],
        logs: list[dict[str, Any]],
        context: dict[str, Any],
    ) -> dict[str, Any]: ...

    async def generate_plan(
        self,
        findings: list[dict[str, Any]],
        constraints: dict[str, Any],
    ) -> dict[str, Any]: ...

    async def evaluate_action(
        self,
        action: dict[str, Any],
        context: dict[str, Any],
    ) -> dict[str, Any]: ...


class DecisionPlanner:
    """Combines LLM-powered reasoning with statistical anomaly detection.

    The planner runs anomaly detection on raw metric values, feeds the
    results alongside logs and context into an LLM for deeper analysis,
    then merges findings from both sources.
    """

    def __init__(
        self,
        llm_client: LLMClientProtocol,
        anomaly_detector: AnomalyDetector,
        policy_engine_url: str | None = None,
    ) -> None:
        """Initialize the decision planner.

        Args:
            llm_client: An LLM client (real or mock) for AI-powered reasoning.
            anomaly_detector: Statistical anomaly detector instance.
            policy_engine_url: Optional URL of the policy engine for action
                validation.  If ``None``, policy validation is skipped.
        """
        self.llm = llm_client
        self.detector = anomaly_detector
        self.policy_engine_url = policy_engine_url

    # ------------------------------------------------------------------
    # Public pipeline methods
    # ------------------------------------------------------------------

    async def analyze(self, request: AnalysisRequest) -> AnalysisResponse:
        """Run the full analysis pipeline.

        Steps:
            1. Run anomaly detection on each metric's values.
            2. Send telemetry (with anomaly context) to the LLM.
            3. Merge statistical and LLM findings.
            4. Build and return the ``AnalysisResponse``.

        Args:
            request: Incoming analysis request.

        Returns:
            Unified analysis response.
        """
        # Step 1 -- statistical anomaly detection
        anomaly_findings: list[dict[str, Any]] = []
        for metric in request.metrics:
            name = metric.get("name", "unknown")
            values = metric.get("values", [])
            if not values:
                # Single-value metric; skip anomaly detection.
                continue
            result = self.detector.detect_all(values)
            self.detector.update_thresholds(name, values)
            if result["total_anomalies"] > 0:
                anomaly_findings.append(
                    {
                        "severity": "high" if result["total_anomalies"] > 3 else "medium",
                        "category": "performance",
                        "title": f"Anomalies detected in {name}",
                        "description": (
                            f"Detected {result['total_anomalies']} anomalous points "
                            f"in {result['total_points']} observations for metric '{name}'."
                        ),
                        "evidence": [
                            f"index={a['index']} value={a['value']} score={a['score']}"
                            for a in result["anomalies"][:5]
                        ],
                        "affected_resources": [name],
                        "source": "anomaly_detection",
                    }
                )

        # Step 2 -- LLM analysis
        enriched_context = {
            **request.context,
            "anomaly_summary": (
                f"{len(anomaly_findings)} metric(s) with detected anomalies"
            ),
        }
        llm_result = await self.llm.analyze_telemetry(
            request.metrics, request.logs, enriched_context
        )
        llm_findings = llm_result.get("findings", [])
        for f in llm_findings:
            f.setdefault("source", "llm")

        # Step 3 -- merge
        merged = self._merge_findings(llm_findings, anomaly_findings)

        return AnalysisResponse(
            findings=merged,
            recommendations=llm_result.get("recommendations", []),
            confidence=llm_result.get("confidence", 0.0),
            reasoning=llm_result.get("reasoning", ""),
        )

    async def plan(self, request: PlanRequest) -> PlanResponse:
        """Generate and optionally validate a remediation plan.

        Args:
            request: Plan request with findings and constraints.

        Returns:
            Plan response with ordered action items.
        """
        llm_plan = await self.llm.generate_plan(
            request.findings,
            request.constraints,
        )

        raw_actions = llm_plan.get("actions", [])

        # Validate against policy engine if configured.
        if self.policy_engine_url:
            raw_actions = await self._validate_against_policy(raw_actions)

        actions = [
            ActionItem(
                type=a.get("type", "investigate"),
                target=a.get("target", "unknown"),
                params=a.get("params", {}),
                priority=a.get("priority", 3),
                risk_level=a.get("risk_level", "low"),
            )
            for a in raw_actions
        ]

        return PlanResponse(
            actions=actions,
            reasoning=llm_plan.get("reasoning", ""),
        )

    async def evaluate(self, request: EvaluateRequest) -> EvaluateResponse:
        """Evaluate a proposed action for safety and risk.

        Args:
            request: Evaluation request with action and context.

        Returns:
            Evaluation response with approval decision.
        """
        result = await self.llm.evaluate_action(request.action, request.context)

        return EvaluateResponse(
            approved=result.get("approved", False),
            risk_score=result.get("risk_score", 1.0),
            reasoning=result.get("reasoning", ""),
            conditions=result.get("conditions", []),
        )

    # ------------------------------------------------------------------
    # Internal helpers
    # ------------------------------------------------------------------

    @staticmethod
    def _merge_findings(
        llm_findings: list[dict[str, Any]],
        anomaly_findings: list[dict[str, Any]],
    ) -> list[dict[str, Any]]:
        """Merge LLM and anomaly detection findings, removing duplicates.

        Deduplication is based on affected resources: if both sources flag
        the same resource, the LLM finding is kept (richer detail) and the
        anomaly evidence is appended.

        Args:
            llm_findings: Findings from the LLM analysis.
            anomaly_findings: Findings from statistical detection.

        Returns:
            Merged and deduplicated list of findings.
        """
        # Build index of LLM findings by affected resource.
        llm_index: dict[str, dict[str, Any]] = {}
        for f in llm_findings:
            for res in f.get("affected_resources", []):
                llm_index[res] = f

        merged: list[dict[str, Any]] = list(llm_findings)

        for af in anomaly_findings:
            resources = af.get("affected_resources", [])
            duplicate = False
            for res in resources:
                if res in llm_index:
                    # Enrich the existing LLM finding with anomaly evidence.
                    existing = llm_index[res]
                    existing_evidence = existing.get("evidence", [])
                    existing_evidence.extend(af.get("evidence", []))
                    existing["evidence"] = existing_evidence
                    duplicate = True
                    break
            if not duplicate:
                merged.append(af)

        # Sort by severity.
        severity_order = {"critical": 0, "high": 1, "medium": 2, "low": 3, "info": 4}
        merged.sort(key=lambda f: severity_order.get(f.get("severity", "info"), 5))

        return merged

    async def _validate_against_policy(
        self,
        actions: list[dict[str, Any]],
    ) -> list[dict[str, Any]]:
        """Validate proposed actions against the policy engine.

        Actions that violate policy are annotated with a ``"policy_blocked"``
        flag and their risk level is elevated to ``"critical"``.

        Args:
            actions: Raw action dictionaries from the LLM.

        Returns:
            Actions with policy validation annotations.
        """
        if not self.policy_engine_url:
            return actions

        validated: list[dict[str, Any]] = []
        async with httpx.AsyncClient(timeout=10.0) as client:
            for action in actions:
                try:
                    resp = await client.post(
                        f"{self.policy_engine_url}/api/v1/validate",
                        json={"action": action},
                    )
                    if resp.status_code == 200:
                        result = resp.json()
                        if not result.get("allowed", True):
                            action["policy_blocked"] = True
                            action["risk_level"] = "critical"
                            action["policy_reason"] = result.get("reason", "Policy violation")
                            logger.warning(
                                "Action blocked by policy: %s -> %s",
                                action.get("type"),
                                result.get("reason"),
                            )
                except httpx.HTTPError as exc:
                    logger.error("Policy engine request failed: %s", exc)
                    # If the policy engine is unavailable, allow with a warning.
                    action["policy_warning"] = "Policy engine unavailable"

                validated.append(action)

        return validated
