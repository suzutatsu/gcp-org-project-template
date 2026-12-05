package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type StorageInfo struct {
	Mode         string `json:"mode"`
	Label        string `json:"label"`
	GitHubRepo   string `json:"github_repo,omitempty"`
	GitHubBranch string `json:"github_branch,omitempty"`
	CatalogPath  string `json:"catalog_path"`
}

type SaveOptions struct {
	ExecutionMode  string
	BranchName     string
	CommitMessage  string
	PRTitle        string
	PRBody         string
	WorkflowAction string
}

type SaveResult struct {
	Logs        []string
	PRURL       string
	PRNumber    *int
	WorkflowURL string
	Warning     string
}

type WorkflowRun struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	DisplayTitle string `json:"display_title"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	HTMLURL      string `json:"html_url"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type StorageBackend interface {
	Mode() string
	GetInfo() StorageInfo
	ReadCatalog(ctx context.Context) (Catalog, error)
	SaveCatalog(ctx context.Context, catalog Catalog, opts SaveOptions) (SaveResult, error)
	MergePullRequest(ctx context.Context, prNumber int, commitTitle string) (bool, string)
	ListWorkflowRuns(ctx context.Context, limit int) ([]WorkflowRun, error)
}

func normalizeCatalog(c Catalog) Catalog {
	if c.Version == "" {
		c.Version = "1.0"
	}
	if len(c.Folders) == 0 {
		c.Folders = append([]Folder(nil), defaultFolders...)
	}
	if c.Projects == nil {
		c.Projects = []Project{}
	}
	return c
}

type LocalStorageBackend struct {
	mu          sync.Mutex
	catalogPath string
	repoRoot    string
}

func NewLocalStorageBackend(catalogPath, repoRoot string) *LocalStorageBackend {
	if repoRoot == "" {
		wd, err := os.Getwd()
		if err == nil {
			repoRoot = filepath.Dir(wd)
		} else {
			repoRoot = ".."
		}
	}
	if catalogPath == "" {
		if envPath := strings.TrimSpace(os.Getenv("CATALOG_PATH")); envPath != "" {
			catalogPath = envPath
		} else {
			catalogPath = filepath.Join(repoRoot, "projects", "catalog.json")
		}
	}
	absCatalog, err := filepath.Abs(catalogPath)
	if err == nil {
		catalogPath = absCatalog
	}
	absRoot, err := filepath.Abs(repoRoot)
	if err == nil {
		repoRoot = absRoot
	}
	return &LocalStorageBackend{
		catalogPath: catalogPath,
		repoRoot:    repoRoot,
	}
}

func (b *LocalStorageBackend) Mode() string {
	return "local"
}

func (b *LocalStorageBackend) GetInfo() StorageInfo {
	rel, err := filepath.Rel(b.repoRoot, b.catalogPath)
	if err != nil {
		rel = b.catalogPath
	}
	return StorageInfo{
		Mode:        "local",
		Label:       "Local",
		CatalogPath: filepath.ToSlash(rel),
	}
}

func (b *LocalStorageBackend) ReadCatalog(_ context.Context) (Catalog, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	raw, err := os.ReadFile(b.catalogPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return normalizeCatalog(Catalog{}), nil
		}
		return Catalog{}, err
	}
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		return Catalog{}, err
	}
	return normalizeCatalog(c), nil
}

func (b *LocalStorageBackend) writeCatalogAtomicLocked(catalog Catalog) error {
	dir := filepath.Dir(b.catalogPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpFile, err := os.CreateTemp(dir, ".catalog.*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, b.catalogPath)
}

func (b *LocalStorageBackend) SaveCatalog(ctx context.Context, catalog Catalog, opts SaveOptions) (SaveResult, error) {
	b.mu.Lock()
	err := b.writeCatalogAtomicLocked(catalog)
	b.mu.Unlock()
	if err != nil {
		return SaveResult{}, err
	}

	relPath := b.GetInfo().CatalogPath
	res := SaveResult{
		Logs: []string{fmt.Sprintf("[Local] %s をアトミックに更新しました。", relPath)},
	}

	mode := opts.ExecutionMode
	if mode == "" {
		mode = "catalog_only"
	}

	if mode == "git_pr" {
		branchName := opts.BranchName
		if branchName == "" {
			branchName = fmt.Sprintf("provision/%d", time.Now().Unix())
		}
		commitMsg := opts.CommitMessage
		if commitMsg == "" {
			commitMsg = "chore(catalog): update projects/catalog.json"
		}
		if err := b.runCmd(ctx, "git", "rev-parse", "--is-inside-work-tree"); err != nil {
			res.Warning = fmt.Sprintf("catalog.json は更新済みですが、Gitブランチ/PR作成をスキップしました (%v)", err)
			res.Logs = append(res.Logs, "[Warn] "+res.Warning)
			return res, nil
		}
		if err := b.runCmd(ctx, "git", "checkout", "-b", branchName); err != nil {
			res.Warning = fmt.Sprintf("catalog.json は更新済みですが、Gitブランチ作成をスキップしました (%v)", err)
			res.Logs = append(res.Logs, "[Warn] "+res.Warning)
			return res, nil
		}
		if err := b.runCmd(ctx, "git", "add", b.catalogPath); err != nil {
			res.Warning = fmt.Sprintf("catalog.json は更新済みですが、git add をスキップしました (%v)", err)
			res.Logs = append(res.Logs, "[Warn] "+res.Warning)
			return res, nil
		}
		if err := b.runCmd(ctx, "git", "commit", "-m", commitMsg); err != nil {
			res.Warning = fmt.Sprintf("catalog.json は更新済みですが、git commit をスキップしました (%v)", err)
			res.Logs = append(res.Logs, "[Warn] "+res.Warning)
			return res, nil
		}
		res.Logs = append(res.Logs, fmt.Sprintf("[Git] ブランチ %q にコミットを作成しました。", branchName))

		prTitle := opts.PRTitle
		if prTitle == "" {
			prTitle = commitMsg
		}
		prBody := opts.PRBody
		if prBody == "" {
			prBody = "Updated via GCP Project Admin UI"
		}
		cmd := exec.CommandContext(ctx, "gh", "pr", "create", "--title", prTitle, "--body", prBody)
		cmd.Dir = b.repoRoot
		out, ghErr := cmd.Output()
		if ghErr != nil {
			res.Warning = fmt.Sprintf("ローカルコミットは完了しましたが、gh pr create をスキップしました (%v)", ghErr)
			res.Logs = append(res.Logs, "[Warn] "+res.Warning)
		} else {
			res.PRURL = strings.TrimSpace(string(out))
			res.Logs = append(res.Logs, "[GitHub] Pull Request を作成しました: "+res.PRURL)
		}
	} else if mode == "github_actions" {
		res.Warning = "Localモードのため GitHub Actions は自動起動されませんでした。Cloud Run 等の環境で GITHUB_TOKEN / GITHUB_REPO を設定すると直接トリガーできます。"
		res.Logs = append(res.Logs, "[Info] "+res.Warning)
	}

	return res, nil
}

func (b *LocalStorageBackend) runCmd(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = b.repoRoot
	return cmd.Run()
}

func (b *LocalStorageBackend) MergePullRequest(_ context.Context, _ int, _ string) (bool, string) {
	return false, "[Local] ローカルモードのため PR マージはスキップしました。"
}

func (b *LocalStorageBackend) ListWorkflowRuns(_ context.Context, _ int) ([]WorkflowRun, error) {
	return []WorkflowRun{}, nil
}

type GitHubStorageOptions struct {
	Token        string
	Repo         string
	Branch       string
	CatalogPath  string
	WorkflowFile string
	APIBase      string
	HTTPClient   *http.Client
}

type GitHubStorageBackend struct {
	token        string
	repo         string
	branch       string
	catalogPath  string
	workflowFile string
	apiBase      string
	client       *http.Client
}

type ghAPIError struct {
	Status  int
	Method  string
	APIPath string
	Message string
}

func (e *ghAPIError) Error() string {
	return fmt.Sprintf("GitHub API エラー (%s %s): %s", e.Method, e.APIPath, e.Message)
}

func NewGitHubStorageBackend(opts GitHubStorageOptions) (*GitHubStorageBackend, error) {
	parts := strings.Split(opts.Repo, "/")
	if opts.Token == "" || len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, errors.New("GitHubStorageBackend requires valid token and repo (owner/repo)")
	}
	branch := opts.Branch
	if branch == "" {
		branch = "main"
	}
	catalogPath := opts.CatalogPath
	if catalogPath == "" {
		catalogPath = "projects/catalog.json"
	}
	workflowFile := opts.WorkflowFile
	if workflowFile == "" {
		workflowFile = "terraform-projects.yml"
	}
	apiBase := strings.TrimRight(opts.APIBase, "/")
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	return &GitHubStorageBackend{
		token:        opts.Token,
		repo:         opts.Repo,
		branch:       branch,
		catalogPath:  catalogPath,
		workflowFile: workflowFile,
		apiBase:      apiBase,
		client:       client,
	}, nil
}

func (b *GitHubStorageBackend) Mode() string {
	return "github"
}

func (b *GitHubStorageBackend) GetInfo() StorageInfo {
	return StorageInfo{
		Mode:         "github",
		Label:        "GitHub API",
		GitHubRepo:   b.repo,
		GitHubBranch: b.branch,
		CatalogPath:  b.catalogPath,
	}
}

func (b *GitHubStorageBackend) encodedCatalogPath() string {
	segments := strings.Split(b.catalogPath, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return strings.Join(segments, "/")
}

func (b *GitHubStorageBackend) ghRequest(ctx context.Context, method, apiPath string, body any, out any) (int, error) {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, b.apiBase+apiPath, bodyReader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+b.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "gcp-org-admin-ui")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return resp.StatusCode, nil
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return resp.StatusCode, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &errBody)
		msg := errBody.Message
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return resp.StatusCode, &ghAPIError{
			Status:  resp.StatusCode,
			Method:  method,
			APIPath: apiPath,
			Message: msg,
		}
	}

	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func (b *GitHubStorageBackend) readCatalogWithSHA(ctx context.Context, ref string) (Catalog, string, error) {
	apiPath := fmt.Sprintf("/repos/%s/contents/%s?ref=%s", b.repo, b.encodedCatalogPath(), url.QueryEscape(ref))
	var resp struct {
		SHA     string `json:"sha"`
		Content string `json:"content"`
	}
	_, err := b.ghRequest(ctx, http.MethodGet, apiPath, nil, &resp)
	if err != nil {
		var ghErr *ghAPIError
		if errors.As(err, &ghErr) && ghErr.Status == http.StatusNotFound {
			return normalizeCatalog(Catalog{}), "", nil
		}
		return Catalog{}, "", err
	}

	cleaned := strings.ReplaceAll(resp.Content, "\n", "")
	decoded, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return Catalog{}, "", err
	}
	var c Catalog
	if err := json.Unmarshal(decoded, &c); err != nil {
		return Catalog{}, "", err
	}
	return normalizeCatalog(c), resp.SHA, nil
}

func (b *GitHubStorageBackend) ReadCatalog(ctx context.Context) (Catalog, error) {
	c, _, err := b.readCatalogWithSHA(ctx, b.branch)
	return c, err
}

func (b *GitHubStorageBackend) SaveCatalog(ctx context.Context, catalog Catalog, opts SaveOptions) (SaveResult, error) {
	mode := opts.ExecutionMode
	if mode == "" {
		mode = "catalog_only"
	}
	commitMessage := opts.CommitMessage
	if commitMessage == "" {
		commitMessage = "chore(catalog): update projects/catalog.json"
	}

	jsonBytes, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		return SaveResult{}, err
	}
	jsonBytes = append(jsonBytes, '\n')
	contentB64 := base64.StdEncoding.EncodeToString(jsonBytes)

	_, currentSHA, err := b.readCatalogWithSHA(ctx, b.branch)
	if err != nil {
		return SaveResult{}, err
	}

	encodedPath := b.encodedCatalogPath()
	var res SaveResult

	if mode == "git_pr" {
		branchName := opts.BranchName
		if branchName == "" {
			branchName = fmt.Sprintf("provision/catalog-%d", time.Now().Unix())
		}

		var refData struct {
			Object struct {
				SHA string `json:"sha"`
			} `json:"object"`
		}
		_, err := b.ghRequest(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/git/ref/heads/%s", b.repo, url.PathEscape(b.branch)), nil, &refData)
		if err != nil {
			return SaveResult{}, err
		}
		if refData.Object.SHA == "" {
			return SaveResult{}, fmt.Errorf("ベースブランチ %q のコミットSHAを取得できませんでした。", b.branch)
		}

		_, err = b.ghRequest(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/git/refs", b.repo), map[string]string{
			"ref": "refs/heads/" + branchName,
			"sha": refData.Object.SHA,
		}, nil)
		if err != nil {
			return SaveResult{}, err
		}
		res.Logs = append(res.Logs, fmt.Sprintf("[GitHub API] ブランチ %q を作成しました。", branchName))

		putBody := map[string]string{
			"message": commitMessage,
			"content": contentB64,
			"branch":  branchName,
		}
		if currentSHA != "" {
			putBody["sha"] = currentSHA
		}
		_, err = b.ghRequest(ctx, http.MethodPut, fmt.Sprintf("/repos/%s/contents/%s", b.repo, encodedPath), putBody, nil)
		if err != nil {
			return SaveResult{}, err
		}
		res.Logs = append(res.Logs, fmt.Sprintf("[GitHub API] %s を %q へコミットしました。", b.catalogPath, branchName))

		prTitle := opts.PRTitle
		if prTitle == "" {
			prTitle = commitMessage
		}
		prBody := opts.PRBody
		if prBody == "" {
			prBody = "GCP Project Admin UI から作成された変更です。"
		}
		var prData struct {
			HTMLURL string `json:"html_url"`
			Number  int    `json:"number"`
		}
		_, err = b.ghRequest(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls", b.repo), map[string]string{
			"title": prTitle,
			"head":  branchName,
			"base":  b.branch,
			"body":  prBody,
		}, &prData)
		if err != nil {
			return SaveResult{}, err
		}
		res.PRURL = prData.HTMLURL
		if prData.Number > 0 {
			res.PRNumber = intPtr(prData.Number)
		}
		res.Logs = append(res.Logs, fmt.Sprintf("[GitHub API] Pull Request #%d を作成しました: %s", prData.Number, prData.HTMLURL))
		return res, nil
	}

	putBody := map[string]string{
		"message": commitMessage,
		"content": contentB64,
		"branch":  b.branch,
	}
	if currentSHA != "" {
		putBody["sha"] = currentSHA
	}
	_, err = b.ghRequest(ctx, http.MethodPut, fmt.Sprintf("/repos/%s/contents/%s", b.repo, encodedPath), putBody, nil)
	if err != nil {
		return SaveResult{}, err
	}
	res.Logs = append(res.Logs, fmt.Sprintf("[GitHub API] %s を %q ブランチへ直接コミットしました。", b.catalogPath, b.branch))

	if mode == "github_actions" {
		action := opts.WorkflowAction
		if action == "" {
			action = "plan"
		}
		dispatchPath := fmt.Sprintf("/repos/%s/actions/workflows/%s/dispatches", b.repo, url.PathEscape(b.workflowFile))
		_, wfErr := b.ghRequest(ctx, http.MethodPost, dispatchPath, map[string]any{
			"ref":    b.branch,
			"inputs": map[string]string{"action": action},
		}, nil)
		if wfErr != nil {
			res.Warning = fmt.Sprintf("catalog.json のコミットは成功しましたが、workflow_dispatch の起動に失敗しました (%v)", wfErr)
			res.Logs = append(res.Logs, "[Warn] "+res.Warning)
		} else {
			res.WorkflowURL = fmt.Sprintf("https://github.com/%s/actions/workflows/%s", b.repo, b.workflowFile)
			res.Logs = append(res.Logs, fmt.Sprintf("[GitHub Actions] %s (workflow_dispatch) をトリガーしました。", b.workflowFile))
		}
	}

	return res, nil
}

func (b *GitHubStorageBackend) MergePullRequest(ctx context.Context, prNumber int, commitTitle string) (bool, string) {
	if prNumber <= 0 {
		return false, ""
	}
	if commitTitle == "" {
		commitTitle = fmt.Sprintf("Merge PR #%d", prNumber)
	}
	_, err := b.ghRequest(ctx, http.MethodPut, fmt.Sprintf("/repos/%s/pulls/%d/merge", b.repo, prNumber), map[string]string{
		"commit_title": commitTitle,
		"merge_method": "squash",
	}, nil)
	if err != nil {
		return false, fmt.Sprintf("[Warn] PR #%d のマージをスキップしました (%v)", prNumber, err)
	}
	return true, fmt.Sprintf("[GitHub API] Pull Request #%d をマージしました。", prNumber)
}

func (b *GitHubStorageBackend) ListWorkflowRuns(ctx context.Context, limit int) ([]WorkflowRun, error) {
	if limit <= 0 {
		limit = 10
	}
	apiPath := fmt.Sprintf("/repos/%s/actions/workflows/%s/runs?per_page=%d", b.repo, url.PathEscape(b.workflowFile), limit)
	var data struct {
		WorkflowRuns []WorkflowRun `json:"workflow_runs"`
	}
	_, err := b.ghRequest(ctx, http.MethodGet, apiPath, nil, &data)
	if err != nil {
		return nil, err
	}
	if data.WorkflowRuns == nil {
		return []WorkflowRun{}, nil
	}
	return data.WorkflowRuns, nil
}

func NewStorageBackendFromEnv() (StorageBackend, error) {
	token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	repo := strings.TrimSpace(os.Getenv("GITHUB_REPO"))
	if repo == "" {
		repo = strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY"))
	}
	if token != "" && repo != "" {
		return NewGitHubStorageBackend(GitHubStorageOptions{
			Token:        token,
			Repo:         repo,
			Branch:       strings.TrimSpace(os.Getenv("GITHUB_BRANCH")),
			CatalogPath:  strings.TrimSpace(os.Getenv("GITHUB_CATALOG_PATH")),
			WorkflowFile: strings.TrimSpace(os.Getenv("GITHUB_WORKFLOW_FILE")),
		})
	}
	return NewLocalStorageBackend("", ""), nil
}
