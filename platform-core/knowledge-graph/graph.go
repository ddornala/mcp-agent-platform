package knowledgegraph

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Relationship constants define the types of edges in the knowledge graph.
const (
	RelContains   = "contains"
	RelConnectsTo = "connects_to"
	RelDependsOn  = "depends_on"
	RelRoutesTo   = "routes_to"
)

// Node represents a vertex in the knowledge graph, typically a cloud resource
// or infrastructure component.
type Node struct {
	ID         string                 `json:"id"`
	Type       string                 `json:"type"`
	Name       string                 `json:"name"`
	Properties map[string]interface{} `json:"properties,omitempty"`
	Provider   string                 `json:"provider,omitempty"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

// Edge represents a directed relationship between two nodes in the graph.
type Edge struct {
	ID           string                 `json:"id"`
	FromID       string                 `json:"from_id"`
	ToID         string                 `json:"to_id"`
	Relationship string                 `json:"relationship"`
	Properties   map[string]interface{} `json:"properties,omitempty"`
}

// GraphStats provides summary statistics about the knowledge graph.
type GraphStats struct {
	NodeCount int            `json:"node_count"`
	EdgeCount int            `json:"edge_count"`
	Types     map[string]int `json:"types"`
}

// KnowledgeGraph is a thread-safe in-memory graph of infrastructure nodes
// and their relationships.
type KnowledgeGraph struct {
	mu    sync.RWMutex
	nodes map[string]Node
	edges map[string]Edge
}

// NewKnowledgeGraph creates a new empty knowledge graph.
func NewKnowledgeGraph() *KnowledgeGraph {
	return &KnowledgeGraph{
		nodes: make(map[string]Node),
		edges: make(map[string]Edge),
	}
}

// AddNode inserts a new node into the graph. If the node ID is empty, a new
// UUID is generated. Returns an error if a node with the same ID already exists.
func (g *KnowledgeGraph) AddNode(node Node) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if node.ID == "" {
		node.ID = uuid.New().String()
	}
	if _, exists := g.nodes[node.ID]; exists {
		return fmt.Errorf("node already exists: %s", node.ID)
	}
	if node.Properties == nil {
		node.Properties = make(map[string]interface{})
	}
	if node.UpdatedAt.IsZero() {
		node.UpdatedAt = time.Now().UTC()
	}

	g.nodes[node.ID] = node
	return nil
}

// UpdateNode merges the provided properties into an existing node.
// Returns an error if the node does not exist.
func (g *KnowledgeGraph) UpdateNode(id string, props map[string]interface{}) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	node, exists := g.nodes[id]
	if !exists {
		return fmt.Errorf("node not found: %s", id)
	}
	if node.Properties == nil {
		node.Properties = make(map[string]interface{})
	}
	for k, v := range props {
		node.Properties[k] = v
	}
	node.UpdatedAt = time.Now().UTC()
	g.nodes[id] = node
	return nil
}

// RemoveNode deletes a node and all edges connected to it (in either direction).
// Returns an error if the node does not exist.
func (g *KnowledgeGraph) RemoveNode(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, exists := g.nodes[id]; !exists {
		return fmt.Errorf("node not found: %s", id)
	}

	// Remove all edges connected to this node.
	for edgeID, edge := range g.edges {
		if edge.FromID == id || edge.ToID == id {
			delete(g.edges, edgeID)
		}
	}

	delete(g.nodes, id)
	return nil
}

// GetNode retrieves a node by its ID. The second return value indicates
// whether the node was found.
func (g *KnowledgeGraph) GetNode(id string) (Node, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	node, exists := g.nodes[id]
	return node, exists
}

// AddEdge inserts a new directed edge between two nodes. If the edge ID is
// empty, a new UUID is generated. Returns an error if either endpoint node
// does not exist or if an edge with the same ID already exists.
func (g *KnowledgeGraph) AddEdge(edge Edge) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if edge.ID == "" {
		edge.ID = uuid.New().String()
	}
	if _, exists := g.edges[edge.ID]; exists {
		return fmt.Errorf("edge already exists: %s", edge.ID)
	}
	if _, exists := g.nodes[edge.FromID]; !exists {
		return fmt.Errorf("source node not found: %s", edge.FromID)
	}
	if _, exists := g.nodes[edge.ToID]; !exists {
		return fmt.Errorf("target node not found: %s", edge.ToID)
	}
	if edge.Properties == nil {
		edge.Properties = make(map[string]interface{})
	}

	g.edges[edge.ID] = edge
	return nil
}

// RemoveEdge deletes an edge by its ID. Returns an error if the edge does not exist.
func (g *KnowledgeGraph) RemoveEdge(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, exists := g.edges[id]; !exists {
		return fmt.Errorf("edge not found: %s", id)
	}
	delete(g.edges, id)
	return nil
}

// GetNeighbors returns all nodes that are directly connected to the given node
// by any edge (in either direction).
func (g *KnowledgeGraph) GetNeighbors(nodeID string) []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	seen := make(map[string]bool)
	var neighbors []Node

	for _, edge := range g.edges {
		var neighborID string
		if edge.FromID == nodeID {
			neighborID = edge.ToID
		} else if edge.ToID == nodeID {
			neighborID = edge.FromID
		} else {
			continue
		}

		if !seen[neighborID] {
			seen[neighborID] = true
			if node, exists := g.nodes[neighborID]; exists {
				neighbors = append(neighbors, node)
			}
		}
	}

	return neighbors
}

// GetRelated returns all nodes connected to the given node by edges with the
// specified relationship type (outgoing direction only).
func (g *KnowledgeGraph) GetRelated(nodeID, relationship string) []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	seen := make(map[string]bool)
	var related []Node

	for _, edge := range g.edges {
		if edge.FromID == nodeID && edge.Relationship == relationship {
			if !seen[edge.ToID] {
				seen[edge.ToID] = true
				if node, exists := g.nodes[edge.ToID]; exists {
					related = append(related, node)
				}
			}
		}
	}

	return related
}

// FindByType returns all nodes of the specified type.
func (g *KnowledgeGraph) FindByType(nodeType string) []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	var results []Node
	for _, node := range g.nodes {
		if node.Type == nodeType {
			results = append(results, node)
		}
	}
	return results
}

// FindByProvider returns all nodes belonging to the specified cloud provider.
func (g *KnowledgeGraph) FindByProvider(provider string) []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	var results []Node
	for _, node := range g.nodes {
		if node.Provider == provider {
			results = append(results, node)
		}
	}
	return results
}

// GetSubgraph performs a breadth-first traversal starting from rootID up to
// the given depth, returning all discovered nodes and edges.
func (g *KnowledgeGraph) GetSubgraph(rootID string, depth int) ([]Node, []Edge) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if _, exists := g.nodes[rootID]; !exists {
		return nil, nil
	}

	visitedNodes := make(map[string]bool)
	visitedEdges := make(map[string]bool)

	// BFS queue entries: (nodeID, current depth).
	type entry struct {
		id    string
		depth int
	}
	queue := []entry{{id: rootID, depth: 0}}
	visitedNodes[rootID] = true

	var resultNodes []Node
	var resultEdges []Edge

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		if node, exists := g.nodes[current.id]; exists {
			resultNodes = append(resultNodes, node)
		}

		if current.depth >= depth {
			continue
		}

		// Explore all edges connected to the current node.
		for _, edge := range g.edges {
			var neighborID string
			if edge.FromID == current.id {
				neighborID = edge.ToID
			} else if edge.ToID == current.id {
				neighborID = edge.FromID
			} else {
				continue
			}

			if !visitedEdges[edge.ID] {
				visitedEdges[edge.ID] = true
				resultEdges = append(resultEdges, edge)
			}

			if !visitedNodes[neighborID] {
				visitedNodes[neighborID] = true
				queue = append(queue, entry{id: neighborID, depth: current.depth + 1})
			}
		}
	}

	return resultNodes, resultEdges
}

// Stats returns summary statistics about the graph including node count,
// edge count, and a breakdown of node counts by type.
func (g *KnowledgeGraph) Stats() GraphStats {
	g.mu.RLock()
	defer g.mu.RUnlock()

	types := make(map[string]int)
	for _, node := range g.nodes {
		types[node.Type]++
	}

	return GraphStats{
		NodeCount: len(g.nodes),
		EdgeCount: len(g.edges),
		Types:     types,
	}
}
