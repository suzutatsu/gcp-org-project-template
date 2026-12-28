package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestHTTPServerWithOpts(t *testing.T, allowSelfApproval bool) *httptest.Server {
	t.Helper()
	tmpDir := t.TempDir()
	catalogPath := filepath.Join(tmpDir, "projects", "catalog.json")
	if err := os.MkdirAll(filepath.Dir(catalogPath), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	initial := Catalog{Version: "1.0", Folders: defaultFolders, Projects: []Project{}}
	raw, _ := json.MarshalIndent(initial, "", "  ")
	if err := os.WriteFile(catalogPath, raw, 0o644); err != nil {
		t.Fatalf("write catalog failed: %v", err)
	}

	storage := NewLocalStorageBackend(catalogPath, tmpDir)
	app := NewAppServer(AppServerOptions{
		Storage:           storage,
		AllowSelfApproval: allowSelfApproval,
	})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	return srv
}

func newTestHTTPServer(t *testing.T) *httptest.Server {
	return newTestHTTPServerWithOpts(t, false)
}

func doJSONRequest(t *testing.T, client *http.Client, method, url string, payload any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal failed: %v", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request failed: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request %s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestServerHealthSecurityAndStaticRoutes(t *testing.T) {
	srv := newTestHTTPServer(t)
	client := srv.Client()

	resp, body := doJSONRequest(t, client, http.MethodGet, srv.URL+"/healthz", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("missing X-Frame-Options DENY")
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("missing strict CSP header")
	}
	var health map[string]any
	_ = json.Unmarshal(body, &health)
	if health["status"] != "ok" || health["storage_mode"] != "local" {
		t.Errorf("unexpected health payload: %v", health)
	}

	rootResp, rootBody := doJSONRequest(t, client, http.MethodGet, srv.URL+"/", nil, nil)
	if rootResp.StatusCode != http.StatusOK || !strings.Contains(string(rootBody), "GCP Project Admin") {
		t.Errorf("unexpected / response: status=%d", rootResp.StatusCode)
	}

	projPageResp, _ := doJSONRequest(t, client, http.MethodGet, srv.URL+"/projects", nil, nil)
	if projPageResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 on /projects, got %d", projPageResp.StatusCode)
	}

	iapResp, iapBody := doJSONRequest(t, client, http.MethodGet, srv.URL+"/api/projects", nil, map[string]string{
		"X-Goog-Authenticated-User-Email": "accounts.google.com:admin@example.com",
	})
	if iapResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/projects, got %d", iapResp.StatusCode)
	}
	var listData map[string]any
	_ = json.Unmarshal(iapBody, &listData)
	if listData["current_user_email"] != "admin@example.com" {
		t.Errorf("expected IAP email admin@example.com, got %v", listData["current_user_email"])
	}

	wfResp, _ := doJSONRequest(t, client, http.MethodGet, srv.URL+"/api/workflow-runs", nil, nil)
	if wfResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 on /api/workflow-runs, got %d", wfResp.StatusCode)
	}

	travResp, _ := doJSONRequest(t, client, http.MethodGet, srv.URL+"/..%2Fmain.go", nil, nil)
	if travResp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 on path traversal, got %d", travResp.StatusCode)
	}
}

func TestServerFullApprovalLifecycle(t *testing.T) {
	srv := newTestHTTPServer(t)
	client := srv.Client()

	// 1. Extract
	exResp, exBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/extract", map[string]string{
		"text": "本番環境で顧客向けサービスを作りたいです。BigQuery使用。",
	}, nil)
	if exResp.StatusCode != http.StatusOK {
		t.Fatalf("extract failed: %d %s", exResp.StatusCode, string(exBody))
	}
	var exData ExtractResponse
	_ = json.Unmarshal(exBody, &exData)
	if exData.Extracted.Environment != "prod" || exData.Extracted.FolderKey != "external" {
		t.Errorf("unexpected extracted env/folder: %q/%q", exData.Extracted.Environment, exData.Extracted.FolderKey)
	}

	// 2. Provision -> pending_approval
	newProjPayload := map[string]any{
		"mode": "catalog_only",
		"project": map[string]any{
			"project_id":         "corp-ext-shop-prod",
			"project_name":       "External Shop Prod",
			"folder_key":         "external",
			"environment":        "prod",
			"owner_email":        "tanaka@example.com",
			"requester_email":    "sato@example.com",
			"department":         "Product",
			"cost_center":        "CC-3001",
			"purpose":            "顧客向けEC基盤の本番環境",
			"apis":               []string{"bigquery.googleapis.com", "run.googleapis.com"},
			"monthly_budget_jpy": 120000,
			"review_date":        "2027-06-01",
			"org_policy_overrides": map[string]bool{
				"allow_external_ip":      false,
				"allow_sa_key_creation":  false,
				"allow_public_cloud_run": true,
			},
		},
	}
	provResp, provBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/provision", newProjPayload, nil)
	if provResp.StatusCode != http.StatusCreated {
		t.Fatalf("provision failed: %d %s", provResp.StatusCode, string(provBody))
	}
	var provData struct {
		OK      bool    `json:"ok"`
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(provBody, &provData)
	if !provData.OK || provData.Project.Status != "pending_approval" {
		t.Fatalf("expected pending_approval, got %+v", provData)
	}
	if !provData.Project.OrgPolicyOverrides.AllowPublicCloudRun {
		t.Errorf("expected allow_public_cloud_run=true")
	}
	if len(provData.Project.AuditLog) != 1 || provData.Project.AuditLog[0].Action != "provision_requested" {
		t.Errorf("expected initial provision_requested audit log, got %+v", provData.Project.AuditLog)
	}

	// Self-approval must be blocked by SoD (403 Forbidden), case-insensitive
	sodResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/approve", map[string]string{
		"approver_email": "SATO@example.com",
	}, nil)
	if sodResp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 on self-approval, got %d", sodResp.StatusCode)
	}

	// IAP header matching requester overrides body and must also return 403
	sodIAPResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/approve", map[string]string{
		"approver_email": "other@example.com",
	}, map[string]string{
		"X-Goog-Authenticated-User-Email": "accounts.google.com:sato@example.com",
	})
	if sodIAPResp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 when IAP user matches requester, got %d", sodIAPResp.StatusCode)
	}

	// Duplicate ID must return 400
	dupResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/provision", newProjPayload, nil)
	if dupResp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 on duplicate ID, got %d", dupResp.StatusCode)
	}

	// 3. Approve provision -> active
	appResp, appBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/approve", map[string]string{
		"approver_email": "approver@example.com",
	}, nil)
	if appResp.StatusCode != http.StatusOK {
		t.Fatalf("approve failed: %d %s", appResp.StatusCode, string(appBody))
	}
	var appData struct {
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(appBody, &appData)
	if appData.Project.Status != "active" {
		t.Fatalf("expected active after approve, got %q", appData.Project.Status)
	}

	// 4. Review extend
	revResp, revBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/review", map[string]string{
		"review_date": "2027-12-01",
	}, nil)
	if revResp.StatusCode != http.StatusOK {
		t.Fatalf("review failed: %d %s", revResp.StatusCode, string(revBody))
	}
	var revData struct {
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(revBody, &revData)
	if revData.Project.ReviewDate != "2027-12-01" {
		t.Errorf("expected 2027-12-01, got %q", revData.Project.ReviewDate)
	}

	// 5. Close request (reject empty reason first) -> pending_close
	badCloseResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/close", map[string]string{
		"close_reason": "   ",
	}, nil)
	if badCloseResp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 on empty close_reason, got %d", badCloseResp.StatusCode)
	}

	closeReqResp, closeReqBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/close", map[string]string{
		"close_reason": "サービス終了のためクローズ",
	}, nil)
	if closeReqResp.StatusCode != http.StatusOK {
		t.Fatalf("close request failed: %d %s", closeReqResp.StatusCode, string(closeReqBody))
	}
	var closeReqData struct {
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(closeReqBody, &closeReqData)
	if closeReqData.Project.Status != "pending_close" || closeReqData.Project.ClosedAt != nil {
		t.Fatalf("expected pending_close with nil closed_at, got %+v", closeReqData.Project)
	}

	// 6. Cancel close request (reject pending_close -> active)
	cancelResp, cancelBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/reject", map[string]string{}, nil)
	if cancelResp.StatusCode != http.StatusOK {
		t.Fatalf("cancel close failed: %d %s", cancelResp.StatusCode, string(cancelBody))
	}
	var cancelData struct {
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(cancelBody, &cancelData)
	if cancelData.Project.Status != "active" || cancelData.Project.CloseReason != nil {
		t.Fatalf("expected active after cancel close, got %+v", cancelData.Project)
	}

	// 7. Close request again -> approve -> closed
	closeReq2, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/close", map[string]string{
		"close_reason": "正式終了のためクローズ",
	}, nil)
	if closeReq2.StatusCode != http.StatusOK {
		t.Fatalf("second close request failed: %d", closeReq2.StatusCode)
	}

	appCloseResp, appCloseBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/approve", map[string]string{
		"approver_email": "approver@example.com",
	}, nil)
	if appCloseResp.StatusCode != http.StatusOK {
		t.Fatalf("approve close failed: %d %s", appCloseResp.StatusCode, string(appCloseBody))
	}
	var appCloseData struct {
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(appCloseBody, &appCloseData)
	if appCloseData.Project.Status != "closed" || appCloseData.Project.ClosedAt == nil {
		t.Fatalf("expected closed with closed_at set, got %+v", appCloseData.Project)
	}

	// Verify audit_log captured all lifecycle transitions
	expectedActions := []string{
		"provision_requested",
		"provision_approved",
		"review_extended",
		"close_requested",
		"close_rejected",
		"close_requested",
		"close_approved",
	}
	if len(appCloseData.Project.AuditLog) != len(expectedActions) {
		t.Fatalf("expected %d audit entries, got %d: %+v", len(expectedActions), len(appCloseData.Project.AuditLog), appCloseData.Project.AuditLog)
	}
	for i, want := range expectedActions {
		if appCloseData.Project.AuditLog[i].Action != want {
			t.Errorf("audit_log[%d]: expected %q, got %q", i, want, appCloseData.Project.AuditLog[i].Action)
		}
	}

	// Closing again returns 409
	recloseResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-ext-shop-prod/close", map[string]string{
		"close_reason": "重複",
	}, nil)
	if recloseResp.StatusCode != http.StatusConflict {
		t.Errorf("expected 409 on reclose, got %d", recloseResp.StatusCode)
	}
}

func TestServerRejectPendingApproval(t *testing.T) {
	srv := newTestHTTPServer(t)
	client := srv.Client()

	provResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/provision", map[string]any{
		"mode": "catalog_only",
		"project": map[string]any{
			"project_id":         "corp-sbx-reject-test",
			"project_name":       "Reject Test",
			"folder_key":         "sandbox",
			"environment":        "test",
			"owner_email":        "a@example.com",
			"requester_email":    "b@example.com",
			"department":         "Engineering",
			"cost_center":        "CC-9999",
			"purpose":            "却下フローテスト",
			"apis":               []string{"storage.googleapis.com"},
			"monthly_budget_jpy": 10000,
			"review_date":        "2027-06-01",
		},
	}, nil)
	if provResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", provResp.StatusCode)
	}

	rejResp, rejBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-sbx-reject-test/reject", map[string]string{
		"reason":         "予算未承認のため却下",
		"approver_email": "approver@example.com",
	}, nil)
	if rejResp.StatusCode != http.StatusOK {
		t.Fatalf("reject failed: %d %s", rejResp.StatusCode, string(rejBody))
	}
	var rejData struct {
		Project Project `json:"project"`
	}
	_ = json.Unmarshal(rejBody, &rejData)
	if rejData.Project.Status != "rejected" || rejData.Project.CloseReason == nil || *rejData.Project.CloseReason != "予算未承認のため却下" {
		t.Fatalf("unexpected rejected project: %+v", rejData.Project)
	}
}

func TestServerAllowSelfApprovalBypass(t *testing.T) {
	srv := newTestHTTPServerWithOpts(t, true)
	client := srv.Client()

	listResp, listBody := doJSONRequest(t, client, http.MethodGet, srv.URL+"/api/projects", nil, nil)
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", listResp.StatusCode)
	}
	var listData map[string]any
	_ = json.Unmarshal(listBody, &listData)
	if listData["allow_self_approval"] != true {
		t.Errorf("expected allow_self_approval=true, got %v", listData["allow_self_approval"])
	}

	provResp, _ := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/provision", map[string]any{
		"mode": "catalog_only",
		"project": map[string]any{
			"project_id":         "corp-sbx-self-ok",
			"project_name":       "Self Approval Test",
			"folder_key":         "sandbox",
			"environment":        "sandbox",
			"owner_email":        "self@example.com",
			"requester_email":    "self@example.com",
			"department":         "Engineering",
			"cost_center":        "CC-9001",
			"purpose":            "自己承認バイパステスト",
			"apis":               []string{"storage.googleapis.com"},
			"monthly_budget_jpy": 30000,
			"review_date":        "2027-03-01",
		},
	}, nil)
	if provResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", provResp.StatusCode)
	}

	appResp, appBody := doJSONRequest(t, client, http.MethodPost, srv.URL+"/api/projects/corp-sbx-self-ok/approve", map[string]string{
		"approver_email": "self@example.com",
	}, nil)
	if appResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when allowSelfApproval=true, got %d %s", appResp.StatusCode, string(appBody))
	}
}
