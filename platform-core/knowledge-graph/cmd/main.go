package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	knowledgegraph "github.com/mcp-platform/platform-core/knowledge-graph"
)

func main() {
	addr := os.Getenv("KNOWLEDGE_GRAPH_ADDR")
	if addr == "" {
		addr = ":8084"
	}

	log.Println("knowledge-graph: starting up")

	// Create the in-memory knowledge graph.
	graph := knowledgegraph.NewKnowledgeGraph()

	// Optionally seed with sample data for development.
	if os.Getenv("KNOWLEDGE_GRAPH_SEED") == "true" {
		seedGraph(graph)
		log.Println("knowledge-graph: seeded with sample data")
	}

	// Create and start the REST API server.
	api := knowledgegraph.NewGraphAPI(graph, addr)

	// Handle graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := api.ListenAndServe(); err != nil {
			log.Printf("knowledge-graph: server stopped: %v", err)
		}
	}()

	log.Printf("knowledge-graph: server running on %s", addr)
	<-ctx.Done()

	log.Println("knowledge-graph: shutting down")
	if err := api.Shutdown(); err != nil {
		log.Printf("knowledge-graph: shutdown error: %v", err)
	}
	log.Println("knowledge-graph: stopped")
}

// seedGraph populates the graph with sample nodes and edges for development
// and testing purposes.
func seedGraph(graph *knowledgegraph.KnowledgeGraph) {
	// Azure resources.
	graph.AddNode(knowledgegraph.Node{
		ID:       "azure-rg-1",
		Type:     "resource_group",
		Name:     "rg-production",
		Provider: "azure",
		Properties: map[string]interface{}{
			"region":       "eastus",
			"subscription": "prod-sub-001",
		},
	})
	graph.AddNode(knowledgegraph.Node{
		ID:       "azure-vm-1",
		Type:     "vm",
		Name:     "web-server-01",
		Provider: "azure",
		Properties: map[string]interface{}{
			"size":   "Standard_D4s_v3",
			"os":     "Ubuntu 22.04",
			"region": "eastus",
		},
	})
	graph.AddNode(knowledgegraph.Node{
		ID:       "azure-db-1",
		Type:     "database",
		Name:     "postgres-primary",
		Provider: "azure",
		Properties: map[string]interface{}{
			"engine":  "PostgreSQL",
			"version": "15",
			"region":  "eastus",
		},
	})

	// AWS resources.
	graph.AddNode(knowledgegraph.Node{
		ID:       "aws-vpc-1",
		Type:     "vpc",
		Name:     "prod-vpc",
		Provider: "aws",
		Properties: map[string]interface{}{
			"cidr":   "10.0.0.0/16",
			"region": "us-east-1",
		},
	})
	graph.AddNode(knowledgegraph.Node{
		ID:       "aws-eks-1",
		Type:     "kubernetes_cluster",
		Name:     "prod-eks-cluster",
		Provider: "aws",
		Properties: map[string]interface{}{
			"version":    "1.28",
			"node_count": 5,
			"region":     "us-east-1",
		},
	})

	// GCP resources.
	graph.AddNode(knowledgegraph.Node{
		ID:       "gcp-gke-1",
		Type:     "kubernetes_cluster",
		Name:     "prod-gke-cluster",
		Provider: "gcp",
		Properties: map[string]interface{}{
			"version":    "1.28",
			"node_count": 3,
			"zone":       "us-central1-a",
		},
	})

	// Relationships.
	graph.AddEdge(knowledgegraph.Edge{
		ID:           "edge-rg-vm",
		FromID:       "azure-rg-1",
		ToID:         "azure-vm-1",
		Relationship: knowledgegraph.RelContains,
	})
	graph.AddEdge(knowledgegraph.Edge{
		ID:           "edge-rg-db",
		FromID:       "azure-rg-1",
		ToID:         "azure-db-1",
		Relationship: knowledgegraph.RelContains,
	})
	graph.AddEdge(knowledgegraph.Edge{
		ID:           "edge-vm-db",
		FromID:       "azure-vm-1",
		ToID:         "azure-db-1",
		Relationship: knowledgegraph.RelDependsOn,
	})
	graph.AddEdge(knowledgegraph.Edge{
		ID:           "edge-vpc-eks",
		FromID:       "aws-vpc-1",
		ToID:         "aws-eks-1",
		Relationship: knowledgegraph.RelContains,
	})
	graph.AddEdge(knowledgegraph.Edge{
		ID:           "edge-eks-gke",
		FromID:       "aws-eks-1",
		ToID:         "gcp-gke-1",
		Relationship: knowledgegraph.RelConnectsTo,
		Properties: map[string]interface{}{
			"type": "cross-cloud-mesh",
		},
	})
}
