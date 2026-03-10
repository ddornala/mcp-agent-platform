package policyengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/open-policy-agent/opa/rego"
)

// EvaluationInput represents the input to a policy evaluation.
type EvaluationInput struct {
	Action     string                 `json:"action"`
	Resource   string                 `json:"resource"`
	Agent      string                 `json:"agent"`
	Parameters map[string]interface{} `json:"parameters"`
	Context    map[string]interface{} `json:"context"`
}

// EvaluationResult contains the outcome of a policy evaluation.
type EvaluationResult struct {
	ID          string            `json:"id"`
	Allowed     bool              `json:"allowed"`
	Reasons     []string          `json:"reasons"`
	Violations  []PolicyViolation `json:"violations"`
	EvaluatedAt time.Time         `json:"evaluated_at"`
}

// PolicyViolation represents a single policy rule violation.
type PolicyViolation struct {
	PolicyID string `json:"policy_id"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

// PolicyInfo describes a loaded policy.
type PolicyInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
}

// loadedPolicy holds a parsed policy module and its metadata.
type loadedPolicy struct {
	info    PolicyInfo
	content string
}

// PolicyEngine evaluates actions against OPA policies loaded from disk.
type PolicyEngine struct {
	policyDir string
	policies  map[string]*loadedPolicy
	mu        sync.RWMutex
}

// NewPolicyEngine creates a new PolicyEngine and loads all .rego files from policyDir.
func NewPolicyEngine(policyDir string) (*PolicyEngine, error) {
	pe := &PolicyEngine{
		policyDir: policyDir,
		policies:  make(map[string]*loadedPolicy),
	}
	if err := pe.ReloadPolicies(); err != nil {
		return nil, fmt.Errorf("failed to load policies: %w", err)
	}
	return pe, nil
}

// ReloadPolicies hot-reloads all .rego files from the policy directory.
func (pe *PolicyEngine) ReloadPolicies() error {
	pe.mu.Lock()
	defer pe.mu.Unlock()

	entries, err := os.ReadDir(pe.policyDir)
	if err != nil {
		return fmt.Errorf("reading policy directory %s: %w", pe.policyDir, err)
	}

	loaded := make(map[string]*loadedPolicy)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".rego") {
			continue
		}

		path := filepath.Join(pe.policyDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading policy file %s: %w", path, err)
		}

		name := strings.TrimSuffix(entry.Name(), ".rego")
		id := name

		loaded[id] = &loadedPolicy{
			info: PolicyInfo{
				ID:          id,
				Name:        name,
				Description: fmt.Sprintf("Policy loaded from %s", entry.Name()),
				Path:        path,
			},
			content: string(data),
		}
	}

	pe.policies = loaded
	return nil
}

// Evaluate evaluates the given input against all loaded policies.
//
// The engine queries each policy package for "allow" and "deny" rules.
// The action is allowed only if at least one policy allows it and no policy
// produces a deny message. Deny messages are collected as violations.
func (pe *PolicyEngine) Evaluate(ctx context.Context, input EvaluationInput) (*EvaluationResult, error) {
	pe.mu.RLock()
	defer pe.mu.RUnlock()

	result := &EvaluationResult{
		ID:          uuid.New().String(),
		Allowed:     false,
		Reasons:     []string{},
		Violations:  []PolicyViolation{},
		EvaluatedAt: time.Now().UTC(),
	}

	if len(pe.policies) == 0 {
		result.Allowed = false
		result.Reasons = append(result.Reasons, "no policies loaded")
		return result, nil
	}

	inputMap := map[string]interface{}{
		"action":     input.Action,
		"resource":   input.Resource,
		"agent":      input.Agent,
		"parameters": input.Parameters,
		"context":    input.Context,
	}

	anyAllow := false

	for policyID, pol := range pe.policies {
		// Determine the package name from the policy ID to build the query paths.
		pkg := inferPackage(pol.content, policyID)

		// Evaluate the "allow" rule.
		allowed, err := pe.evaluateAllow(ctx, pol.content, policyID, pkg, inputMap)
		if err != nil {
			return nil, fmt.Errorf("evaluating allow in policy %s: %w", policyID, err)
		}
		if allowed {
			anyAllow = true
			result.Reasons = append(result.Reasons, fmt.Sprintf("policy %s: allow", policyID))
		}

		// Evaluate the "deny" rule to collect violations.
		denyMessages, err := pe.evaluateDeny(ctx, pol.content, policyID, pkg, inputMap)
		if err != nil {
			return nil, fmt.Errorf("evaluating deny in policy %s: %w", policyID, err)
		}
		for _, msg := range denyMessages {
			result.Violations = append(result.Violations, PolicyViolation{
				PolicyID: policyID,
				Rule:     "deny",
				Message:  msg,
				Severity: "high",
			})
		}
	}

	result.Allowed = anyAllow && len(result.Violations) == 0

	if !result.Allowed && len(result.Violations) == 0 {
		result.Reasons = append(result.Reasons, "no policy explicitly allows this action")
	}

	return result, nil
}

// evaluateAllow queries the allow rule within a single policy module.
func (pe *PolicyEngine) evaluateAllow(ctx context.Context, module, moduleID, pkg string, input map[string]interface{}) (bool, error) {
	query := fmt.Sprintf("data.%s.allow", pkg)

	r := rego.New(
		rego.Query(query),
		rego.Module(moduleID+".rego", module),
		rego.Input(input),
	)

	rs, err := r.Eval(ctx)
	if err != nil {
		return false, err
	}

	if len(rs) == 0 || len(rs[0].Expressions) == 0 {
		return false, nil
	}

	val, ok := rs[0].Expressions[0].Value.(bool)
	if !ok {
		return false, nil
	}
	return val, nil
}

// evaluateDeny queries the deny rule within a single policy module and returns
// the set of denial messages.
func (pe *PolicyEngine) evaluateDeny(ctx context.Context, module, moduleID, pkg string, input map[string]interface{}) ([]string, error) {
	query := fmt.Sprintf("data.%s.deny", pkg)

	r := rego.New(
		rego.Query(query),
		rego.Module(moduleID+".rego", module),
		rego.Input(input),
	)

	rs, err := r.Eval(ctx)
	if err != nil {
		return nil, err
	}

	var messages []string
	for _, result := range rs {
		for _, expr := range result.Expressions {
			switch v := expr.Value.(type) {
			case []interface{}:
				for _, item := range v {
					if s, ok := item.(string); ok {
						messages = append(messages, s)
					}
				}
			case map[string]interface{}:
				for _, item := range v {
					if s, ok := item.(string); ok {
						messages = append(messages, s)
					}
				}
			}
		}
	}

	return messages, nil
}

// inferPackage extracts the OPA package name from the module source.
// Falls back to the policy ID if parsing fails.
func inferPackage(content, fallback string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "package "))
		}
	}
	return fallback
}

// ListPolicies returns metadata for all loaded policies.
func (pe *PolicyEngine) ListPolicies() []PolicyInfo {
	pe.mu.RLock()
	defer pe.mu.RUnlock()

	infos := make([]PolicyInfo, 0, len(pe.policies))
	for _, p := range pe.policies {
		infos = append(infos, p.info)
	}
	return infos
}
