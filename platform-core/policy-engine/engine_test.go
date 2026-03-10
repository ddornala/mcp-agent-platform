package policyengine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// setupTestPolicies writes a minimal policy file to a temporary directory and
// returns the directory path.
func setupTestPolicies(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	policy := `package mcp.test

default allow = false

allow {
	input.action == "restart_pod"
}

allow {
	input.action == "scale_up"
	input.parameters.replicas <= 5
}

deny[msg] {
	input.action == "scale_up"
	input.parameters.replicas > 5
	msg := sprintf("cannot scale beyond 5 replicas, requested %d", [input.parameters.replicas])
}

deny[msg] {
	input.action == "terminate"
	not input.parameters.approved
	msg := "termination requires explicit approval"
}
`

	err := os.WriteFile(filepath.Join(dir, "test.rego"), []byte(policy), 0644)
	if err != nil {
		t.Fatalf("writing test policy: %v", err)
	}
	return dir
}

func TestNewPolicyEngine(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	policies := engine.ListPolicies()
	if len(policies) != 1 {
		t.Fatalf("expected 1 policy, got %d", len(policies))
	}
	if policies[0].ID != "test" {
		t.Errorf("expected policy ID 'test', got %q", policies[0].ID)
	}
}

func TestEvaluate_AllowedAction(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	result, err := engine.Evaluate(context.Background(), EvaluationInput{
		Action:     "restart_pod",
		Resource:   "pod/web-1",
		Agent:      "infra-agent",
		Parameters: map[string]interface{}{},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if !result.Allowed {
		t.Errorf("expected action to be allowed, got denied. reasons: %v", result.Reasons)
	}
	if len(result.Violations) != 0 {
		t.Errorf("expected no violations, got %d", len(result.Violations))
	}
}

func TestEvaluate_DeniedByViolation(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	result, err := engine.Evaluate(context.Background(), EvaluationInput{
		Action:   "scale_up",
		Resource: "deployment/api",
		Agent:    "infra-agent",
		Parameters: map[string]interface{}{
			"replicas": float64(20),
		},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if result.Allowed {
		t.Error("expected action to be denied due to violation")
	}
	if len(result.Violations) == 0 {
		t.Error("expected at least one violation")
	}
}

func TestEvaluate_DeniedNoMatchingAllow(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	result, err := engine.Evaluate(context.Background(), EvaluationInput{
		Action:     "unknown_action",
		Resource:   "some-resource",
		Agent:      "some-agent",
		Parameters: map[string]interface{}{},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if result.Allowed {
		t.Error("expected action to be denied because no policy allows it")
	}
}

func TestEvaluate_TerminateWithoutApproval(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	result, err := engine.Evaluate(context.Background(), EvaluationInput{
		Action:   "terminate",
		Resource: "instance/i-123",
		Agent:    "infra-agent",
		Parameters: map[string]interface{}{
			"approved": false,
		},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if result.Allowed {
		t.Error("expected termination to be denied without approval")
	}

	foundViolation := false
	for _, v := range result.Violations {
		if v.Message == "termination requires explicit approval" {
			foundViolation = true
			break
		}
	}
	if !foundViolation {
		t.Error("expected 'termination requires explicit approval' violation")
	}
}

func TestEvaluate_AllowedScaleWithinLimits(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	result, err := engine.Evaluate(context.Background(), EvaluationInput{
		Action:   "scale_up",
		Resource: "deployment/api",
		Agent:    "infra-agent",
		Parameters: map[string]interface{}{
			"replicas": float64(3),
		},
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if !result.Allowed {
		t.Errorf("expected scale_up with 3 replicas to be allowed, reasons: %v, violations: %v",
			result.Reasons, result.Violations)
	}
}

func TestReloadPolicies(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	// Add another policy file.
	additional := `package mcp.extra

default allow = false

allow {
	input.action == "custom_action"
}
`
	err = os.WriteFile(filepath.Join(dir, "extra.rego"), []byte(additional), 0644)
	if err != nil {
		t.Fatalf("writing extra policy: %v", err)
	}

	if err := engine.ReloadPolicies(); err != nil {
		t.Fatalf("ReloadPolicies: %v", err)
	}

	policies := engine.ListPolicies()
	if len(policies) != 2 {
		t.Errorf("expected 2 policies after reload, got %d", len(policies))
	}
}

func TestListPolicies(t *testing.T) {
	dir := setupTestPolicies(t)
	engine, err := NewPolicyEngine(dir)
	if err != nil {
		t.Fatalf("NewPolicyEngine: %v", err)
	}

	policies := engine.ListPolicies()
	if len(policies) == 0 {
		t.Error("expected at least one policy")
	}

	for _, p := range policies {
		if p.ID == "" {
			t.Error("policy ID should not be empty")
		}
		if p.Path == "" {
			t.Error("policy Path should not be empty")
		}
	}
}
