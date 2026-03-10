package knowledgegraph

import (
	"testing"
	"time"
)

func TestAddAndGetNode(t *testing.T) {
	g := NewKnowledgeGraph()

	node := Node{
		ID:       "node-1",
		Type:     "vm",
		Name:     "web-server-1",
		Provider: "azure",
		Properties: map[string]interface{}{
			"region": "eastus",
			"size":   "Standard_D2s_v3",
		},
	}

	if err := g.AddNode(node); err != nil {
		t.Fatalf("AddNode failed: %v", err)
	}

	got, found := g.GetNode("node-1")
	if !found {
		t.Fatal("GetNode returned not found for existing node")
	}
	if got.ID != "node-1" {
		t.Errorf("expected ID node-1, got %s", got.ID)
	}
	if got.Name != "web-server-1" {
		t.Errorf("expected Name web-server-1, got %s", got.Name)
	}
	if got.Provider != "azure" {
		t.Errorf("expected Provider azure, got %s", got.Provider)
	}
	if got.UpdatedAt.IsZero() {
		t.Error("expected UpdatedAt to be set")
	}
}

func TestAddNodeAutoID(t *testing.T) {
	g := NewKnowledgeGraph()

	node := Node{
		Type: "container",
		Name: "api-service",
	}

	if err := g.AddNode(node); err != nil {
		t.Fatalf("AddNode with auto ID failed: %v", err)
	}

	stats := g.Stats()
	if stats.NodeCount != 1 {
		t.Errorf("expected 1 node, got %d", stats.NodeCount)
	}
}

func TestAddNodeDuplicate(t *testing.T) {
	g := NewKnowledgeGraph()

	node := Node{ID: "dup-1", Type: "vm", Name: "server"}
	if err := g.AddNode(node); err != nil {
		t.Fatalf("first AddNode failed: %v", err)
	}

	err := g.AddNode(node)
	if err == nil {
		t.Fatal("expected error when adding duplicate node")
	}
}

func TestUpdateNode(t *testing.T) {
	g := NewKnowledgeGraph()

	node := Node{
		ID:   "upd-1",
		Type: "vm",
		Name: "server",
		Properties: map[string]interface{}{
			"cpu": 2,
		},
	}
	if err := g.AddNode(node); err != nil {
		t.Fatalf("AddNode failed: %v", err)
	}

	before, _ := g.GetNode("upd-1")
	time.Sleep(time.Millisecond)

	err := g.UpdateNode("upd-1", map[string]interface{}{
		"cpu":    4,
		"memory": "8GB",
	})
	if err != nil {
		t.Fatalf("UpdateNode failed: %v", err)
	}

	after, _ := g.GetNode("upd-1")
	if after.Properties["cpu"] != 4 {
		t.Errorf("expected cpu=4, got %v", after.Properties["cpu"])
	}
	if after.Properties["memory"] != "8GB" {
		t.Errorf("expected memory=8GB, got %v", after.Properties["memory"])
	}
	if !after.UpdatedAt.After(before.UpdatedAt) {
		t.Error("expected UpdatedAt to be updated")
	}
}

func TestUpdateNodeNotFound(t *testing.T) {
	g := NewKnowledgeGraph()

	err := g.UpdateNode("nonexistent", map[string]interface{}{"key": "value"})
	if err == nil {
		t.Fatal("expected error updating nonexistent node")
	}
}

func TestRemoveNode(t *testing.T) {
	g := NewKnowledgeGraph()

	g.AddNode(Node{ID: "rm-1", Type: "vm", Name: "server-1"})
	g.AddNode(Node{ID: "rm-2", Type: "vm", Name: "server-2"})
	g.AddEdge(Edge{ID: "edge-1", FromID: "rm-1", ToID: "rm-2", Relationship: RelConnectsTo})

	if err := g.RemoveNode("rm-1"); err != nil {
		t.Fatalf("RemoveNode failed: %v", err)
	}

	_, found := g.GetNode("rm-1")
	if found {
		t.Error("expected node to be removed")
	}

	// Edge should also be removed.
	stats := g.Stats()
	if stats.EdgeCount != 0 {
		t.Errorf("expected 0 edges after removing connected node, got %d", stats.EdgeCount)
	}
}

func TestRemoveNodeNotFound(t *testing.T) {
	g := NewKnowledgeGraph()

	err := g.RemoveNode("nonexistent")
	if err == nil {
		t.Fatal("expected error removing nonexistent node")
	}
}

func TestAddAndRemoveEdge(t *testing.T) {
	g := NewKnowledgeGraph()

	g.AddNode(Node{ID: "e-1", Type: "vm", Name: "server-1"})
	g.AddNode(Node{ID: "e-2", Type: "db", Name: "database-1"})

	edge := Edge{
		ID:           "edge-1",
		FromID:       "e-1",
		ToID:         "e-2",
		Relationship: RelDependsOn,
		Properties: map[string]interface{}{
			"port": 5432,
		},
	}

	if err := g.AddEdge(edge); err != nil {
		t.Fatalf("AddEdge failed: %v", err)
	}

	stats := g.Stats()
	if stats.EdgeCount != 1 {
		t.Errorf("expected 1 edge, got %d", stats.EdgeCount)
	}

	if err := g.RemoveEdge("edge-1"); err != nil {
		t.Fatalf("RemoveEdge failed: %v", err)
	}

	stats = g.Stats()
	if stats.EdgeCount != 0 {
		t.Errorf("expected 0 edges after removal, got %d", stats.EdgeCount)
	}
}

func TestAddEdgeMissingNode(t *testing.T) {
	g := NewKnowledgeGraph()
	g.AddNode(Node{ID: "exists", Type: "vm", Name: "server"})

	err := g.AddEdge(Edge{ID: "bad-1", FromID: "exists", ToID: "missing", Relationship: RelConnectsTo})
	if err == nil {
		t.Fatal("expected error when target node is missing")
	}

	err = g.AddEdge(Edge{ID: "bad-2", FromID: "missing", ToID: "exists", Relationship: RelConnectsTo})
	if err == nil {
		t.Fatal("expected error when source node is missing")
	}
}

func TestRemoveEdgeNotFound(t *testing.T) {
	g := NewKnowledgeGraph()

	err := g.RemoveEdge("nonexistent")
	if err == nil {
		t.Fatal("expected error removing nonexistent edge")
	}
}

func TestGetNeighbors(t *testing.T) {
	g := NewKnowledgeGraph()

	g.AddNode(Node{ID: "center", Type: "lb", Name: "load-balancer"})
	g.AddNode(Node{ID: "n1", Type: "vm", Name: "backend-1"})
	g.AddNode(Node{ID: "n2", Type: "vm", Name: "backend-2"})
	g.AddNode(Node{ID: "n3", Type: "db", Name: "database"})
	g.AddNode(Node{ID: "isolated", Type: "vm", Name: "isolated-server"})

	g.AddEdge(Edge{ID: "e1", FromID: "center", ToID: "n1", Relationship: RelRoutesTo})
	g.AddEdge(Edge{ID: "e2", FromID: "center", ToID: "n2", Relationship: RelRoutesTo})
	g.AddEdge(Edge{ID: "e3", FromID: "n1", ToID: "n3", Relationship: RelDependsOn})

	neighbors := g.GetNeighbors("center")
	if len(neighbors) != 2 {
		t.Errorf("expected 2 neighbors for center, got %d", len(neighbors))
	}

	// n1 should have center and n3 as neighbors.
	neighborsN1 := g.GetNeighbors("n1")
	if len(neighborsN1) != 2 {
		t.Errorf("expected 2 neighbors for n1, got %d", len(neighborsN1))
	}

	// isolated node should have no neighbors.
	neighborsIsolated := g.GetNeighbors("isolated")
	if len(neighborsIsolated) != 0 {
		t.Errorf("expected 0 neighbors for isolated, got %d", len(neighborsIsolated))
	}
}

func TestGetRelated(t *testing.T) {
	g := NewKnowledgeGraph()

	g.AddNode(Node{ID: "app", Type: "service", Name: "web-app"})
	g.AddNode(Node{ID: "db", Type: "database", Name: "postgres"})
	g.AddNode(Node{ID: "cache", Type: "cache", Name: "redis"})
	g.AddNode(Node{ID: "cdn", Type: "cdn", Name: "cloudfront"})

	g.AddEdge(Edge{ID: "e1", FromID: "app", ToID: "db", Relationship: RelDependsOn})
	g.AddEdge(Edge{ID: "e2", FromID: "app", ToID: "cache", Relationship: RelDependsOn})
	g.AddEdge(Edge{ID: "e3", FromID: "app", ToID: "cdn", Relationship: RelConnectsTo})

	dependsOn := g.GetRelated("app", RelDependsOn)
	if len(dependsOn) != 2 {
		t.Errorf("expected 2 depends_on relations, got %d", len(dependsOn))
	}

	connectsTo := g.GetRelated("app", RelConnectsTo)
	if len(connectsTo) != 1 {
		t.Errorf("expected 1 connects_to relation, got %d", len(connectsTo))
	}
}

func TestFindByType(t *testing.T) {
	g := NewKnowledgeGraph()

	g.AddNode(Node{ID: "vm1", Type: "vm", Name: "server-1"})
	g.AddNode(Node{ID: "vm2", Type: "vm", Name: "server-2"})
	g.AddNode(Node{ID: "db1", Type: "database", Name: "db-1"})

	vms := g.FindByType("vm")
	if len(vms) != 2 {
		t.Errorf("expected 2 VMs, got %d", len(vms))
	}

	dbs := g.FindByType("database")
	if len(dbs) != 1 {
		t.Errorf("expected 1 database, got %d", len(dbs))
	}

	none := g.FindByType("nonexistent")
	if len(none) != 0 {
		t.Errorf("expected 0 results for nonexistent type, got %d", len(none))
	}
}

func TestFindByProvider(t *testing.T) {
	g := NewKnowledgeGraph()

	g.AddNode(Node{ID: "az1", Type: "vm", Name: "azure-vm", Provider: "azure"})
	g.AddNode(Node{ID: "az2", Type: "db", Name: "azure-db", Provider: "azure"})
	g.AddNode(Node{ID: "aws1", Type: "vm", Name: "aws-vm", Provider: "aws"})

	azureNodes := g.FindByProvider("azure")
	if len(azureNodes) != 2 {
		t.Errorf("expected 2 azure nodes, got %d", len(azureNodes))
	}

	awsNodes := g.FindByProvider("aws")
	if len(awsNodes) != 1 {
		t.Errorf("expected 1 aws node, got %d", len(awsNodes))
	}
}

func TestGetSubgraph(t *testing.T) {
	g := NewKnowledgeGraph()

	// Build a chain: A -> B -> C -> D
	g.AddNode(Node{ID: "A", Type: "service", Name: "service-a"})
	g.AddNode(Node{ID: "B", Type: "service", Name: "service-b"})
	g.AddNode(Node{ID: "C", Type: "service", Name: "service-c"})
	g.AddNode(Node{ID: "D", Type: "service", Name: "service-d"})

	g.AddEdge(Edge{ID: "ab", FromID: "A", ToID: "B", Relationship: RelDependsOn})
	g.AddEdge(Edge{ID: "bc", FromID: "B", ToID: "C", Relationship: RelDependsOn})
	g.AddEdge(Edge{ID: "cd", FromID: "C", ToID: "D", Relationship: RelDependsOn})

	// Depth 0: just root.
	nodes, edges := g.GetSubgraph("A", 0)
	if len(nodes) != 1 {
		t.Errorf("depth=0: expected 1 node, got %d", len(nodes))
	}
	if len(edges) != 0 {
		t.Errorf("depth=0: expected 0 edges, got %d", len(edges))
	}

	// Depth 1: A and B.
	nodes, edges = g.GetSubgraph("A", 1)
	if len(nodes) != 2 {
		t.Errorf("depth=1: expected 2 nodes, got %d", len(nodes))
	}
	if len(edges) != 1 {
		t.Errorf("depth=1: expected 1 edge, got %d", len(edges))
	}

	// Depth 2: A, B, and C.
	nodes, edges = g.GetSubgraph("A", 2)
	if len(nodes) != 3 {
		t.Errorf("depth=2: expected 3 nodes, got %d", len(nodes))
	}
	if len(edges) != 2 {
		t.Errorf("depth=2: expected 2 edges, got %d", len(edges))
	}

	// Depth 10: all nodes.
	nodes, edges = g.GetSubgraph("A", 10)
	if len(nodes) != 4 {
		t.Errorf("depth=10: expected 4 nodes, got %d", len(nodes))
	}
	if len(edges) != 3 {
		t.Errorf("depth=10: expected 3 edges, got %d", len(edges))
	}
}

func TestGetSubgraphNonexistentRoot(t *testing.T) {
	g := NewKnowledgeGraph()

	nodes, edges := g.GetSubgraph("nonexistent", 5)
	if nodes != nil {
		t.Error("expected nil nodes for nonexistent root")
	}
	if edges != nil {
		t.Error("expected nil edges for nonexistent root")
	}
}

func TestStats(t *testing.T) {
	g := NewKnowledgeGraph()

	stats := g.Stats()
	if stats.NodeCount != 0 || stats.EdgeCount != 0 {
		t.Errorf("expected empty graph, got nodes=%d edges=%d", stats.NodeCount, stats.EdgeCount)
	}

	g.AddNode(Node{ID: "s1", Type: "vm", Name: "vm-1"})
	g.AddNode(Node{ID: "s2", Type: "vm", Name: "vm-2"})
	g.AddNode(Node{ID: "s3", Type: "db", Name: "db-1"})
	g.AddEdge(Edge{ID: "se1", FromID: "s1", ToID: "s2", Relationship: RelConnectsTo})
	g.AddEdge(Edge{ID: "se2", FromID: "s1", ToID: "s3", Relationship: RelDependsOn})

	stats = g.Stats()
	if stats.NodeCount != 3 {
		t.Errorf("expected 3 nodes, got %d", stats.NodeCount)
	}
	if stats.EdgeCount != 2 {
		t.Errorf("expected 2 edges, got %d", stats.EdgeCount)
	}
	if stats.Types["vm"] != 2 {
		t.Errorf("expected 2 vm types, got %d", stats.Types["vm"])
	}
	if stats.Types["db"] != 1 {
		t.Errorf("expected 1 db type, got %d", stats.Types["db"])
	}
}

func TestGetNodeNotFound(t *testing.T) {
	g := NewKnowledgeGraph()

	_, found := g.GetNode("nonexistent")
	if found {
		t.Error("expected not found for nonexistent node")
	}
}
