package mcp.security

default allow = false

allow {
	input.action == "enable_encryption"
}

allow {
	input.action == "apply_network_policy"
}

deny[msg] {
	input.action == "open_port"
	input.parameters.port < 1024
	msg := sprintf("cannot open privileged port %d", [input.parameters.port])
}

deny[msg] {
	input.action == "disable_firewall"
	msg := "firewall cannot be disabled"
}
