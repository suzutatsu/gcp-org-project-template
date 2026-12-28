package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
)

//go:embed public/*
var embeddedPublicFS embed.FS

const maxBodyBytes = 256 * 1024

var securityHeaders = map[string]string{
	"Content-Security-Policy": "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
	"X-Content-Type-Options":  "nosniff",
	"X-Frame-Options":         "DENY",
	"Referrer-Policy":         "no-referrer",
	"Permissions-Policy":      "camera=(), microphone=(), geolocation=()",
}

type AppServer struct {
	storage           StorageBackend
	startedAt         time.Time
	geminiAPIKey      string
	geminiModel       string
	allowSelfApproval bool
	httpClient        *http.Client
	publicFS          fs.FS
}

type AppServerOptions struct {
	Storage           StorageBackend
	GeminiAPIKey      string
	GeminiModel       string
	AllowSelfApproval bool
	HTTPClient        *http.Client
}

func NewAppServer(opts AppServerOptions) *AppServer {
	sub, err := fs.Sub(embeddedPublicFS, "public")
	if err != nil {
		panic(fmt.Sprintf("failed to load embedded public dir: %v", err))
	}
	return &AppServer{
		storage:           opts.Storage,
		startedAt:         time.Now(),
		geminiAPIKey:      opts.GeminiAPIKey,
		geminiModel:       opts.GeminiModel,
		allowSelfApproval: opts.AllowSelfApproval,
		httpClient:        opts.HTTPClient,
		publicFS:          sub,
	}
}

func applySecurityHeaders(w http.ResponseWriter) {
	for k, v := range securityHeaders {
		w.Header().Set(k, v)
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	applySecurityHeaders(w)
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, `{"ok":false,"error":"内部シリアライズエラー"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, statusCode int, message string, details []string) {
	resp := map[string]any{
		"ok":    false,
		"error": message,
	}
	if len(details) > 0 {
		resp["details"] = details
	}
	writeJSON(w, statusCode, resp)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) (int, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return http.StatusRequestEntityTooLarge, errors.New("リクエストサイズが大きすぎます (最大 256KB)。")
		}
		return http.StatusBadRequest, errors.New("リクエストの読み込みに失敗しました。")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return http.StatusOK, nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return http.StatusBadRequest, errors.New("JSON の構文が不正です。")
	}
	return http.StatusOK, nil
}

func extractAuthenticatedEmail(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("X-Goog-Authenticated-User-Email"))
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "accounts.google.com:") {
		raw = strings.TrimSpace(raw[len("accounts.google.com:"):])
	}
	if emailRegex.MatchString(raw) {
		return raw
	}
	return ""
}

func buildAddedProjectDiff(p Project) string {
	data, _ := json.MarshalIndent(p, "", "  ")
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines)+3)
	out = append(out, "--- a/projects/catalog.json", "+++ b/projects/catalog.json", "@@ +projects[] @@")
	for _, line := range lines {
		out = append(out, "+    "+line)
	}
	return strings.Join(out, "\n")
}

func buildCloseProjectDiff(p Project) string {
	statusJSON, _ := json.Marshal(p.Status)
	reasonJSON, _ := json.Marshal(p.CloseReason)
	return strings.Join([]string{
		"--- a/projects/catalog.json",
		"+++ b/projects/catalog.json",
		fmt.Sprintf("@@ project_id: %s @@", p.ProjectID),
		`-    "status": "active",`,
		fmt.Sprintf(`+    "status": %s,`, string(statusJSON)),
		`-    "close_reason": null,`,
		fmt.Sprintf(`+    "close_reason": %s,`, string(reasonJSON)),
	}, "\n")
}

func (s *AppServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rawTarget := r.URL.RawPath
	if rawTarget == "" {
		rawTarget = r.URL.Path
	}
	decodedTarget, err := url.PathUnescape(rawTarget)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Bad Request", nil)
		return
	}
	if strings.Contains(decodedTarget, "\x00") || strings.Contains(decodedTarget, "..") {
		writeError(w, http.StatusForbidden, "Forbidden", nil)
		return
	}

	pathname := r.URL.Path
	method := r.Method

	if method == http.MethodGet && pathname == "/healthz" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"storage_mode": s.storage.Mode(),
			"uptime_sec":   int(time.Since(s.startedAt).Seconds()),
		})
		return
	}

	if method == http.MethodGet && pathname == "/api/projects" {
		s.handleGetProjects(w, r)
		return
	}

	if method == http.MethodGet && pathname == "/api/workflow-runs" {
		s.handleGetWorkflowRuns(w, r)
		return
	}

	if method == http.MethodPost && pathname == "/api/extract" {
		s.handleExtract(w, r)
		return
	}

	if method == http.MethodPost && pathname == "/api/provision" {
		s.handleProvision(w, r)
		return
	}

	if method == http.MethodPost && strings.HasPrefix(pathname, "/api/projects/") {
		rest := strings.TrimPrefix(pathname, "/api/projects/")
		parts := strings.Split(rest, "/")
		if len(parts) == 2 {
			projectID, err := url.PathUnescape(parts[0])
			if err != nil {
				writeError(w, http.StatusBadRequest, "不正なプロジェクトIDです。", nil)
				return
			}
			switch parts[1] {
			case "review":
				s.handleReview(w, r, projectID)
				return
			case "close":
				s.handleClose(w, r, projectID)
				return
			case "approve":
				s.handleApprove(w, r, projectID)
				return
			case "reject":
				s.handleReject(w, r, projectID)
				return
			}
		}
	}

	if strings.HasPrefix(pathname, "/api/") {
		writeError(w, http.StatusNotFound, "APIエンドポイントが見つかりません。", nil)
		return
	}

	if method != http.MethodGet && method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "Method Not Allowed", nil)
		return
	}

	if pathname == "/" || pathname == "/projects" {
		s.serveEmbeddedFile(w, "index.html")
		return
	}

	cleanRel := strings.TrimPrefix(path.Clean("/"+pathname), "/")
	s.serveEmbeddedFile(w, cleanRel)
}

func (s *AppServer) serveEmbeddedFile(w http.ResponseWriter, relPath string) {
	data, err := fs.ReadFile(s.publicFS, relPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusNotFound, "Not Found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "静的ファイルの読み込みに失敗しました。", nil)
		return
	}

	ext := strings.ToLower(path.Ext(relPath))
	contentType := mime.TypeByExtension(ext)
	switch ext {
	case ".html":
		contentType = "text/html; charset=utf-8"
	case ".css":
		contentType = "text/css; charset=utf-8"
	case ".js", ".mjs":
		contentType = "text/javascript; charset=utf-8"
	case ".json":
		contentType = "application/json; charset=utf-8"
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	applySecurityHeaders(w)
	w.Header().Set("Content-Type", contentType)
	if ext == ".html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *AppServer) handleGetProjects(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		log.Printf("[admin-ui] read catalog error: %v", err)
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}
	summary := computeCatalogSummary(catalog, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"version":             catalog.Version,
		"folders":             catalog.Folders,
		"projects":            catalog.Projects,
		"summary":             summary,
		"storage":             s.storage.GetInfo(),
		"current_user_email":  extractAuthenticatedEmail(r),
		"allow_self_approval": s.allowSelfApproval,
		"gemini_enabled":      s.geminiAPIKey != "",
		"samples":             sampleRequests,
		"common_apis":         commonGcpAPIs,
		"field_labels":        fieldLabelsJA,
	})
}

func (s *AppServer) handleGetWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.storage.ListWorkflowRuns(r.Context(), 10)
	if err != nil {
		log.Printf("[admin-ui] workflow runs error: %v", err)
		writeError(w, http.StatusBadGateway, "GitHub Actions 実行履歴の取得に失敗しました。", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"storage_mode": s.storage.Mode(),
		"runs":         runs,
	})
}

func (s *AppServer) handleExtract(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if status, err := decodeJSONBody(w, r, &body); err != nil {
		writeError(w, status, err.Error(), nil)
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, "リクエスト本文を入力してください。", nil)
		return
	}
	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		log.Printf("[admin-ui] extract read catalog error: %v", err)
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}
	res := extractProjectRequest(r.Context(), text, catalog.Folders, ExtractOptions{
		Now:          time.Now(),
		GeminiAPIKey: s.geminiAPIKey,
		GeminiModel:  s.geminiModel,
		HTTPClient:   s.httpClient,
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *AppServer) handleProvision(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project *NewProjectInput `json:"project"`
		Mode    string           `json:"mode"`
	}
	if status, err := decodeJSONBody(w, r, &body); err != nil {
		writeError(w, status, err.Error(), nil)
		return
	}

	mode := strings.TrimSpace(body.Mode)
	if mode == "" {
		if s.storage.Mode() == "github" {
			mode = "git_pr"
		} else {
			mode = "catalog_only"
		}
	}
	if !slices.Contains(allowedExecutionModes, mode) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("不正な実行モードです: %s", mode), nil)
		return
	}

	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		log.Printf("[admin-ui] provision read catalog error: %v", err)
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}

	newProject, validationErrs := validateNewProject(body.Project, catalog, time.Now())
	if len(validationErrs) > 0 {
		writeError(w, http.StatusBadRequest, validationErrs[0], validationErrs)
		return
	}

	updatedCatalog := catalog
	updatedCatalog.Projects = append(append([]Project(nil), catalog.Projects...), newProject)

	envTag := environmentTagMap[newProject.Environment]
	if envTag == "" {
		envTag = "Test"
	}
	branchName := "provision/" + newProject.ProjectID
	commitMessage := "feat(catalog): provision " + newProject.ProjectID
	prTitle := fmt.Sprintf("[Provision] %s (%s)", newProject.ProjectName, newProject.ProjectID)
	apisStr := "なし"
	if len(newProject.APIs) > 0 {
		apisStr = strings.Join(newProject.APIs, ", ")
	}
	prBody := strings.Join([]string{
		"## 新規GCPプロジェクト プロビジョニング申請",
		"",
		fmt.Sprintf("- **プロジェクト名**: %s", newProject.ProjectName),
		fmt.Sprintf("- **プロジェクトID**: `%s`", newProject.ProjectID),
		fmt.Sprintf("- **フォルダ / 環境**: `%s` / `%s` (GCPタグ: `environment=%s`)", newProject.FolderKey, newProject.Environment, envTag),
		fmt.Sprintf("- **オーナー / 申請者**: %s / %s", newProject.OwnerEmail, newProject.RequesterEmail),
		fmt.Sprintf("- **部署 / コストセンター**: %s (%s)", newProject.Department, newProject.CostCenter),
		fmt.Sprintf("- **月次予算上限**: ¥%d", newProject.MonthlyBudgetJPY),
		fmt.Sprintf("- **棚卸し時期**: %s", newProject.ReviewDate),
		fmt.Sprintf("- **用途**: %s", newProject.Purpose),
		fmt.Sprintf("- **有効化API**: %s", apisStr),
		fmt.Sprintf("- **組織ポリシー例外**: external_ip=%t, sa_key=%t, public_cloud_run=%t", newProject.OrgPolicyOverrides.AllowExternalIP, newProject.OrgPolicyOverrides.AllowSAKeyCreation, newProject.OrgPolicyOverrides.AllowPublicCloudRun),
		"",
		"> 承認者のレビュー・マージ後に GitHub Actions で Terraform が自動実行されます。",
	}, "\n")

	saveRes, err := s.storage.SaveCatalog(r.Context(), updatedCatalog, SaveOptions{
		ExecutionMode:  mode,
		BranchName:     branchName,
		CommitMessage:  commitMessage,
		PRTitle:        prTitle,
		PRBody:         prBody,
		WorkflowAction: "plan",
	})
	if err != nil {
		log.Printf("[admin-ui] provision save error: %v", err)
		writeError(w, http.StatusInternalServerError, "カタログの保存に失敗しました。", nil)
		return
	}

	if saveRes.PRURL != "" || saveRes.PRNumber != nil {
		newProject.Approval.PRNumber = saveRes.PRNumber
		if saveRes.PRURL != "" {
			newProject.Approval.PRURL = strPtr(saveRes.PRURL)
		}
	}

	approvalNotice := "承認待ち (pending_approval) として projects/catalog.json に登録しました。プロジェクト一覧画面の「承認して実行」ボタンから承認・反映できます。"
	if mode == "git_pr" {
		approvalNotice = "承認待ち (pending_approval) として登録しPRを作成しました。プロジェクト一覧の「承認して実行」ボタンまたはPRマージで Terraform が自動実行されます。"
	}

	nextCommands := []string{"# GitHub PR 上で terraform plan を確認後、承認者がマージすると terraform apply が自動実行されます。"}
	if s.storage.Mode() == "local" {
		nextCommands = []string{
			fmt.Sprintf("git checkout -b %s", branchName),
			"git add projects/catalog.json",
			fmt.Sprintf(`git commit -m "%s"`, commitMessage),
			fmt.Sprintf(`gh pr create --title "%s" --body "承認者のレビュー・マージ後に Terraform が自動実行されます"`, prTitle),
			"# (ローカル検証用) cd terraform/environments/projects && terraform init && terraform plan",
		}
	}

	resp := map[string]any{
		"ok":              true,
		"project":         newProject,
		"mode":            mode,
		"storage_mode":    s.storage.Mode(),
		"logs":            saveRes.Logs,
		"diff":            buildAddedProjectDiff(newProject),
		"next_commands":   nextCommands,
		"approval_notice": approvalNotice,
	}
	if saveRes.PRURL != "" {
		resp["pr_url"] = saveRes.PRURL
	}
	if saveRes.WorkflowURL != "" {
		resp["workflow_url"] = saveRes.WorkflowURL
	}
	if saveRes.Warning != "" {
		resp["warning"] = saveRes.Warning
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *AppServer) handleReview(w http.ResponseWriter, r *http.Request, projectID string) {
	if !gcpProjectIDRegex.MatchString(projectID) {
		writeError(w, http.StatusBadRequest, "不正なプロジェクトIDです。", nil)
		return
	}
	var body struct {
		ReviewDate string `json:"review_date"`
		Mode       string `json:"mode"`
	}
	if status, err := decodeJSONBody(w, r, &body); err != nil {
		writeError(w, status, err.Error(), nil)
		return
	}

	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}
	idx := -1
	for i, p := range catalog.Projects {
		if p.ProjectID == projectID {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("プロジェクト %q が見つかりません。", projectID), nil)
		return
	}
	target := catalog.Projects[idx]
	if target.Status != "active" {
		writeError(w, http.StatusConflict, "クローズ済みまたは未稼働プロジェクトの棚卸し時期は更新できません。", nil)
		return
	}

	nextReviewDate := addMonthsToDate(6, time.Now())
	if dateRegex.MatchString(body.ReviewDate) {
		if _, err := time.Parse("2006-01-02", body.ReviewDate); err == nil {
			nextReviewDate = body.ReviewDate
		}
	}

	target.ReviewDate = nextReviewDate
	actor := extractAuthenticatedEmail(r)
	if actor == "" {
		actor = target.OwnerEmail
	}
	appendAuditLog(&target, "review_extended", actor, nowISO(time.Now()), fmt.Sprintf("棚卸し時期を %s へ延長", nextReviewDate))
	updatedProjects := append([]Project(nil), catalog.Projects...)
	updatedProjects[idx] = target
	updatedCatalog := catalog
	updatedCatalog.Projects = updatedProjects

	mode := "catalog_only"
	if s.storage.Mode() == "github" {
		mode = body.Mode
		if mode == "" {
			mode = "git_pr"
		}
	}
	saveRes, err := s.storage.SaveCatalog(r.Context(), updatedCatalog, SaveOptions{
		ExecutionMode: mode,
		BranchName:    fmt.Sprintf("review/%s-%s", projectID, nextReviewDate),
		CommitMessage: fmt.Sprintf("chore(catalog): extend review date for %s to %s", projectID, nextReviewDate),
		PRTitle:       fmt.Sprintf("[Review] %s 棚卸し完了 (%s へ延長)", projectID, nextReviewDate),
		PRBody:        fmt.Sprintf("プロジェクト `%s` の棚卸しを確認し、次回棚卸し時期を `%s` に延長しました。\n\n承認者のレビュー・マージ後に反映されます。", projectID, nextReviewDate),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "棚卸し時期の保存に失敗しました。", nil)
		return
	}

	approvalNotice := "ローカルの projects/catalog.json の棚卸し時期を更新しました。"
	if s.storage.Mode() == "github" {
		approvalNotice = "棚卸し更新の PR を作成しました。承認者のレビュー・マージ後に反映されます。"
	}

	resp := map[string]any{
		"ok":              true,
		"project":         target,
		"storage_mode":    s.storage.Mode(),
		"logs":            saveRes.Logs,
		"approval_notice": approvalNotice,
	}
	if saveRes.PRURL != "" {
		resp["pr_url"] = saveRes.PRURL
	}
	if saveRes.Warning != "" {
		resp["warning"] = saveRes.Warning
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *AppServer) handleClose(w http.ResponseWriter, r *http.Request, projectID string) {
	if !gcpProjectIDRegex.MatchString(projectID) {
		writeError(w, http.StatusBadRequest, "不正なプロジェクトIDです。", nil)
		return
	}
	var body struct {
		CloseReason string `json:"close_reason"`
		Mode        string `json:"mode"`
	}
	if status, err := decodeJSONBody(w, r, &body); err != nil {
		writeError(w, status, err.Error(), nil)
		return
	}
	closeReason := strings.TrimSpace(body.CloseReason)
	if closeReason == "" || len([]rune(closeReason)) > 500 {
		writeError(w, http.StatusBadRequest, "クローズ理由を入力してください（500文字以内）。", nil)
		return
	}

	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}
	idx := -1
	for i, p := range catalog.Projects {
		if p.ProjectID == projectID {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("プロジェクト %q が見つかりません。", projectID), nil)
		return
	}
	target := catalog.Projects[idx]
	if target.Status != "active" {
		writeError(w, http.StatusConflict, fmt.Sprintf("プロジェクト %q は稼働中 (active) ではないためクローズ申請できません (現在: %s)。", projectID, target.Status), nil)
		return
	}

	requestedAt := nowISO(time.Now())
	requesterEmail := extractAuthenticatedEmail(r)
	if requesterEmail == "" {
		requesterEmail = target.OwnerEmail
	}

	approval := &ApprovalInfo{}
	if target.Approval != nil {
		copied := *target.Approval
		approval = &copied
	}
	approval.RequestedBy = requesterEmail
	approval.RequestedAt = requestedAt
	approval.ApprovedBy = nil
	approval.ApprovedAt = nil
	approval.WorkflowStatus = strPtr("pending_close")

	target.Status = "pending_close"
	target.ClosedAt = nil
	target.CloseReason = strPtr(closeReason)
	target.Approval = approval
	appendAuditLog(&target, "close_requested", requesterEmail, requestedAt, closeReason)

	updatedProjects := append([]Project(nil), catalog.Projects...)
	updatedProjects[idx] = target
	updatedCatalog := catalog
	updatedCatalog.Projects = updatedProjects

	mode := strings.TrimSpace(body.Mode)
	if mode == "" || !slices.Contains(allowedExecutionModes, mode) {
		if s.storage.Mode() == "github" {
			mode = "git_pr"
		} else {
			mode = "catalog_only"
		}
	}

	branchName := "close/" + projectID
	commitMessage := "chore(catalog): request close for " + projectID
	prTitle := fmt.Sprintf("[Close] %s (%s) のクローズ申請", target.ProjectName, projectID)
	prBody := strings.Join([]string{
		"## GCPプロジェクト クローズ承認申請",
		"",
		fmt.Sprintf("- **プロジェクト名**: %s", target.ProjectName),
		fmt.Sprintf("- **プロジェクトID**: `%s`", projectID),
		fmt.Sprintf("- **クローズ申請日時**: %s", requestedAt),
		fmt.Sprintf("- **クローズ理由**: %s", closeReason),
		"",
		"> 管理画面の「クローズ承認」ボタンまたはPRマージにより `status: \"closed\"` へ遷移し、Terraform により削除されます（GCP側で最大30日間の復旧猶予期間あり）。",
	}, "\n")

	saveRes, err := s.storage.SaveCatalog(r.Context(), updatedCatalog, SaveOptions{
		ExecutionMode: mode,
		BranchName:    branchName,
		CommitMessage: commitMessage,
		PRTitle:       prTitle,
		PRBody:        prBody,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "クローズ申請の保存に失敗しました。", nil)
		return
	}

	approvalNotice := "クローズ承認待ち (pending_close) に更新しました。一覧画面の「クローズ承認」ボタンから承認するとクローズが完了します。"
	if mode == "git_pr" {
		approvalNotice = "クローズ承認待ち (pending_close) としてPRを作成しました。一覧画面の「クローズ承認」ボタンから承認・実行できます（承認されるまでGCPプロジェクトは削除されません）。"
	}

	nextCommands := []string{"# 一覧画面の「クローズ承認」ボタンから承認すると Terraform が自動実行されます。"}
	if s.storage.Mode() == "local" {
		nextCommands = []string{
			fmt.Sprintf("git checkout -b %s", branchName),
			"git add projects/catalog.json",
			fmt.Sprintf(`git commit -m "%s"`, commitMessage),
			fmt.Sprintf(`gh pr create --title "%s" --body "クローズ理由: %s"`, prTitle, closeReason),
		}
	}

	resp := map[string]any{
		"ok":              true,
		"project":         target,
		"mode":            mode,
		"storage_mode":    s.storage.Mode(),
		"logs":            saveRes.Logs,
		"diff":            buildCloseProjectDiff(target),
		"approval_notice": approvalNotice,
		"next_commands":   nextCommands,
	}
	if saveRes.PRURL != "" {
		resp["pr_url"] = saveRes.PRURL
	}
	if saveRes.Warning != "" {
		resp["warning"] = saveRes.Warning
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *AppServer) handleApprove(w http.ResponseWriter, r *http.Request, projectID string) {
	if !gcpProjectIDRegex.MatchString(projectID) {
		writeError(w, http.StatusBadRequest, "不正なプロジェクトIDです。", nil)
		return
	}
	var body struct {
		ApproverEmail string `json:"approver_email"`
	}
	if status, err := decodeJSONBody(w, r, &body); err != nil {
		writeError(w, status, err.Error(), nil)
		return
	}
	approverEmail := extractAuthenticatedEmail(r)
	if approverEmail == "" {
		approverEmail = strings.TrimSpace(body.ApproverEmail)
	}
	if !emailRegex.MatchString(approverEmail) {
		writeError(w, http.StatusBadRequest, "承認者のメールアドレスを正しく入力してください。", nil)
		return
	}

	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}
	idx := -1
	for i, p := range catalog.Projects {
		if p.ProjectID == projectID {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("プロジェクト %q が見つかりません。", projectID), nil)
		return
	}
	target := catalog.Projects[idx]
	if target.Status != "pending_approval" && target.Status != "pending_close" {
		writeError(w, http.StatusConflict, fmt.Sprintf("プロジェクト %q は承認待ち状態ではありません (現在: %s)。", projectID, target.Status), nil)
		return
	}

	requesterForSoD := target.RequesterEmail
	if target.Approval != nil && strings.TrimSpace(target.Approval.RequestedBy) != "" {
		requesterForSoD = strings.TrimSpace(target.Approval.RequestedBy)
	}
	if !s.allowSelfApproval && requesterForSoD != "" && strings.EqualFold(approverEmail, requesterForSoD) {
		writeError(w, http.StatusForbidden, "職務分離ポリシーにより、申請者本人は自分の申請を承認できません。", nil)
		return
	}

	ts := nowISO(time.Now())
	isProvisionApproval := target.Status == "pending_approval"
	nextStatus := "closed"
	if isProvisionApproval {
		nextStatus = "active"
	}

	var logs []string
	if s.storage.Mode() == "github" && target.Approval != nil && target.Approval.PRNumber != nil {
		actionWord := "close"
		if isProvisionApproval {
			actionWord = "provision"
		}
		_, mergeLog := s.storage.MergePullRequest(
			r.Context(),
			*target.Approval.PRNumber,
			fmt.Sprintf("approve(%s): %s approved by %s", projectID, actionWord, approverEmail),
		)
		if mergeLog != "" {
			logs = append(logs, mergeLog)
		}
	}

	approval := &ApprovalInfo{}
	if target.Approval != nil {
		copied := *target.Approval
		approval = &copied
	}
	approval.ApprovedBy = strPtr(approverEmail)
	approval.ApprovedAt = strPtr(ts)
	if s.storage.Mode() == "github" {
		approval.WorkflowStatus = strPtr("queued")
	} else {
		approval.WorkflowStatus = strPtr("completed")
	}

	target.Status = nextStatus
	if !isProvisionApproval {
		target.ClosedAt = strPtr(ts)
	}
	target.Approval = approval
	if isProvisionApproval {
		appendAuditLog(&target, "provision_approved", approverEmail, ts, "新規プロビジョニング承認")
	} else {
		appendAuditLog(&target, "close_approved", approverEmail, ts, "クローズ承認")
	}

	updatedProjects := append([]Project(nil), catalog.Projects...)
	updatedProjects[idx] = target
	updatedCatalog := catalog
	updatedCatalog.Projects = updatedProjects

	execMode := "catalog_only"
	if s.storage.Mode() == "github" {
		execMode = "github_actions"
	}
	verb := "close"
	if isProvisionApproval {
		verb = "activate"
	}
	saveRes, err := s.storage.SaveCatalog(r.Context(), updatedCatalog, SaveOptions{
		ExecutionMode:  execMode,
		CommitMessage:  fmt.Sprintf("approve(catalog): %s %s by %s", verb, projectID, approverEmail),
		WorkflowAction: "apply",
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "承認結果の保存に失敗しました。", nil)
		return
	}
	logs = append(logs, saveRes.Logs...)

	var approvalNotice string
	if isProvisionApproval {
		if s.storage.Mode() == "github" {
			approvalNotice = fmt.Sprintf("新規プロビジョニングを承認しました（承認者: %s）。GitHub Actions (terraform apply) を自動起動しました。", approverEmail)
		} else {
			approvalNotice = fmt.Sprintf("新規プロビジョニングを承認し、稼働中 (active) に更新しました（承認者: %s）。", approverEmail)
		}
	} else {
		if s.storage.Mode() == "github" {
			approvalNotice = fmt.Sprintf("クローズを承認しました（承認者: %s）。GitHub Actions (terraform apply) を自動起動しました（GCP側で最大30日間復旧可能）。", approverEmail)
		} else {
			approvalNotice = fmt.Sprintf("クローズを承認し、クローズ済み (closed) に更新しました（承認者: %s）。", approverEmail)
		}
	}

	resp := map[string]any{
		"ok":              true,
		"project":         target,
		"storage_mode":    s.storage.Mode(),
		"logs":            logs,
		"approval_notice": approvalNotice,
	}
	if saveRes.WorkflowURL != "" {
		resp["workflow_url"] = saveRes.WorkflowURL
	}
	if saveRes.Warning != "" {
		resp["warning"] = saveRes.Warning
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *AppServer) handleReject(w http.ResponseWriter, r *http.Request, projectID string) {
	if !gcpProjectIDRegex.MatchString(projectID) {
		writeError(w, http.StatusBadRequest, "不正なプロジェクトIDです。", nil)
		return
	}
	var body struct {
		Reason        string `json:"reason"`
		ApproverEmail string `json:"approver_email"`
	}
	if status, err := decodeJSONBody(w, r, &body); err != nil {
		writeError(w, status, err.Error(), nil)
		return
	}

	catalog, err := s.storage.ReadCatalog(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "カタログの読み込みに失敗しました。", nil)
		return
	}
	idx := -1
	for i, p := range catalog.Projects {
		if p.ProjectID == projectID {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("プロジェクト %q が見つかりません。", projectID), nil)
		return
	}
	target := catalog.Projects[idx]
	if target.Status != "pending_approval" && target.Status != "pending_close" {
		writeError(w, http.StatusConflict, fmt.Sprintf("プロジェクト %q は承認待ち状態ではありません (現在: %s)。", projectID, target.Status), nil)
		return
	}

	ts := nowISO(time.Now())
	approverEmail := strings.TrimSpace(body.ApproverEmail)
	if approverEmail == "" {
		approverEmail = extractAuthenticatedEmail(r)
	}
	isProvisionReject := target.Status == "pending_approval"

	approval := &ApprovalInfo{}
	if target.Approval != nil {
		copied := *target.Approval
		approval = &copied
	}

	if isProvisionReject {
		reason := strings.TrimSpace(body.Reason)
		if reason == "" {
			reason = "承認者により却下"
		}
		target.Status = "rejected"
		target.CloseReason = strPtr(reason)
		if approverEmail != "" {
			approval.ApprovedBy = strPtr(approverEmail)
		}
		approval.ApprovedAt = strPtr(ts)
		approval.WorkflowStatus = strPtr("rejected")
		appendAuditLog(&target, "provision_rejected", approverEmail, ts, reason)
	} else {
		target.Status = "active"
		target.CloseReason = nil
		approval.WorkflowStatus = strPtr("completed")
		appendAuditLog(&target, "close_rejected", approverEmail, ts, "クローズ申請を取消")
	}
	target.Approval = approval

	updatedProjects := append([]Project(nil), catalog.Projects...)
	updatedProjects[idx] = target
	updatedCatalog := catalog
	updatedCatalog.Projects = updatedProjects

	verb := "cancel close for"
	if isProvisionReject {
		verb = "reject"
	}
	saveRes, err := s.storage.SaveCatalog(r.Context(), updatedCatalog, SaveOptions{
		ExecutionMode: "catalog_only",
		CommitMessage: fmt.Sprintf("chore(catalog): %s %s", verb, projectID),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "状態の保存に失敗しました。", nil)
		return
	}

	notice := fmt.Sprintf("プロジェクト %q のクローズ申請を取り消し、稼働中 (active) に戻しました。", projectID)
	if isProvisionReject {
		notice = fmt.Sprintf("プロジェクト %q の申請を却下 (rejected) しました。", projectID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"project":         target,
		"storage_mode":    s.storage.Mode(),
		"logs":            saveRes.Logs,
		"approval_notice": notice,
	})
}
