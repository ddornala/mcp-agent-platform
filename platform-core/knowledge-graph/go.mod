module github.com/mcp-platform/platform-core/knowledge-graph

go 1.22

require (
	github.com/google/uuid v1.6.0
	github.com/mcp-platform/platform-core/event-bus v0.0.0
)

replace github.com/mcp-platform/platform-core/event-bus => ../event-bus
