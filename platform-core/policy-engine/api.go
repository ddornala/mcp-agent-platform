package policyengine

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// Server wraps the PolicyEngine and exposes a REST API.
type Server struct {
	engine *PolicyEngine
	mux    *http.ServeMux
}

// NewServer creates a new API server backed by the given PolicyEngine.
func NewServer(engine *PolicyEngine) *Server {
	s := &Server{
		engine: engine,
		mux:    http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

// Handler returns the underlying http.Handler for the server.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// ListenAndServe starts the HTTP server on the given address.
func (s *Server) ListenAndServe(addr string) error {
	log.Printf("policy-engine server listening on %s", addr)
	return http.ListenAndServe(addr, s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /api/v1/policy/evaluate", s.handleEvaluate)
	s.mux.HandleFunc("GET /api/v1/policy/list", s.handleList)
	s.mux.HandleFunc("POST /api/v1/policy/reload", s.handleReload)
	s.mux.HandleFunc("GET /api/v1/policy/health", s.handleHealth)
}

// evaluateRequest is the JSON body for the evaluate endpoint.
type evaluateRequest struct {
	Action     string                 `json:"action"`
	Resource   string                 `json:"resource"`
	Agent      string                 `json:"agent"`
	Parameters map[string]interface{} `json:"parameters"`
	Context    map[string]interface{} `json:"context"`
}

func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	var req evaluateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	input := EvaluationInput{
		Action:     req.Action,
		Resource:   req.Resource,
		Agent:      req.Agent,
		Parameters: req.Parameters,
		Context:    req.Context,
	}

	result, err := s.engine.Evaluate(r.Context(), input)
	if err != nil {
		log.Printf("policy evaluation error: %v", err)
		writeError(w, http.StatusInternalServerError, "evaluation failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	policies := s.engine.ListPolicies()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"policies": policies,
		"count":    len(policies),
	})
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.ReloadPolicies(); err != nil {
		log.Printf("policy reload error: %v", err)
		writeError(w, http.StatusInternalServerError, "reload failed: "+err.Error())
		return
	}

	policies := s.engine.ListPolicies()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":         "reloaded",
		"policies_count": len(policies),
		"reloaded_at":    time.Now().UTC(),
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	policies := s.engine.ListPolicies()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":         "healthy",
		"policies_count": len(policies),
		"timestamp":      time.Now().UTC(),
	})
}

// writeJSON serialises v as JSON and writes it to w.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("failed to write JSON response: %v", err)
	}
}

// writeError writes a JSON error response.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
