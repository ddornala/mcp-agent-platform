"""Tests for the anomaly detection module.

Covers Z-score, IQR, Isolation Forest detectors, and the dynamic
threshold tracker.
"""

from __future__ import annotations

import pytest
import numpy as np

from anomaly_detection.detector import AnomalyDetector, AnomalyPoint, DynamicThreshold


# ---------------------------------------------------------------------------
# Fixtures
# ---------------------------------------------------------------------------


@pytest.fixture
def detector() -> AnomalyDetector:
    """Return a fresh AnomalyDetector instance."""
    return AnomalyDetector()


def _normal_with_outliers(
    n: int = 100,
    mean: float = 50.0,
    std: float = 5.0,
    outlier_indices: list[int] | None = None,
    outlier_value: float = 200.0,
    seed: int = 42,
) -> list[float]:
    """Generate normally distributed data with injected outliers.

    Args:
        n: Number of data points.
        mean: Mean of the normal distribution.
        std: Standard deviation.
        outlier_indices: Indices where outliers should be placed.
        outlier_value: Value to set at outlier positions.
        seed: Random seed for reproducibility.

    Returns:
        List of float values.
    """
    rng = np.random.default_rng(seed)
    values = rng.normal(mean, std, n).tolist()
    if outlier_indices:
        for idx in outlier_indices:
            if 0 <= idx < n:
                values[idx] = outlier_value
    return values


# ---------------------------------------------------------------------------
# Z-Score tests
# ---------------------------------------------------------------------------


class TestZScore:
    """Tests for Z-score based anomaly detection."""

    def test_no_anomalies_in_normal_data(self, detector: AnomalyDetector) -> None:
        """Normal data without outliers should produce no anomalies."""
        values = _normal_with_outliers(n=100, outlier_indices=[])
        results = detector.detect_zscore(values)
        assert len(results) == 0

    def test_detects_single_outlier(self, detector: AnomalyDetector) -> None:
        """A single extreme outlier should be detected."""
        values = _normal_with_outliers(
            n=100, mean=50, std=5, outlier_indices=[50], outlier_value=200
        )
        results = detector.detect_zscore(values, threshold=3.0)
        assert len(results) >= 1
        detected_indices = {r.index for r in results}
        assert 50 in detected_indices

    def test_detects_multiple_outliers(self, detector: AnomalyDetector) -> None:
        """Multiple injected outliers should all be detected."""
        indices = [10, 30, 70, 90]
        values = _normal_with_outliers(
            n=100, mean=50, std=5, outlier_indices=indices, outlier_value=300
        )
        results = detector.detect_zscore(values, threshold=3.0)
        detected_indices = {r.index for r in results}
        for idx in indices:
            assert idx in detected_indices, f"Outlier at index {idx} not detected"

    def test_returns_anomaly_point_structure(self, detector: AnomalyDetector) -> None:
        """Each result should have the correct AnomalyPoint fields."""
        values = _normal_with_outliers(
            n=100, outlier_indices=[25], outlier_value=500
        )
        results = detector.detect_zscore(values)
        assert len(results) >= 1
        point = results[0]
        assert isinstance(point, AnomalyPoint)
        assert point.method == "zscore"
        assert point.is_anomaly is True
        assert point.score > 0

    def test_too_few_values(self, detector: AnomalyDetector) -> None:
        """Fewer than 3 values should return an empty list."""
        assert detector.detect_zscore([1.0, 2.0]) == []

    def test_constant_values(self, detector: AnomalyDetector) -> None:
        """All-identical values (std=0) should produce no anomalies."""
        values = [42.0] * 50
        assert detector.detect_zscore(values) == []


# ---------------------------------------------------------------------------
# IQR tests
# ---------------------------------------------------------------------------


class TestIQR:
    """Tests for IQR-based anomaly detection."""

    def test_no_anomalies_in_uniform_data(self, detector: AnomalyDetector) -> None:
        """Uniform data should produce no anomalies with standard IQR."""
        rng = np.random.default_rng(42)
        values = rng.normal(100, 10, 100).tolist()
        results = detector.detect_iqr(values)
        # Some borderline points might appear, but extreme outliers should not.
        assert len(results) < 10

    def test_detects_extreme_outlier(self, detector: AnomalyDetector) -> None:
        """An extreme outlier should be caught by IQR."""
        values = _normal_with_outliers(
            n=100, mean=50, std=5, outlier_indices=[42], outlier_value=500
        )
        results = detector.detect_iqr(values, multiplier=1.5)
        detected_indices = {r.index for r in results}
        assert 42 in detected_indices

    def test_multiplier_sensitivity(self, detector: AnomalyDetector) -> None:
        """A tighter multiplier should detect more points."""
        values = _normal_with_outliers(
            n=200, mean=50, std=5, outlier_indices=[10, 100, 190], outlier_value=90
        )
        tight = detector.detect_iqr(values, multiplier=1.0)
        loose = detector.detect_iqr(values, multiplier=3.0)
        assert len(tight) >= len(loose)

    def test_too_few_values(self, detector: AnomalyDetector) -> None:
        """Fewer than 4 values should return an empty list."""
        assert detector.detect_iqr([1.0, 2.0, 3.0]) == []

    def test_constant_values(self, detector: AnomalyDetector) -> None:
        """All-identical values (IQR=0) should produce no anomalies."""
        values = [10.0] * 50
        assert detector.detect_iqr(values) == []


# ---------------------------------------------------------------------------
# Isolation Forest tests
# ---------------------------------------------------------------------------


class TestIsolationForest:
    """Tests for Isolation Forest based anomaly detection."""

    def test_detects_outlier_in_normal_data(self, detector: AnomalyDetector) -> None:
        """An extreme outlier should be flagged by Isolation Forest."""
        values = _normal_with_outliers(
            n=100, mean=50, std=5, outlier_indices=[60], outlier_value=500
        )
        results = detector.detect_isolation_forest(values, contamination=0.05)
        detected_indices = {r.index for r in results}
        assert 60 in detected_indices

    def test_contamination_controls_count(self, detector: AnomalyDetector) -> None:
        """Higher contamination should flag more points."""
        values = _normal_with_outliers(n=100, outlier_indices=[])
        low = detector.detect_isolation_forest(values, contamination=0.05)
        high = detector.detect_isolation_forest(values, contamination=0.2)
        assert len(high) >= len(low)

    def test_too_few_values(self, detector: AnomalyDetector) -> None:
        """Fewer than 10 values should return an empty list."""
        assert detector.detect_isolation_forest([1.0] * 9) == []

    def test_result_structure(self, detector: AnomalyDetector) -> None:
        """Each result should be a valid AnomalyPoint."""
        values = _normal_with_outliers(
            n=50, outlier_indices=[5], outlier_value=1000
        )
        results = detector.detect_isolation_forest(values)
        for r in results:
            assert isinstance(r, AnomalyPoint)
            assert r.method == "isolation_forest"
            assert r.is_anomaly is True


# ---------------------------------------------------------------------------
# detect_all / merged results
# ---------------------------------------------------------------------------


class TestDetectAll:
    """Tests for the merged multi-method detection pipeline."""

    def test_merges_results(self, detector: AnomalyDetector) -> None:
        """detect_all should return merged and by-method breakdowns."""
        values = _normal_with_outliers(
            n=100, outlier_indices=[50], outlier_value=500
        )
        result = detector.detect_all(values)
        assert "anomalies" in result
        assert "by_method" in result
        assert "total_points" in result
        assert result["total_points"] == 100
        assert result["total_anomalies"] >= 1

    def test_extreme_outlier_detected_by_multiple_methods(
        self, detector: AnomalyDetector
    ) -> None:
        """A very extreme outlier should be flagged by multiple methods."""
        values = _normal_with_outliers(
            n=100, mean=50, std=5, outlier_indices=[75], outlier_value=1000
        )
        result = detector.detect_all(values)
        # Find the merged anomaly for index 75.
        anomaly_75 = [a for a in result["anomalies"] if a["index"] == 75]
        assert len(anomaly_75) == 1
        assert len(anomaly_75[0]["methods"]) >= 2, (
            "Extreme outlier should be caught by at least 2 methods"
        )


# ---------------------------------------------------------------------------
# Dynamic threshold tests
# ---------------------------------------------------------------------------


class TestDynamicThreshold:
    """Tests for the DynamicThreshold running statistics tracker."""

    def test_initial_state(self) -> None:
        """New threshold should have zero count and std."""
        dt = DynamicThreshold()
        assert dt.count == 0
        assert dt.mean == 0.0
        assert dt.std == 0.0

    def test_single_update(self) -> None:
        """After one update, mean should equal that value."""
        dt = DynamicThreshold()
        dt.update(42.0)
        assert dt.count == 1
        assert dt.mean == 42.0

    def test_mean_convergence(self) -> None:
        """Mean should converge to the true mean with enough samples."""
        dt = DynamicThreshold()
        rng = np.random.default_rng(42)
        samples = rng.normal(100, 10, 1000)
        for v in samples:
            dt.update(float(v))
        assert abs(dt.mean - 100) < 2.0, f"Mean {dt.mean} too far from 100"
        assert abs(dt.std - 10) < 2.0, f"Std {dt.std} too far from 10"

    def test_is_anomalous_insufficient_data(self) -> None:
        """Should not flag anomalies with fewer than 10 observations."""
        dt = DynamicThreshold()
        for i in range(9):
            dt.update(float(i))
        assert dt.is_anomalous(1000.0) is False

    def test_is_anomalous_detects_extreme(self) -> None:
        """Should flag values far from the mean as anomalous."""
        dt = DynamicThreshold()
        rng = np.random.default_rng(42)
        for v in rng.normal(50, 5, 100):
            dt.update(float(v))
        assert dt.is_anomalous(200.0, sigma=3.0) is True
        assert dt.is_anomalous(50.0, sigma=3.0) is False

    def test_update_thresholds_on_detector(self, detector: AnomalyDetector) -> None:
        """AnomalyDetector should store and update named thresholds."""
        values = [10.0, 12.0, 11.0, 13.0, 10.5]
        detector.update_thresholds("cpu_usage", values)
        threshold = detector.get_threshold("cpu_usage")
        assert threshold is not None
        assert threshold.count == 5
        assert abs(threshold.mean - np.mean(values)) < 0.01
