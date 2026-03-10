package argocdcontroller

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// SyncStatus represents the sync state of an ArgoCD application.
type SyncStatus string

const (
	SyncStatusSynced    SyncStatus = "Synced"
	SyncStatusOutOfSync SyncStatus = "OutOfSync"
	SyncStatusUnknown   SyncStatus = "Unknown"
)

// HealthStatus represents the health state of an ArgoCD application.
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "Healthy"
	HealthStatusDegraded  HealthStatus = "Degraded"
	HealthStatusMissing   HealthStatus = "Missing"
	HealthStatusProgressing HealthStatus = "Progressing"
	HealthStatusUnknown   HealthStatus = "Unknown"
)

// AppStatus holds the full status of an ArgoCD application.
type AppStatus struct {
	Name            string       `json:"name"`
	Namespace       string       `json:"namespace"`
	SyncStatus      SyncStatus   `json:"sync_status"`
	HealthStatus    HealthStatus `json:"health_status"`
	CurrentRevision string       `json:"current_revision"`
	DesiredRevision string       `json:"desired_revision"`
	LastSyncedAt    string       `json:"last_synced_at"`
	RepoURL         string       `json:"repo_url"`
}

// AppSummary is a lightweight summary of an application.
type AppSummary struct {
	Name         string       `json:"name"`
	Namespace    string       `json:"namespace"`
	SyncStatus   SyncStatus   `json:"sync_status"`
	HealthStatus HealthStatus `json:"health_status"`
}

// SyncResult holds the outcome of a sync operation.
type SyncResult struct {
	ID        string     `json:"id"`
	AppName   string     `json:"app_name"`
	Status    SyncStatus `json:"status"`
	Message   string     `json:"message"`
	Revision  string     `json:"revision"`
	StartedAt string     `json:"started_at"`
}

// RollbackResult holds the outcome of a rollback operation.
type RollbackResult struct {
	ID          string `json:"id"`
	AppName     string `json:"app_name"`
	Revision    int    `json:"revision"`
	Message     string `json:"message"`
	Success     bool   `json:"success"`
	RolledBackAt string `json:"rolled_back_at"`
}

// ArgoCDController manages interactions with an ArgoCD server.
type ArgoCDController struct {
	serverURL string
	authToken string
	mockMode  bool
	mockApps  map[string]*AppStatus
	mu        sync.RWMutex
}

// NewArgoCDController creates a new controller. When serverURL is empty or
// authToken is empty, the controller runs in mock mode.
func NewArgoCDController(serverURL, authToken string) *ArgoCDController {
	mockMode := serverURL == "" || authToken == ""

	ctrl := &ArgoCDController{
		serverURL: serverURL,
		authToken: authToken,
		mockMode:  mockMode,
		mockApps:  make(map[string]*AppStatus),
	}

	if mockMode {
		ctrl.seedMockApps()
	}

	return ctrl
}

// seedMockApps populates the controller with synthetic application data.
func (ac *ArgoCDController) seedMockApps() {
	now := time.Now().UTC().Format(time.RFC3339)

	ac.mockApps = map[string]*AppStatus{
		"frontend": {
			Name:            "frontend",
			Namespace:       "production",
			SyncStatus:      SyncStatusSynced,
			HealthStatus:    HealthStatusHealthy,
			CurrentRevision: "abc1234",
			DesiredRevision: "abc1234",
			LastSyncedAt:    now,
			RepoURL:         "https://github.com/org/frontend.git",
		},
		"backend-api": {
			Name:            "backend-api",
			Namespace:       "production",
			SyncStatus:      SyncStatusOutOfSync,
			HealthStatus:    HealthStatusHealthy,
			CurrentRevision: "def5678",
			DesiredRevision: "ghi9012",
			LastSyncedAt:    now,
			RepoURL:         "https://github.com/org/backend-api.git",
		},
		"monitoring": {
			Name:            "monitoring",
			Namespace:       "observability",
			SyncStatus:      SyncStatusSynced,
			HealthStatus:    HealthStatusDegraded,
			CurrentRevision: "jkl3456",
			DesiredRevision: "jkl3456",
			LastSyncedAt:    now,
			RepoURL:         "https://github.com/org/monitoring.git",
		},
		"data-pipeline": {
			Name:            "data-pipeline",
			Namespace:       "data",
			SyncStatus:      SyncStatusSynced,
			HealthStatus:    HealthStatusHealthy,
			CurrentRevision: "mno7890",
			DesiredRevision: "mno7890",
			LastSyncedAt:    now,
			RepoURL:         "https://github.com/org/data-pipeline.git",
		},
	}
}

// SyncApp triggers a sync for the named application.
func (ac *ArgoCDController) SyncApp(ctx context.Context, appName string) (*SyncResult, error) {
	if ac.mockMode {
		return ac.mockSync(appName)
	}
	return ac.execSync(ctx, appName)
}

// Rollback rolls back the named application to a specific revision.
func (ac *ArgoCDController) Rollback(ctx context.Context, appName string, revision int) (*RollbackResult, error) {
	if ac.mockMode {
		return ac.mockRollback(appName, revision)
	}
	return ac.execRollback(ctx, appName, revision)
}

// GetAppStatus returns the current status of the named application.
func (ac *ArgoCDController) GetAppStatus(ctx context.Context, appName string) (*AppStatus, error) {
	if ac.mockMode {
		return ac.mockGetAppStatus(appName)
	}
	return ac.execGetAppStatus(ctx, appName)
}

// ListApps returns a summary of all managed applications.
func (ac *ArgoCDController) ListApps(ctx context.Context) ([]AppSummary, error) {
	if ac.mockMode {
		return ac.mockListApps()
	}
	return ac.execListApps(ctx)
}

// --- Mock implementations ---

func (ac *ArgoCDController) mockSync(appName string) (*SyncResult, error) {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	app, ok := ac.mockApps[appName]
	if !ok {
		return nil, fmt.Errorf("application %q not found", appName)
	}

	// Simulate syncing: update current revision to match desired.
	app.CurrentRevision = app.DesiredRevision
	app.SyncStatus = SyncStatusSynced
	app.HealthStatus = HealthStatusHealthy
	app.LastSyncedAt = time.Now().UTC().Format(time.RFC3339)

	return &SyncResult{
		ID:        uuid.New().String(),
		AppName:   appName,
		Status:    SyncStatusSynced,
		Message:   fmt.Sprintf("application %q synced successfully", appName),
		Revision:  app.CurrentRevision,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (ac *ArgoCDController) mockRollback(appName string, revision int) (*RollbackResult, error) {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	app, ok := ac.mockApps[appName]
	if !ok {
		return nil, fmt.Errorf("application %q not found", appName)
	}

	// Simulate rollback.
	app.CurrentRevision = fmt.Sprintf("rollback-%d", revision)
	app.DesiredRevision = app.CurrentRevision
	app.SyncStatus = SyncStatusSynced
	app.HealthStatus = HealthStatusHealthy
	app.LastSyncedAt = time.Now().UTC().Format(time.RFC3339)

	return &RollbackResult{
		ID:           uuid.New().String(),
		AppName:      appName,
		Revision:     revision,
		Message:      fmt.Sprintf("application %q rolled back to revision %d", appName, revision),
		Success:      true,
		RolledBackAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (ac *ArgoCDController) mockGetAppStatus(appName string) (*AppStatus, error) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	app, ok := ac.mockApps[appName]
	if !ok {
		return nil, fmt.Errorf("application %q not found", appName)
	}

	// Return a copy to avoid data races.
	copied := *app
	return &copied, nil
}

func (ac *ArgoCDController) mockListApps() ([]AppSummary, error) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	summaries := make([]AppSummary, 0, len(ac.mockApps))
	for _, app := range ac.mockApps {
		summaries = append(summaries, AppSummary{
			Name:         app.Name,
			Namespace:    app.Namespace,
			SyncStatus:   app.SyncStatus,
			HealthStatus: app.HealthStatus,
		})
	}
	return summaries, nil
}

// --- Real ArgoCD execution (HTTP calls to ArgoCD API) ---

func (ac *ArgoCDController) argoRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	url := strings.TrimRight(ac.serverURL, "/") + path

	var reqBody *strings.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshalling request body: %w", err)
		}
		reqBody = strings.NewReader(string(data))
	} else {
		reqBody = strings.NewReader("")
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+ac.authToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	var respBody []byte
	buf := make([]byte, 4096)
	for {
		n, readErr := resp.Body.Read(buf)
		respBody = append(respBody, buf[:n]...)
		if readErr != nil {
			break
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ArgoCD API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

func (ac *ArgoCDController) execSync(ctx context.Context, appName string) (*SyncResult, error) {
	path := fmt.Sprintf("/api/v1/applications/%s/sync", appName)
	data, err := ac.argoRequest(ctx, http.MethodPost, path, map[string]interface{}{})
	if err != nil {
		return nil, fmt.Errorf("syncing application %s: %w", appName, err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing sync response: %w", err)
	}

	return &SyncResult{
		ID:        uuid.New().String(),
		AppName:   appName,
		Status:    SyncStatusSynced,
		Message:   "sync triggered via ArgoCD API",
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (ac *ArgoCDController) execRollback(ctx context.Context, appName string, revision int) (*RollbackResult, error) {
	path := fmt.Sprintf("/api/v1/applications/%s/rollback", appName)
	body := map[string]interface{}{"id": revision}
	_, err := ac.argoRequest(ctx, http.MethodPost, path, body)
	if err != nil {
		return nil, fmt.Errorf("rolling back application %s: %w", appName, err)
	}

	return &RollbackResult{
		ID:           uuid.New().String(),
		AppName:      appName,
		Revision:     revision,
		Message:      fmt.Sprintf("application %q rolled back to revision %d", appName, revision),
		Success:      true,
		RolledBackAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (ac *ArgoCDController) execGetAppStatus(ctx context.Context, appName string) (*AppStatus, error) {
	path := fmt.Sprintf("/api/v1/applications/%s", appName)
	data, err := ac.argoRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("getting application status for %s: %w", appName, err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing application response: %w", err)
	}

	status := &AppStatus{Name: appName}

	if statusMap, ok := raw["status"].(map[string]interface{}); ok {
		if syncMap, ok := statusMap["sync"].(map[string]interface{}); ok {
			if s, ok := syncMap["status"].(string); ok {
				status.SyncStatus = SyncStatus(s)
			}
			if rev, ok := syncMap["revision"].(string); ok {
				status.CurrentRevision = rev
			}
		}
		if healthMap, ok := statusMap["health"].(map[string]interface{}); ok {
			if h, ok := healthMap["status"].(string); ok {
				status.HealthStatus = HealthStatus(h)
			}
		}
	}

	return status, nil
}

func (ac *ArgoCDController) execListApps(ctx context.Context) ([]AppSummary, error) {
	data, err := ac.argoRequest(ctx, http.MethodGet, "/api/v1/applications", nil)
	if err != nil {
		return nil, fmt.Errorf("listing applications: %w", err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing applications response: %w", err)
	}

	var summaries []AppSummary
	if items, ok := raw["items"].([]interface{}); ok {
		for _, item := range items {
			if appMap, ok := item.(map[string]interface{}); ok {
				summary := AppSummary{}
				if meta, ok := appMap["metadata"].(map[string]interface{}); ok {
					if name, ok := meta["name"].(string); ok {
						summary.Name = name
					}
					if ns, ok := meta["namespace"].(string); ok {
						summary.Namespace = ns
					}
				}
				summaries = append(summaries, summary)
			}
		}
	}

	return summaries, nil
}

// --- REST API ---

// Server wraps the ArgoCDController with a REST API.
type Server struct {
	controller *ArgoCDController
	mux        *http.ServeMux
}

// NewServer creates a new HTTP API server for the ArgoCD controller.
func NewServer(controller *ArgoCDController) *Server {
	s := &Server{
		controller: controller,
		mux:        http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe(addr string) error {
	log.Printf("argocd-controller server listening on %s (mock=%v)", addr, s.controller.mockMode)
	return http.ListenAndServe(addr, s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /api/v1/argocd/sync", s.handleSync)
	s.mux.HandleFunc("POST /api/v1/argocd/rollback", s.handleRollback)
	s.mux.HandleFunc("GET /api/v1/argocd/apps", s.handleListApps)
	s.mux.HandleFunc("GET /api/v1/argocd/apps/{name}/status", s.handleGetAppStatus)
	s.mux.HandleFunc("GET /api/v1/argocd/health", s.handleHealth)
}

type syncRequest struct {
	AppName string `json:"app_name"`
}

type rollbackRequest struct {
	AppName  string `json:"app_name"`
	Revision int    `json:"revision"`
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	var req syncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.AppName == "" {
		writeError(w, http.StatusBadRequest, "app_name is required")
		return
	}

	result, err := s.controller.SyncApp(r.Context(), req.AppName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	var req rollbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.AppName == "" {
		writeError(w, http.StatusBadRequest, "app_name is required")
		return
	}

	result, err := s.controller.Rollback(r.Context(), req.AppName, req.Revision)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.controller.ListApps(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"apps":  apps,
		"count": len(apps),
	})
}

func (s *Server) handleGetAppStatus(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "application name is required")
		return
	}

	status, err := s.controller.GetAppStatus(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"mock_mode": s.controller.mockMode,
		"timestamp": time.Now().UTC(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("failed to write JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
