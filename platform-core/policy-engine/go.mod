module github.com/mcp-platform/platform-core/policy-engine

go 1.22

require (
	github.com/google/uuid v1.6.0
	github.com/mcp-platform/platform-core/event-bus v0.0.0
	github.com/open-policy-agent/opa v1.0.0
)

replace github.com/mcp-platform/platform-core/event-bus => ../event-bus
