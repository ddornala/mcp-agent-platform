# ==============================================================================
# MCP Agent Platform - AWS Outputs
# ==============================================================================

output "cluster_id" {
  description = "The ID of the EKS cluster"
  value       = aws_eks_cluster.mcp.id
}

output "cluster_endpoint" {
  description = "The endpoint for the EKS cluster API server"
  value       = aws_eks_cluster.mcp.endpoint
}

output "cluster_certificate_authority" {
  description = "The certificate authority data for the EKS cluster"
  value       = aws_eks_cluster.mcp.certificate_authority[0].data
  sensitive   = true
}

output "ecr_urls" {
  description = "Map of ECR repository names to their URLs"
  value = {
    for name, repo in aws_ecr_repository.mcp_services :
    name => repo.repository_url
  }
}

output "vpc_id" {
  description = "The ID of the VPC"
  value       = aws_vpc.mcp.id
}

output "private_subnet_ids" {
  description = "List of private subnet IDs"
  value       = aws_subnet.private[*].id
}

output "public_subnet_ids" {
  description = "List of public subnet IDs"
  value       = aws_subnet.public[*].id
}

output "node_role_arn" {
  description = "The ARN of the EKS node group IAM role"
  value       = aws_iam_role.eks_nodes.arn
}

output "cloudwatch_log_group_name" {
  description = "The name of the CloudWatch log group"
  value       = aws_cloudwatch_log_group.mcp.name
}
