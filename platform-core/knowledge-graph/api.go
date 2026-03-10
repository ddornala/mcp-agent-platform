package knowledgegraph

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// GraphAPI exposes a REST API for interacting with the KnowledgeGraph.
type GraphAPI struct {
	graph  *KnowledgeGraph
	addr   string
	server *http.Server
}

// NewGraphAPI creates a new REST API server wrapping the given KnowledgeGraph.
func NewGraphAPI(graph *KnowledgeGraph, addr string) *GraphAPI {
	api := &GraphAPI{
		graph: graph,
		addr:  addr,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/graph/nodes", api.handleNodes)
	mux.HandleFunc("/api/v1/graph/nodes/", api.handleNodeByID)
	mux.HandleFunc("/api/v1/graph/edges", api.handleEdges)
	mux.HandleFunc("/api/v1/graph/stats", api.handleStats)
	mux.HandleFunc("/api/v1/graph/health", api.handleHealth)

	api.server = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return api
}

// ListenAndServe starts the HTTP server. It blocks until the server shuts down.
func (api *GraphAPI) ListenAndServe() error {
	log.Printf("knowledge-graph API listening on %s", api.addr)
	return api.server.ListenAndServe()
}

// Shutdown gracefully shuts down the HTTP server.
func (api *GraphAPI) Shutdown() error {
	return api.server.Close()
}

// writeJSON serializes v as JSON and writes it to the response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("error encoding JSON response: %v", err)
	}
}

// writeError writes a JSON error response.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// handleNodes dispatches GET (list/filter) and POST (create) for /api/v1/graph/nodes.
func (api *GraphAPI) handleNodes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		api.listNodes(w, r)
	case http.MethodPost:
		api.createNode(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// listNodes returns all nodes, optionally filtered by type or provider query parameters.
func (api *GraphAPI) listNodes(w http.ResponseWriter, r *http.Request) {
	nodeType := r.URL.Query().Get("type")
	provider := r.URL.Query().Get("provider")

	var nodes []Node
	if nodeType != "" {
		nodes = api.graph.FindByType(nodeType)
	} else if provider != "" {
		nodes = api.graph.FindByProvider(provider)
	} else {
		// Return all nodes.
		api.graph.mu.RLock()
		nodes = make([]Node, 0, len(api.graph.nodes))
		for _, n := range api.graph.nodes {
			nodes = append(nodes, n)
		}
		api.graph.mu.RUnlock()
	}

	if nodes == nil {
		nodes = []Node{}
	}
	writeJSON(w, http.StatusOK, nodes)
}

// createNode decodes a Node from the request body and adds it to the graph.
func (api *GraphAPI) createNode(w http.ResponseWriter, r *http.Request) {
	var node Node
	if err := json.NewDecoder(r.Body).Decode(&node); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request body: %v", err))
		return
	}

	if err := api.graph.AddNode(node); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, node)
}

// handleNodeByID dispatches requests for /api/v1/graph/nodes/{id} and sub-resources.
func (api *GraphAPI) handleNodeByID(w http.ResponseWriter, r *http.Request) {
	// Parse the path: /api/v1/graph/nodes/{id}[/neighbors|/subgraph]
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/graph/nodes/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "node ID is required")
		return
	}

	nodeID := parts[0]
	subResource := ""
	if len(parts) > 1 {
		subResource = parts[1]
	}

	switch subResource {
	case "neighbors":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		api.getNeighbors(w, r, nodeID)
	case "subgraph":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		api.getSubgraph(w, r, nodeID)
	case "":
		switch r.Method {
		case http.MethodGet:
			api.getNode(w, r, nodeID)
		case http.MethodDelete:
			api.deleteNode(w, r, nodeID)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

// getNode returns a single node by ID.
func (api *GraphAPI) getNode(w http.ResponseWriter, _ *http.Request, id string) {
	node, found := api.graph.GetNode(id)
	if !found {
		writeError(w, http.StatusNotFound, fmt.Sprintf("node not found: %s", id))
		return
	}
	writeJSON(w, http.StatusOK, node)
}

// deleteNode removes a node and its connected edges.
func (api *GraphAPI) deleteNode(w http.ResponseWriter, _ *http.Request, id string) {
	if err := api.graph.RemoveNode(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
}

// getNeighbors returns all nodes directly connected to the specified node.
func (api *GraphAPI) getNeighbors(w http.ResponseWriter, _ *http.Request, nodeID string) {
	if _, found := api.graph.GetNode(nodeID); !found {
		writeError(w, http.StatusNotFound, fmt.Sprintf("node not found: %s", nodeID))
		return
	}

	neighbors := api.graph.GetNeighbors(nodeID)
	if neighbors == nil {
		neighbors = []Node{}
	}
	writeJSON(w, http.StatusOK, neighbors)
}

// getSubgraph returns the subgraph rooted at the specified node up to the
// requested depth (default 1).
func (api *GraphAPI) getSubgraph(w http.ResponseWriter, r *http.Request, nodeID string) {
	if _, found := api.graph.GetNode(nodeID); !found {
		writeError(w, http.StatusNotFound, fmt.Sprintf("node not found: %s", nodeID))
		return
	}

	depth := 1
	if d := r.URL.Query().Get("depth"); d != "" {
		parsed, err := strconv.Atoi(d)
		if err != nil || parsed < 0 {
			writeError(w, http.StatusBadRequest, "depth must be a non-negative integer")
			return
		}
		depth = parsed
	}

	nodes, edges := api.graph.GetSubgraph(nodeID, depth)
	if nodes == nil {
		nodes = []Node{}
	}
	if edges == nil {
		edges = []Edge{}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"nodes": nodes,
		"edges": edges,
	})
}

// handleEdges dispatches GET (list) and POST (create) for /api/v1/graph/edges.
func (api *GraphAPI) handleEdges(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		api.listEdges(w, r)
	case http.MethodPost:
		api.createEdge(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// listEdges returns all edges in the graph.
func (api *GraphAPI) listEdges(w http.ResponseWriter, _ *http.Request) {
	api.graph.mu.RLock()
	edges := make([]Edge, 0, len(api.graph.edges))
	for _, e := range api.graph.edges {
		edges = append(edges, e)
	}
	api.graph.mu.RUnlock()

	writeJSON(w, http.StatusOK, edges)
}

// createEdge decodes an Edge from the request body and adds it to the graph.
func (api *GraphAPI) createEdge(w http.ResponseWriter, r *http.Request) {
	var edge Edge
	if err := json.NewDecoder(r.Body).Decode(&edge); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid request body: %v", err))
		return
	}

	if err := api.graph.AddEdge(edge); err != nil {
		statusCode := http.StatusConflict
		if strings.Contains(err.Error(), "not found") {
			statusCode = http.StatusBadRequest
		}
		writeError(w, statusCode, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, edge)
}

// handleStats returns graph summary statistics.
func (api *GraphAPI) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, api.graph.Stats())
}

// handleHealth returns a simple health check response.
func (api *GraphAPI) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	stats := api.graph.Stats()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":     "healthy",
		"node_count": stats.NodeCount,
		"edge_count": stats.EdgeCount,
	})
}
