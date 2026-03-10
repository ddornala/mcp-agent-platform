package mcp.cost

default allow = false

# Allow scaling within budget limits.
allow {
	input.action == "scale_up"
	input.parameters.estimated_cost_per_hour <= 100
}

# Allow instance type changes to smaller or equal sizes.
allow {
	input.action == "resize_instance"
	input.parameters.direction == "down"
}

# Allow enabling cost optimization features.
allow {
	input.action == "enable_spot_instances"
}

allow {
	input.action == "enable_autoscaling"
}

# Deny provisioning expensive instance types without approval.
deny[msg] {
	input.action == "provision_instance"
	input.parameters.instance_type == "gpu"
	not input.parameters.budget_approved
	msg := "GPU instance provisioning requires budget approval"
}

# Deny actions that exceed the hourly cost threshold.
deny[msg] {
	input.action == "scale_up"
	input.parameters.estimated_cost_per_hour > 100
	msg := sprintf("estimated hourly cost $%v exceeds $100 threshold", [input.parameters.estimated_cost_per_hour])
}

# Deny creating resources without cost tags.
deny[msg] {
	input.action == "create_resource"
	not input.parameters.cost_center
	msg := "all resources must have a cost_center tag"
}
