"""Statistical and ML-based anomaly detection for time-series metrics.

Provides multiple detection strategies (Z-score, IQR, Isolation Forest) and a
dynamic threshold tracker that adapts to changing baselines over time.
"""

from __future__ import annotations

import logging
from dataclasses import dataclass, field
from typing import Any

import numpy as np
from sklearn.ensemble import IsolationForest

logger = logging.getLogger(__name__)


@dataclass
class AnomalyPoint:
    """Represents a single anomalous data point."""

    index: int
    value: float
    score: float
    method: str
    is_anomaly: bool


@dataclass
class DynamicThreshold:
    """Maintains a running mean and standard deviation for a single metric.

    Uses Welford's online algorithm so that thresholds can be updated
    incrementally without storing the full history.
    """

    count: int = 0
    mean: float = 0.0
    m2: float = 0.0

    @property
    def std(self) -> float:
        """Current standard deviation estimate."""
        if self.count < 2:
            return 0.0
        return float(np.sqrt(self.m2 / (self.count - 1)))

    def update(self, value: float) -> None:
        """Incorporate a new observation using Welford's algorithm.

        Args:
            value: New metric value to incorporate.
        """
        self.count += 1
        delta = value - self.mean
        self.mean += delta / self.count
        delta2 = value - self.mean
        self.m2 += delta * delta2

    def is_anomalous(self, value: float, sigma: float = 3.0) -> bool:
        """Check whether *value* falls outside *sigma* standard deviations.

        Args:
            value: The value to test.
            sigma: Number of standard deviations for the threshold.

        Returns:
            ``True`` if the value is anomalous.
        """
        if self.count < 10:
            # Not enough data to make a judgment.
            return False
        return abs(value - self.mean) > sigma * self.std


class AnomalyDetector:
    """Multi-method anomaly detector for time-series metric data."""

    def __init__(self) -> None:
        self._thresholds: dict[str, DynamicThreshold] = {}

    # ------------------------------------------------------------------
    # Detection methods
    # ------------------------------------------------------------------

    @staticmethod
    def detect_zscore(
        values: list[float],
        threshold: float = 3.0,
    ) -> list[AnomalyPoint]:
        """Detect anomalies using the Z-score (standard score) method.

        Points whose absolute Z-score exceeds *threshold* are flagged.

        Args:
            values: Ordered list of metric values.
            threshold: Z-score threshold (default 3.0).

        Returns:
            List of anomaly points detected.
        """
        if len(values) < 3:
            return []

        arr = np.array(values, dtype=np.float64)
        mean = float(np.mean(arr))
        std = float(np.std(arr, ddof=1))

        if std == 0:
            return []

        results: list[AnomalyPoint] = []
        for i, v in enumerate(values):
            z = abs(v - mean) / std
            if z > threshold:
                results.append(
                    AnomalyPoint(
                        index=i,
                        value=v,
                        score=round(z, 4),
                        method="zscore",
                        is_anomaly=True,
                    )
                )
        return results

    @staticmethod
    def detect_iqr(
        values: list[float],
        multiplier: float = 1.5,
    ) -> list[AnomalyPoint]:
        """Detect anomalies using the Interquartile Range (IQR) method.

        Values outside ``[Q1 - multiplier*IQR, Q3 + multiplier*IQR]`` are
        flagged.

        Args:
            values: Ordered list of metric values.
            multiplier: IQR multiplier (default 1.5).

        Returns:
            List of anomaly points detected.
        """
        if len(values) < 4:
            return []

        arr = np.array(values, dtype=np.float64)
        q1 = float(np.percentile(arr, 25))
        q3 = float(np.percentile(arr, 75))
        iqr = q3 - q1

        if iqr == 0:
            return []

        lower = q1 - multiplier * iqr
        upper = q3 + multiplier * iqr

        results: list[AnomalyPoint] = []
        for i, v in enumerate(values):
            if v < lower or v > upper:
                distance = max(lower - v, v - upper, 0.0)
                score = distance / iqr if iqr else 0.0
                results.append(
                    AnomalyPoint(
                        index=i,
                        value=v,
                        score=round(score, 4),
                        method="iqr",
                        is_anomaly=True,
                    )
                )
        return results

    @staticmethod
    def detect_isolation_forest(
        values: list[float],
        contamination: float = 0.1,
    ) -> list[AnomalyPoint]:
        """Detect anomalies using scikit-learn's Isolation Forest.

        Args:
            values: Ordered list of metric values.
            contamination: Expected fraction of anomalies (default 0.1).

        Returns:
            List of anomaly points detected.
        """
        if len(values) < 10:
            return []

        arr = np.array(values, dtype=np.float64).reshape(-1, 1)

        model = IsolationForest(
            contamination=contamination,
            random_state=42,
            n_estimators=100,
        )
        predictions = model.fit_predict(arr)
        scores = model.decision_function(arr)

        results: list[AnomalyPoint] = []
        for i, (pred, score) in enumerate(zip(predictions, scores)):
            if pred == -1:
                results.append(
                    AnomalyPoint(
                        index=i,
                        value=values[i],
                        score=round(float(-score), 4),
                        method="isolation_forest",
                        is_anomaly=True,
                    )
                )
        return results

    def detect_all(self, values: list[float]) -> dict[str, Any]:
        """Run all detection methods and merge the results.

        Each anomaly point is deduplicated by index, keeping the method
        list and highest score across detectors.

        Args:
            values: Ordered list of metric values.

        Returns:
            Dictionary containing ``"anomalies"`` (deduplicated list) and
            ``"by_method"`` breakdown.
        """
        zscore_results = self.detect_zscore(values)
        iqr_results = self.detect_iqr(values)
        forest_results = self.detect_isolation_forest(values)

        # Merge by index, keeping the highest score.
        merged: dict[int, dict[str, Any]] = {}
        for point in zscore_results + iqr_results + forest_results:
            if point.index in merged:
                existing = merged[point.index]
                existing["methods"].append(point.method)
                existing["score"] = max(existing["score"], point.score)
            else:
                merged[point.index] = {
                    "index": point.index,
                    "value": point.value,
                    "score": point.score,
                    "methods": [point.method],
                    "is_anomaly": True,
                }

        anomalies = sorted(merged.values(), key=lambda a: a["score"], reverse=True)

        return {
            "anomalies": anomalies,
            "by_method": {
                "zscore": [
                    {"index": p.index, "value": p.value, "score": p.score}
                    for p in zscore_results
                ],
                "iqr": [
                    {"index": p.index, "value": p.value, "score": p.score}
                    for p in iqr_results
                ],
                "isolation_forest": [
                    {"index": p.index, "value": p.value, "score": p.score}
                    for p in forest_results
                ],
            },
            "total_points": len(values),
            "total_anomalies": len(anomalies),
        }

    # ------------------------------------------------------------------
    # Dynamic threshold management
    # ------------------------------------------------------------------

    def update_thresholds(self, metric_name: str, values: list[float]) -> None:
        """Update the dynamic threshold model for *metric_name*.

        Each value is incorporated into a running mean/std tracker so that
        future anomaly checks can use adaptive thresholds.

        Args:
            metric_name: Identifier for the metric.
            values: New values to incorporate.
        """
        if metric_name not in self._thresholds:
            self._thresholds[metric_name] = DynamicThreshold()

        threshold = self._thresholds[metric_name]
        for v in values:
            threshold.update(v)

        logger.debug(
            "Updated threshold for %s: mean=%.4f std=%.4f (n=%d)",
            metric_name,
            threshold.mean,
            threshold.std,
            threshold.count,
        )

    def get_threshold(self, metric_name: str) -> DynamicThreshold | None:
        """Retrieve the dynamic threshold for a metric, if it exists.

        Args:
            metric_name: Identifier for the metric.

        Returns:
            The ``DynamicThreshold`` instance, or ``None``.
        """
        return self._thresholds.get(metric_name)
