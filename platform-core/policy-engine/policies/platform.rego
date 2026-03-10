package mcp.platform

default allow = false

allow {
	input.action == "scale_up"
	input.parameters.replicas <= 10
}

allow {
	input.action == "restart_pod"
}

allow {
	input.action == "rollback"
	input.agent == "deployment-agent"
}

deny[msg] {
	input.action == "terminate"
	not input.parameters.approved
	msg := "termination requires explicit approval"
}

deny[msg] {
	input.action == "scale_up"
	input.parameters.replicas > 10
	msg := sprintf("cannot scale beyond 10 replicas, requested %d", [input.parameters.replicas])
}

deny[msg] {
	input.action == "delete"
	input.parameters.resource_type == "production"
	msg := "cannot delete production resources without approval"
}
