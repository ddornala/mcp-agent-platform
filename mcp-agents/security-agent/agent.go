package security

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	agent "github.com/mcp-platform/platform-core/agent-framework"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

// SecurityRule defines a single security compliance check.
type SecurityRule struct {
	ID          string
	Name        string
	Category    string // network, encryption, access, container, secrets
	Severity    string // critical, high, medium, low
	Description string
	CheckField  string // field in event payload to inspect
	CheckFunc   func(payload map[string]interface{}) bool
}

// Violation represents a detected security policy violation.
type Violation struct {
	ID          string
	RuleID      string
	RuleName    string
	ResourceID  string
	Provider    string
	Region      string
	Category    string
	Severity    string
	Description string
	Evidence    string
	Timestamp   time.Time
}

// SecurityRemediation holds a planned security remediation action.
type SecurityRemediation struct {
	ID               string
	ViolationID      string
	ResourceID       string
	Action           string // close_port, enable_encryption, rotate_credential, apply_network_policy, restrict_access, remove_privilege
	Description      string
	RequiresApproval bool
	Priority         int
	Timestamp        time.Time
}

// ViolationRecord tracks historical violations for pattern analysis.
type ViolationRecord struct {
	RuleID     string
	Count      int
	LastSeen   time.Time
	Resources  map[string]int
}

// SecurityAgent monitors cloud infrastructure for security policy violations
// and generates remediation actions.
type SecurityAgent struct {
	agent.BaseAgent

	bus    eventbus.EventBus
	logger *slog.Logger

	mu              sync.RWMutex
	rules           []SecurityRule
	events          []eventbus.Event
	violations      []Violation
	remediations    []SecurityRemediation
	violationHistory map[string]*ViolationRecord
	postureScore    float64
}

// NewSecurityAgent creates a new security monitoring agent with default security rules.
func NewSecurityAgent(bus eventbus.EventBus, logger *slog.Logger) *SecurityAgent {
	if logger == nil {
		logger = slog.Default()
	}

	sa := &SecurityAgent{
		BaseAgent: agent.BaseAgent{
			AgentID:   "security-agent-" + uuid.New().String()[:8],
			AgentType: "security",
		},
		bus:              bus,
		logger:           logger,
		violationHistory: make(map[string]*ViolationRecord),
		postureScore:     100.0,
	}

	sa.rules = sa.defaultRules()

	return sa
}

// defaultRules returns the built-in set of security compliance checks.
func (sa *SecurityAgent) defaultRules() []SecurityRule {
	return []SecurityRule{
		{
			ID:          "SEC-001",
			Name:        "Public S3 Bucket",
			Category:    "access",
			Severity:    "critical",
			Description: "S3 bucket has public access enabled",
			CheckField:  "public_access",
			CheckFunc: func(payload map[string]interface{}) bool {
				if v, ok := payload["public_access"].(bool); ok {
					return v
				}
				if v, ok := payload["acl"].(string); ok {
					return v == "public-read" || v == "public-read-write"
				}
				return false
			},
		},
		{
			ID:          "SEC-002",
			Name:        "Open Security Group",
			Category:    "network",
			Severity:    "critical",
			Description: "Security group allows unrestricted inbound access (0.0.0.0/0)",
			CheckField:  "cidr",
			CheckFunc: func(payload map[string]interface{}) bool {
				if cidr, ok := payload["cidr"].(string); ok {
					return cidr == "0.0.0.0/0" || cidr == "::/0"
				}
				if rules, ok := payload["inbound_rules"].([]interface{}); ok {
					for _, r := range rules {
						if rule, ok := r.(map[string]interface{}); ok {
							if cidr, ok := rule["cidr"].(string); ok {
								if cidr == "0.0.0.0/0" || cidr == "::/0" {
									return true
								}
							}
						}
					}
				}
				return false
			},
		},
		{
			ID:          "SEC-003",
			Name:        "Missing Encryption",
			Category:    "encryption",
			Severity:    "high",
			Description: "Resource does not have encryption at rest enabled",
			CheckField:  "encryption_enabled",
			CheckFunc: func(payload map[string]interface{}) bool {
				if v, ok := payload["encryption_enabled"].(bool); ok {
					return !v
				}
				if v, ok := payload["encrypted"].(bool); ok {
					return !v
				}
				return false
			},
		},
		{
			ID:          "SEC-004",
			Name:        "Privileged Container",
			Category:    "container",
			Severity:    "critical",
			Description: "Container running in privileged mode",
			CheckField:  "privileged",
			CheckFunc: func(payload map[string]interface{}) bool {
				if v, ok := payload["privileged"].(bool); ok {
					return v
				}
				if secCtx, ok := payload["security_context"].(map[string]interface{}); ok {
					if v, ok := secCtx["privileged"].(bool); ok {
						return v
					}
				}
				return false
			},
		},
		{
			ID:          "SEC-005",
			Name:        "Missing RBAC",
			Category:    "access",
			Severity:    "high",
			Description: "Resource or namespace lacks RBAC configuration",
			CheckField:  "rbac_enabled",
			CheckFunc: func(payload map[string]interface{}) bool {
				if v, ok := payload["rbac_enabled"].(bool); ok {
					return !v
				}
				if v, ok := payload["auth_mode"].(string); ok {
					return v == "none" || v == ""
				}
				return false
			},
		},
		{
			ID:          "SEC-006",
			Name:        "Exposed Secrets in Logs",
			Category:    "secrets",
			Severity:    "critical",
			Description: "Potential secrets or credentials detected in log output",
			CheckField:  "log_content",
			CheckFunc: func(payload map[string]interface{}) bool {
				content, ok := payload["log_content"].(string)
				if !ok {
					if msg, ok := payload["message"].(string); ok {
						content = msg
					} else {
						return false
					}
				}
				lower := strings.ToLower(content)
				secretPatterns := []string{
					"password=", "passwd=", "secret=", "api_key=", "apikey=",
					"access_key=", "private_key", "bearer ", "token=",
					"aws_secret", "aws_access_key",
				}
				for _, pattern := range secretPatterns {
					if strings.Contains(lower, pattern) {
						return true
					}
				}
				return false
			},
		},
	}
}

// Observe subscribes to telemetry.security.* and telemetry.logs.* events.
func (sa *SecurityAgent) Observe(ctx context.Context) error {
	sa.logger.Info("starting observation phase", "agent", sa.AgentID, "rule_count", len(sa.rules))

	handler := func(evt eventbus.Event) error {
		sa.mu.Lock()
		// Keep a bounded buffer of recent events for analysis.
		if len(sa.events) > 10000 {
			sa.events = sa.events[len(sa.events)-5000:]
		}
		sa.events = append(sa.events, evt)
		sa.mu.Unlock()

		sa.logger.Debug("security event received",
			"type", evt.Type,
			"resource", evt.ResourceID,
			"provider", evt.Provider,
		)
		return nil
	}

	if err := sa.bus.Subscribe(ctx, "telemetry.security.*", handler); err != nil {
		return fmt.Errorf("failed to subscribe to security events: %w", err)
	}

	if err := sa.bus.Subscribe(ctx, "telemetry.logs.*", handler); err != nil {
		return fmt.Errorf("failed to subscribe to log events: %w", err)
	}

	sa.logger.Info("observation phase active",
		"topics", []string{"telemetry.security.*", "telemetry.logs.*"},
	)
	return nil
}

// Analyze checks collected events against all security rules and generates violations.
func (sa *SecurityAgent) Analyze(ctx context.Context) error {
	sa.logger.Info("starting analysis phase", "agent", sa.AgentID)

	sa.mu.Lock()
	defer sa.mu.Unlock()

	// Take a snapshot of events and clear the buffer.
	events := make([]eventbus.Event, len(sa.events))
	copy(events, sa.events)
	sa.events = sa.events[:0]

	sa.violations = sa.violations[:0]

	for _, evt := range events {
		for _, rule := range sa.rules {
			if rule.CheckFunc(evt.Payload) {
				violation := Violation{
					ID:          uuid.New().String(),
					RuleID:      rule.ID,
					RuleName:    rule.Name,
					ResourceID:  evt.ResourceID,
					Provider:    evt.Provider,
					Region:      evt.Region,
					Category:    rule.Category,
					Severity:    rule.Severity,
					Description: rule.Description,
					Evidence:    fmt.Sprintf("Rule %s triggered on event %s for resource %s", rule.ID, evt.Type, evt.ResourceID),
					Timestamp:   time.Now(),
				}

				sa.violations = append(sa.violations, violation)
				sa.logger.Warn("security violation detected",
					"rule", rule.ID,
					"name", rule.Name,
					"resource", evt.ResourceID,
					"severity", rule.Severity,
					"category", rule.Category,
				)
			}
		}
	}

	sa.logger.Info("analysis complete",
		"events_processed", len(events),
		"violations_found", len(sa.violations),
	)
	return nil
}

// Plan generates remediation actions for each detected violation.
func (sa *SecurityAgent) Plan(ctx context.Context) error {
	sa.logger.Info("starting planning phase", "agent", sa.AgentID, "violation_count", len(sa.violations))

	sa.mu.Lock()
	defer sa.mu.Unlock()

	sa.remediations = sa.remediations[:0]

	for _, v := range sa.violations {
		var action, description string
		priority := 2

		switch v.Category {
		case "network":
			action = "close_port"
			description = fmt.Sprintf("Close unrestricted network access on %s: %s", v.ResourceID, v.Description)
			priority = 0

		case "encryption":
			action = "enable_encryption"
			description = fmt.Sprintf("Enable encryption at rest for %s", v.ResourceID)
			priority = 1

		case "access":
			if strings.Contains(v.RuleName, "S3") || strings.Contains(v.RuleName, "Bucket") {
				action = "restrict_access"
				description = fmt.Sprintf("Remove public access from %s", v.ResourceID)
				priority = 0
			} else {
				action = "apply_network_policy"
				description = fmt.Sprintf("Configure RBAC for %s", v.ResourceID)
				priority = 1
			}

		case "container":
			action = "remove_privilege"
			description = fmt.Sprintf("Remove privileged mode from container %s", v.ResourceID)
			priority = 0

		case "secrets":
			action = "rotate_credential"
			description = fmt.Sprintf("Rotate exposed credentials detected in logs for %s and enable log redaction", v.ResourceID)
			priority = 0

		default:
			action = "investigate"
			description = fmt.Sprintf("Investigate security issue on %s: %s", v.ResourceID, v.Description)
			priority = 2
		}

		// Map severity to priority override for critical issues.
		if v.Severity == "critical" && priority > 0 {
			priority = 0
		}

		remediation := SecurityRemediation{
			ID:               uuid.New().String(),
			ViolationID:      v.ID,
			ResourceID:       v.ResourceID,
			Action:           action,
			Description:      description,
			RequiresApproval: true, // All security actions require approval.
			Priority:         priority,
			Timestamp:        time.Now(),
		}

		sa.remediations = append(sa.remediations, remediation)
		sa.logger.Info("remediation plan created",
			"plan_id", remediation.ID,
			"resource", remediation.ResourceID,
			"action", remediation.Action,
			"requires_approval", remediation.RequiresApproval,
			"priority", remediation.Priority,
		)
	}

	sa.logger.Info("planning complete", "remediation_count", len(sa.remediations))
	return nil
}

// Act publishes security remediation actions to the agent.action.security topic.
// All security actions have RequiresApproval set to true.
func (sa *SecurityAgent) Act(ctx context.Context) error {
	sa.logger.Info("starting action phase", "agent", sa.AgentID, "remediation_count", len(sa.remediations))

	sa.mu.RLock()
	remediations := make([]SecurityRemediation, len(sa.remediations))
	copy(remediations, sa.remediations)
	sa.mu.RUnlock()

	for _, rem := range remediations {
		evt := eventbus.Event{
			ID:         uuid.New().String(),
			Type:       "agent.action.security",
			Source:     sa.AgentID,
			ResourceID: rem.ResourceID,
			Timestamp:  time.Now(),
			Payload: map[string]interface{}{
				"remediation_id":    rem.ID,
				"violation_id":      rem.ViolationID,
				"action":            rem.Action,
				"description":       rem.Description,
				"requires_approval": rem.RequiresApproval,
				"priority":          rem.Priority,
			},
		}

		if err := sa.bus.Publish(ctx, "agent.action.security", evt); err != nil {
			sa.logger.Error("failed to publish security remediation",
				"remediation_id", rem.ID,
				"error", err,
			)
			continue
		}

		sa.logger.Info("security remediation published",
			"remediation_id", rem.ID,
			"action", rem.Action,
			"resource", rem.ResourceID,
			"requires_approval", rem.RequiresApproval,
		)
	}

	return nil
}

// Learn tracks violation patterns and updates the overall security posture score.
func (sa *SecurityAgent) Learn(ctx context.Context) error {
	sa.logger.Info("starting learning phase", "agent", sa.AgentID)

	sa.mu.Lock()
	defer sa.mu.Unlock()

	// Update violation history with current violations.
	for _, v := range sa.violations {
		record, exists := sa.violationHistory[v.RuleID]
		if !exists {
			record = &ViolationRecord{
				RuleID:    v.RuleID,
				Resources: make(map[string]int),
			}
			sa.violationHistory[v.RuleID] = record
		}
		record.Count++
		record.LastSeen = v.Timestamp
		record.Resources[v.ResourceID]++
	}

	// Calculate security posture score based on violation history.
	// Start at 100 and deduct points based on severity and recurrence.
	score := 100.0
	for ruleID, record := range sa.violationHistory {
		var severity string
		for _, r := range sa.rules {
			if r.ID == ruleID {
				severity = r.Severity
				break
			}
		}

		var deduction float64
		switch severity {
		case "critical":
			deduction = 10.0
		case "high":
			deduction = 5.0
		case "medium":
			deduction = 2.0
		case "low":
			deduction = 1.0
		default:
			deduction = 1.0
		}

		// Scale deduction by the number of affected resources.
		deduction *= float64(len(record.Resources))

		// Apply recency weighting: recent violations have more impact.
		if time.Since(record.LastSeen) < time.Hour {
			deduction *= 1.5
		} else if time.Since(record.LastSeen) > 24*time.Hour {
			deduction *= 0.5
		}

		score -= deduction
	}

	if score < 0 {
		score = 0
	}

	previousScore := sa.postureScore
	sa.postureScore = score

	sa.logger.Info("learning phase complete",
		"posture_score", fmt.Sprintf("%.1f", score),
		"previous_score", fmt.Sprintf("%.1f", previousScore),
		"tracked_rules", len(sa.violationHistory),
		"total_violations_tracked", sa.totalViolations(),
	)

	return nil
}

// totalViolations returns the total count of historically tracked violations.
func (sa *SecurityAgent) totalViolations() int {
	total := 0
	for _, record := range sa.violationHistory {
		total += record.Count
	}
	return total
}

// PostureScore returns the current security posture score (0-100).
func (sa *SecurityAgent) PostureScore() float64 {
	sa.mu.RLock()
	defer sa.mu.RUnlock()
	return sa.postureScore
}
