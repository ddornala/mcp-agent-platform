module github.com/mcp-platform/mcp-agents/deployment-agent

go 1.22.0

require (
	github.com/google/uuid v1.6.0
	github.com/mcp-platform/platform-core/agent-framework v0.0.0
	github.com/mcp-platform/platform-core/event-bus v0.0.0
	github.com/mcp-platform/cloud-adapters/common v0.0.0
)

replace (
	github.com/mcp-platform/platform-core/agent-framework => ../../platform-core/agent-framework
	github.com/mcp-platform/platform-core/event-bus => ../../platform-core/event-bus
	github.com/mcp-platform/cloud-adapters/common => ../../cloud-adapters/common
)
