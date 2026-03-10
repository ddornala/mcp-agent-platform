package terraformcontroller

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/google/uuid"
)

// TerraformPlan holds the result of a terraform plan operation.
type TerraformPlan struct {
	ID         string `json:"id"`
	HasChanges bool   `json:"has_changes"`
	Adds       int    `json:"adds"`
	Changes    int    `json:"changes"`
	Destroys   int    `json:"destroys"`
	Output     string `json:"output"`
	WorkDir    string `json:"work_dir"`
	CreatedAt  string `json:"created_at"`
}

// TerraformResult holds the result of an apply or destroy operation.
type TerraformResult struct {
	ID       string        `json:"id"`
	Success  bool          `json:"success"`
	Output   string        `json:"output"`
	Duration time.Duration `json:"duration_ns"`
	WorkDir  string        `json:"work_dir"`
}

// TerraformState represents a simplified view of the Terraform state.
type TerraformState struct {
	Version   int             `json:"version"`
	Serial    int             `json:"serial"`
	Resources []StateResource `json:"resources"`
	WorkDir   string          `json:"work_dir"`
}

// StateResource represents a single resource in the Terraform state.
type StateResource struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Module   string `json:"module,omitempty"`
}

// TerraformController manages Terraform operations with optional mock mode.
type TerraformController struct {
	workDir  string
	mockMode bool
	mu       sync.Mutex
}

// NewTerraformController creates a new controller. When mockMode is true, all
// operations return synthetic results without invoking the terraform binary.
func NewTerraformController(workDir string, mockMode bool) *TerraformController {
	return &TerraformController{
		workDir:  workDir,
		mockMode: mockMode,
	}
}

// Plan runs terraform plan and returns the planned changes.
func (tc *TerraformController) Plan(ctx context.Context, workDir string) (*TerraformPlan, error) {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if workDir == "" {
		workDir = tc.workDir
	}

	if tc.mockMode {
		return tc.mockPlan(workDir), nil
	}

	return tc.execPlan(ctx, workDir)
}

// Apply runs terraform apply. When autoApprove is false, the operation requires
// prior plan confirmation.
func (tc *TerraformController) Apply(ctx context.Context, workDir string, autoApprove bool) (*TerraformResult, error) {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if workDir == "" {
		workDir = tc.workDir
	}

	if tc.mockMode {
		return tc.mockApply(workDir, autoApprove), nil
	}

	return tc.execApply(ctx, workDir, autoApprove)
}

// Destroy runs terraform destroy. This is a dangerous operation and always
// requires explicit invocation.
func (tc *TerraformController) Destroy(ctx context.Context, workDir string) (*TerraformResult, error) {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if workDir == "" {
		workDir = tc.workDir
	}

	if tc.mockMode {
		return tc.mockDestroy(workDir), nil
	}

	return tc.execDestroy(ctx, workDir)
}

// GetState reads the current Terraform state from the working directory.
func (tc *TerraformController) GetState(workDir string) (*TerraformState, error) {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if workDir == "" {
		workDir = tc.workDir
	}

	if tc.mockMode {
		return tc.mockState(workDir), nil
	}

	return tc.execGetState(workDir)
}

// Import imports an existing resource into the Terraform state.
func (tc *TerraformController) Import(ctx context.Context, workDir, address, id string) error {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if workDir == "" {
		workDir = tc.workDir
	}

	if tc.mockMode {
		log.Printf("[mock] terraform import %s %s in %s", address, id, workDir)
		return nil
	}

	cmd := exec.CommandContext(ctx, "terraform", "import", address, id)
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("terraform import failed: %s: %w", string(output), err)
	}
	return nil
}

// --- Mock implementations ---

func (tc *TerraformController) mockPlan(workDir string) *TerraformPlan {
	adds := rand.Intn(5) + 1
	changes := rand.Intn(3)
	destroys := rand.Intn(2)

	return &TerraformPlan{
		ID:         uuid.New().String(),
		HasChanges: true,
		Adds:       adds,
		Changes:    changes,
		Destroys:   destroys,
		Output: fmt.Sprintf(
			"Plan: %d to add, %d to change, %d to destroy.",
			adds, changes, destroys,
		),
		WorkDir:   workDir,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func (tc *TerraformController) mockApply(workDir string, autoApprove bool) *TerraformResult {
	start := time.Now()
	output := fmt.Sprintf(
		"Apply complete! Resources: 3 added, 1 changed, 0 destroyed. (auto_approve=%v)",
		autoApprove,
	)
	return &TerraformResult{
		ID:       uuid.New().String(),
		Success:  true,
		Output:   output,
		Duration: time.Since(start),
		WorkDir:  workDir,
	}
}

func (tc *TerraformController) mockDestroy(workDir string) *TerraformResult {
	start := time.Now()
	return &TerraformResult{
		ID:       uuid.New().String(),
		Success:  true,
		Output:   "Destroy complete! Resources: 5 destroyed.",
		Duration: time.Since(start),
		WorkDir:  workDir,
	}
}

func (tc *TerraformController) mockState(workDir string) *TerraformState {
	return &TerraformState{
		Version: 4,
		Serial:  42,
		Resources: []StateResource{
			{Type: "aws_instance", Name: "web", Provider: "provider[\"registry.terraform.io/hashicorp/aws\"]"},
			{Type: "aws_security_group", Name: "web_sg", Provider: "provider[\"registry.terraform.io/hashicorp/aws\"]"},
			{Type: "aws_db_instance", Name: "main", Provider: "provider[\"registry.terraform.io/hashicorp/aws\"]"},
		},
		WorkDir: workDir,
	}
}

// --- Real Terraform execution ---

func (tc *TerraformController) execPlan(ctx context.Context, workDir string) (*TerraformPlan, error) {
	cmd := exec.CommandContext(ctx, "terraform", "plan", "-no-color", "-detailed-exitcode")
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	plan := &TerraformPlan{
		ID:        uuid.New().String(),
		Output:    outputStr,
		WorkDir:   workDir,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			// Exit code 2 means there are changes.
			if exitErr.ExitCode() == 2 {
				plan.HasChanges = true
				return plan, nil
			}
		}
		return nil, fmt.Errorf("terraform plan failed: %s: %w", outputStr, err)
	}

	// Exit code 0 means no changes.
	plan.HasChanges = false
	return plan, nil
}

func (tc *TerraformController) execApply(ctx context.Context, workDir string, autoApprove bool) (*TerraformResult, error) {
	start := time.Now()
	args := []string{"apply", "-no-color"}
	if autoApprove {
		args = append(args, "-auto-approve")
	}

	cmd := exec.CommandContext(ctx, "terraform", args...)
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	result := &TerraformResult{
		ID:       uuid.New().String(),
		Output:   outputStr,
		Duration: time.Since(start),
		WorkDir:  workDir,
	}

	if err != nil {
		result.Success = false
		return result, fmt.Errorf("terraform apply failed: %s: %w", outputStr, err)
	}

	result.Success = true
	return result, nil
}

func (tc *TerraformController) execDestroy(ctx context.Context, workDir string) (*TerraformResult, error) {
	start := time.Now()
	cmd := exec.CommandContext(ctx, "terraform", "destroy", "-no-color", "-auto-approve")
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	outputStr := string(output)

	result := &TerraformResult{
		ID:       uuid.New().String(),
		Output:   outputStr,
		Duration: time.Since(start),
		WorkDir:  workDir,
	}

	if err != nil {
		result.Success = false
		return result, fmt.Errorf("terraform destroy failed: %s: %w", outputStr, err)
	}

	result.Success = true
	return result, nil
}

func (tc *TerraformController) execGetState(workDir string) (*TerraformState, error) {
	cmd := exec.Command("terraform", "show", "-json")
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("terraform show failed: %s: %w", string(output), err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(output, &raw); err != nil {
		return nil, fmt.Errorf("parsing terraform state: %w", err)
	}

	state := &TerraformState{
		WorkDir: workDir,
	}

	if v, ok := raw["format_version"].(string); ok {
		_ = v
		state.Version = 4
	}

	return state, nil
}

// --- REST API ---

// Server wraps the TerraformController with a REST API.
type Server struct {
	controller *TerraformController
	mux        *http.ServeMux
}

// NewServer creates a new HTTP API server.
func NewServer(controller *TerraformController) *Server {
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
	log.Printf("terraform-controller server listening on %s (mock=%v)", addr, s.controller.mockMode)
	return http.ListenAndServe(addr, s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /api/v1/terraform/plan", s.handlePlan)
	s.mux.HandleFunc("POST /api/v1/terraform/apply", s.handleApply)
	s.mux.HandleFunc("POST /api/v1/terraform/destroy", s.handleDestroy)
	s.mux.HandleFunc("GET /api/v1/terraform/state", s.handleGetState)
	s.mux.HandleFunc("POST /api/v1/terraform/import", s.handleImport)
	s.mux.HandleFunc("GET /api/v1/terraform/health", s.handleHealth)
}

type planRequest struct {
	WorkDir string `json:"work_dir"`
}

type applyRequest struct {
	WorkDir     string `json:"work_dir"`
	AutoApprove bool   `json:"auto_approve"`
}

type destroyRequest struct {
	WorkDir string `json:"work_dir"`
}

type importRequest struct {
	WorkDir string `json:"work_dir"`
	Address string `json:"address"`
	ID      string `json:"id"`
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	plan, err := s.controller.Plan(r.Context(), req.WorkDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	var req applyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := s.controller.Apply(r.Context(), req.WorkDir, req.AutoApprove)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleDestroy(w http.ResponseWriter, r *http.Request) {
	var req destroyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := s.controller.Destroy(r.Context(), req.WorkDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	workDir := r.URL.Query().Get("work_dir")

	state, err := s.controller.GetState(workDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.Address == "" || req.ID == "" {
		writeError(w, http.StatusBadRequest, "address and id are required")
		return
	}

	if err := s.controller.Import(r.Context(), req.WorkDir, req.Address, req.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "imported",
		"address": req.Address,
		"id":      req.ID,
	})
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
