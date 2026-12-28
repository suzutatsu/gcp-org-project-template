package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLocalStorageBackendAtomicReadWrite(t *testing.T) {
	tmpDir := t.TempDir()
	catalogPath := filepath.Join(tmpDir, "projects", "catalog.json")
	backend := NewLocalStorageBackend(catalogPath, tmpDir)

	if backend.GetInfo().Mode != "local" {
		t.Fatalf("expected local mode, got %q", backend.GetInfo().Mode)
	}

	initial, err := backend.ReadCatalog(context.Background())
	if err != nil {
		t.Fatalf("ReadCatalog failed: %v", err)
	}
	if len(initial.Projects) != 0 || len(initial.Folders) != len(defaultFolders) {
		t.Fatalf("unexpected initial catalog: %+v", initial)
	}

	initial.Projects = append(initial.Projects, Project{
		ProjectID:        "corp-int-demo-dev",
		ProjectName:      "Demo Dev",
		FolderKey:        "internal",
		Environment:      "dev",
		OwnerEmail:       "owner@example.com",
		RequesterEmail:   "req@example.com",
		Department:       "Engineering",
		CostCenter:       "CC-1001",
		Purpose:          "テスト",
		APIs:             []string{"storage.googleapis.com"},
		MonthlyBudgetJPY: 10000,
		ReviewDate:       "2027-06-01",
		Status:           "pending_approval",
		CreatedAt:        "2026-12-05T00:00:00Z",
	})

	saveRes, err := backend.SaveCatalog(context.Background(), initial, SaveOptions{ExecutionMode: "catalog_only"})
	if err != nil {
		t.Fatalf("SaveCatalog failed: %v", err)
	}
	if len(saveRes.Logs) == 0 {
		t.Errorf("expected save logs")
	}

	reread, err := backend.ReadCatalog(context.Background())
	if err != nil {
		t.Fatalf("reread failed: %v", err)
	}
	if len(reread.Projects) != 1 || reread.Projects[0].ProjectID != "corp-int-demo-dev" {
		t.Fatalf("unexpected reread catalog: %+v", reread.Projects)
	}
}

func TestGitHubStorageBackendMocked(t *testing.T) {
	sampleCatalog := Catalog{
		Version:  "1.0",
		Folders:  defaultFolders,
		Projects: []Project{},
	}
	catBytes, _ := json.Marshal(sampleCatalog)
	encoded := base64.StdEncoding.EncodeToString(catBytes)

	var mu sync.Mutex
	var calls []string

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer dummy-test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/contents/projects/catalog.json"):
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "file-sha-123", "content": encoded})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "base-sha-456"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"ref": "refs/heads/provision/corp-int-test-dev"})
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/contents/projects/catalog.json"):
			_ = json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"sha": "new-sha-789"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls"):
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number":   42,
				"html_url": "https://github.com/suzutatsu/gcp-org-project-template/pull/42",
			})
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/pulls/42/merge"):
			_ = json.NewEncoder(w).Encode(map[string]bool{"merged": true})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/dispatches"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/runs"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"workflow_runs": []WorkflowRun{
					{ID: 101, Name: "Terraform Projects", Status: "completed", Conclusion: "success"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockServer.Close()

	backend, err := NewGitHubStorageBackend(GitHubStorageOptions{
		Token:      "dummy-test-token",
		Repo:       "suzutatsu/gcp-org-project-template",
		Branch:     "main",
		APIBase:    mockServer.URL,
		HTTPClient: mockServer.Client(),
	})
	if err != nil {
		t.Fatalf("NewGitHubStorageBackend failed: %v", err)
	}

	cat, err := backend.ReadCatalog(context.Background())
	if err != nil {
		t.Fatalf("ReadCatalog failed: %v", err)
	}
	if len(cat.Folders) != 4 {
		t.Fatalf("expected 4 folders, got %d", len(cat.Folders))
	}

	prRes, err := backend.SaveCatalog(context.Background(), cat, SaveOptions{
		ExecutionMode: "git_pr",
		BranchName:    "provision/corp-int-test-dev",
		CommitMessage: "feat(catalog): provision corp-int-test-dev",
		PRTitle:       "[Provision] Test",
	})
	if err != nil {
		t.Fatalf("SaveCatalog git_pr failed: %v", err)
	}
	if prRes.PRURL != "https://github.com/suzutatsu/gcp-org-project-template/pull/42" || prRes.PRNumber == nil || *prRes.PRNumber != 42 {
		t.Fatalf("unexpected PR result: %+v", prRes)
	}

	merged, _ := backend.MergePullRequest(context.Background(), 42, "merge PR #42")
	if !merged {
		t.Errorf("expected merged=true")
	}

	wfRes, err := backend.SaveCatalog(context.Background(), cat, SaveOptions{
		ExecutionMode:  "github_actions",
		WorkflowAction: "apply",
	})
	if err != nil {
		t.Fatalf("SaveCatalog github_actions failed: %v", err)
	}
	if !strings.Contains(wfRes.WorkflowURL, "terraform-projects.yml") {
		t.Errorf("unexpected workflow URL: %q", wfRes.WorkflowURL)
	}

	runs, err := backend.ListWorkflowRuns(context.Background(), 5)
	if err != nil {
		t.Fatalf("ListWorkflowRuns failed: %v", err)
	}
	if len(runs) != 1 || runs[0].ID != 101 {
		t.Fatalf("unexpected workflow runs: %+v", runs)
	}
}
