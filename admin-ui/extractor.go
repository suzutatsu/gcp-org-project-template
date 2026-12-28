package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ExtractedFields struct {
	ProjectName        string              `json:"project_name,omitempty"`
	ProjectID          string              `json:"project_id,omitempty"`
	FolderKey          string              `json:"folder_key,omitempty"`
	Environment        string              `json:"environment,omitempty"`
	OwnerEmail         string              `json:"owner_email,omitempty"`
	RequesterEmail     string              `json:"requester_email,omitempty"`
	Department         string              `json:"department,omitempty"`
	CostCenter         string              `json:"cost_center,omitempty"`
	Purpose            string              `json:"purpose,omitempty"`
	APIs               []string            `json:"apis,omitempty"`
	MonthlyBudgetJPY   *int                `json:"monthly_budget_jpy,omitempty"`
	ReviewDate         string              `json:"review_date,omitempty"`
	OrgPolicyOverrides *OrgPolicyOverrides `json:"org_policy_overrides,omitempty"`
}

type ExtractResponse struct {
	Extracted          ExtractedFields `json:"extracted"`
	MissingFields      []string        `json:"missing_fields"`
	SuggestedProjectID string          `json:"suggested_project_id"`
	Method             string          `json:"method"`
	Warnings           []string        `json:"warnings"`
}

type ExtractOptions struct {
	Now          time.Time
	GeminiAPIKey string
	GeminiModel  string
	HTTPClient   *http.Client
}

type apiKeywordRule struct {
	api      string
	patterns []*regexp.Regexp
}

var (
	linePrefixTrimRegex      = regexp.MustCompile(`^[\s:：\-・*]+`)
	lineSuffixTrimRegex      = regexp.MustCompile(`[\s。、.,]+$`)
	placeholderValRegex      = regexp.MustCompile(`(?i)^(未定|不明|なし|tbd|n/a|-|ー)$`)
	budgetManRegex           = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*万(?:円)?`)
	budgetYenRegex           = regexp.MustCompile(`(?i)(?:¥|￥|JPY\s*)([0-9,]+)|([0-9,]+)\s*円`)
	budgetPlainRegex         = regexp.MustCompile(`([0-9,]+)`)
	isoDateMatchRegex        = regexp.MustCompile(`\b(20\d{2})[-/](\d{1,2})[-/](\d{1,2})\b`)
	jpDateMatchRegex         = regexp.MustCompile(`(20\d{2})年\s*(\d{1,2})月\s*(\d{1,2})日`)
	jpYMDateMatchRegex       = regexp.MustCompile(`(20\d{2})年\s*(\d{1,2})月`)
	relMonthsRegex           = regexp.MustCompile(`(\d+)\s*(?:ヶ|か|カ)月後`)
	oneYearLaterRegex        = regexp.MustCompile(`1年後|一年後`)
	envProdRegex             = regexp.MustCompile(`(?i)\b(?:prod|production)\b|本番`)
	envStgRegex              = regexp.MustCompile(`(?i)\b(?:stg|staging)\b|ステージング`)
	envSandboxRegex          = regexp.MustCompile(`(?i)\b(?:sandbox|sbx|poc)\b|サンドボックス|技術検証|お試し`)
	envTestRegex             = regexp.MustCompile(`(?i)\b(?:test|qa)\b|テスト(?:環境)?|結合テスト`)
	envDevRegex              = regexp.MustCompile(`(?i)\b(?:dev|development)\b|開発(?:環境)?`)
	folderSandboxRegex       = regexp.MustCompile(`(?i)\bsandbox\b|\bpoc\b|サンドボックス|技術検証|検証用`)
	folderExternalRegex      = regexp.MustCompile(`(?i)\bexternal\b|社外公開|顧客向け|お客様向け|外部公開|エンドユーザー向け|サービス本番`)
	folderAdminRegex         = regexp.MustCompile(`(?i)\badmin\b|組織管理|共通基盤|情シス|セキュリティ基盤|監査|インフラ管理`)
	folderInternalRegex      = regexp.MustCompile(`(?i)\binternal\b|社内(?:利用|向け|ツール|分析|業務)|データ分析|開発部|エンジニアリング`)
	emailFinderRegex         = regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
	costCenterCodeRegex      = regexp.MustCompile(`(?i)\b(CC-[A-Z0-9-]{2,12})\b`)
	explicitAPIRegex         = regexp.MustCompile(`(?i)[a-z0-9-]+\.googleapis\.com`)
	allowExternalIPRegex     = regexp.MustCompile(`(?i)外部\s*ip.*?(?:必要|許可|利用|希望|あり|有効)|external\s*ip.*?(?:need|allow|enable|yes|true)`)
	allowSAKeyRegex          = regexp.MustCompile(`(?i)(?:サービスアカウントキー|sa\s*キー|sa\s*key).*?(?:必要|許可|発行|作成|希望|あり|有効)`)
	allowPublicCloudRunRegex = regexp.MustCompile(`(?i)cloud\s*run.*?(?:外部公開|直接公開|一般公開|パブリック公開)|allow_public_cloud_run`)
)

var apiKeywordRules = []apiKeywordRule{
	{api: "bigquery.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bbigquery\b`), regexp.MustCompile(`(?i)\bbq\b`), regexp.MustCompile(`ビッグクエリ`)}},
	{api: "storage.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*storage\b`), regexp.MustCompile(`(?i)\bgcs\b`), regexp.MustCompile(`(?i)storage\.googleapis\.com`), regexp.MustCompile(`クラウドストレージ`)}},
	{api: "run.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*run\b`), regexp.MustCompile(`(?i)run\.googleapis\.com`), regexp.MustCompile(`クラウドラン`)}},
	{api: "compute.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcompute\s*engine\b`), regexp.MustCompile(`(?i)\bgce\b`), regexp.MustCompile(`(?i)\bvm\b`), regexp.MustCompile(`(?i)compute\.googleapis\.com`)}},
	{api: "container.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bgke\b`), regexp.MustCompile(`(?i)\bkubernetes\b`), regexp.MustCompile(`(?i)\bk8s\b`), regexp.MustCompile(`(?i)container\.googleapis\.com`)}},
	{api: "sqladmin.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*sql\b`), regexp.MustCompile(`(?i)sqladmin\.googleapis\.com`), regexp.MustCompile(`(?i)\bpostgres(?:ql)?\b`), regexp.MustCompile(`(?i)\bmysql\b`)}},
	{api: "pubsub.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bpub\s*/?\s*sub\b`), regexp.MustCompile(`(?i)pubsub\.googleapis\.com`)}},
	{api: "aiplatform.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bvertex\s*ai\b`), regexp.MustCompile(`(?i)\bgemini\b`), regexp.MustCompile(`(?i)aiplatform\.googleapis\.com`), regexp.MustCompile(`(?i)機械学習|生成ai`)}},
	{api: "secretmanager.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bsecret\s*manager\b`), regexp.MustCompile(`(?i)secretmanager\.googleapis\.com`)}},
	{api: "artifactregistry.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bartifact\s*registry\b`), regexp.MustCompile(`(?i)artifactregistry\.googleapis\.com`), regexp.MustCompile(`コンテナレジストリ`)}},
	{api: "cloudfunctions.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*functions\b`), regexp.MustCompile(`(?i)cloudfunctions\.googleapis\.com`)}},
	{api: "dataflow.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bdataflow\b`), regexp.MustCompile(`(?i)dataflow\.googleapis\.com`)}},
	{api: "cloudscheduler.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*scheduler\b`), regexp.MustCompile(`(?i)cloudscheduler\.googleapis\.com`)}},
	{api: "logging.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*logging\b`), regexp.MustCompile(`(?i)logging\.googleapis\.com`)}},
	{api: "monitoring.googleapis.com", patterns: []*regexp.Regexp{regexp.MustCompile(`(?i)\bcloud\s*monitoring\b`), regexp.MustCompile(`(?i)monitoring\.googleapis\.com`)}},
}

func cleanLineValue(raw string) string {
	s := linePrefixTrimRegex.ReplaceAllString(raw, "")
	s = lineSuffixTrimRegex.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func matchLabeledLine(text string, labels []string) string {
	for _, label := range labels {
		re := regexp.MustCompile(`(?im)^\s*(?:[・\-*■◆●]\s*)?(?:` + label + `)\s*[:：]\s*(.+)$`)
		m := re.FindStringSubmatch(text)
		if len(m) > 1 {
			cleaned := cleanLineValue(m[1])
			if cleaned != "" && !placeholderValRegex.MatchString(cleaned) {
				return cleaned
			}
		}
	}
	return ""
}

func parseBudgetJPY(text string) *int {
	labeled := matchLabeledLine(text, []string{
		`月次予算(?:上限)?`,
		`月額予算(?:上限)?`,
		`予算(?:上限)?`,
		`月間予算`,
		`monthly\s*budget`,
		`budget`,
	})
	target := text
	if labeled != "" {
		target = labeled
	}

	if m := budgetManRegex.FindStringSubmatch(target); len(m) > 1 {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil && f > 0 {
			val := int(math.Round(f * 10000))
			return &val
		}
	}

	if m := budgetYenRegex.FindStringSubmatch(target); len(m) > 2 {
		numStr := m[1]
		if numStr == "" {
			numStr = m[2]
		}
		numStr = strings.ReplaceAll(numStr, ",", "")
		if val, err := strconv.Atoi(numStr); err == nil && val > 0 {
			return &val
		}
	}

	if labeled != "" {
		if m := budgetPlainRegex.FindStringSubmatch(labeled); len(m) > 1 {
			numStr := strings.ReplaceAll(m[1], ",", "")
			if val, err := strconv.Atoi(numStr); err == nil && val >= 1000 {
				return &val
			}
		}
	}

	return nil
}

func parseReviewDate(text string, now time.Time) string {
	labeled := matchLabeledLine(text, []string{
		`棚卸し(?:時期|予定日|期限|日)?`,
		`利用期限`,
		`レビュー(?:時期|予定日|日)`,
		`review\s*date`,
	})
	target := text
	if labeled != "" {
		target = labeled
	}

	if m := isoDateMatchRegex.FindStringSubmatch(target); len(m) == 4 {
		return fmt.Sprintf("%s-%02s-%02s", m[1], m[2], m[3])
	}
	if m := jpDateMatchRegex.FindStringSubmatch(target); len(m) == 4 {
		return fmt.Sprintf("%s-%02s-%02s", m[1], m[2], m[3])
	}
	if labeled != "" {
		if m := jpYMDateMatchRegex.FindStringSubmatch(target); len(m) == 3 {
			return fmt.Sprintf("%s-%02s-01", m[1], m[2])
		}
	}
	if m := relMonthsRegex.FindStringSubmatch(target); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 36 {
			return addMonthsToDate(n, now)
		}
	}
	if oneYearLaterRegex.MatchString(target) {
		return addMonthsToDate(12, now)
	}
	return ""
}

func detectEnvironment(text string) string {
	labeled := matchLabeledLine(text, []string{`環境`, `environment`, `env`})
	source := text
	if labeled != "" {
		source = labeled
	}

	if envProdRegex.MatchString(source) {
		return "prod"
	}
	if envStgRegex.MatchString(source) {
		return "stg"
	}
	if envSandboxRegex.MatchString(source) {
		return "sandbox"
	}
	if envTestRegex.MatchString(source) {
		return "test"
	}
	if envDevRegex.MatchString(source) {
		return "dev"
	}
	return ""
}

func detectFolderKey(text string, folders []Folder, department, env string) string {
	labeled := matchLabeledLine(text, []string{`フォルダ`, `folder`, `folder_key`, `配置先`})
	combined := strings.ToLower(labeled + " " + department)

	for _, f := range folders {
		if strings.Contains(combined, strings.ToLower(f.Key)) ||
			strings.Contains(combined, strings.ToLower(f.DisplayName)) {
			return f.Key
		}
	}

	available := make(map[string]bool, len(folders))
	for _, f := range folders {
		available[f.Key] = true
	}

	if env == "sandbox" && available["sandbox"] {
		return "sandbox"
	}

	fullLower := strings.ToLower(labeled + " " + department + " " + text)
	candidates := []struct {
		key     string
		pattern *regexp.Regexp
	}{
		{key: "sandbox", pattern: folderSandboxRegex},
		{key: "external", pattern: folderExternalRegex},
		{key: "admin", pattern: folderAdminRegex},
		{key: "internal", pattern: folderInternalRegex},
	}

	for _, c := range candidates {
		if available[c.key] && c.pattern.MatchString(fullLower) {
			return c.key
		}
	}
	return ""
}

func extractEmails(text string) (string, string) {
	ownerLine := matchLabeledLine(text, []string{
		`オーナー(?:メール|email|アドレス)?`,
		`責任者(?:メール|email|アドレス)?`,
		`管理者(?:メール|email|アドレス)?`,
		`owner(?:_email)?`,
	})
	requesterLine := matchLabeledLine(text, []string{
		`申請者(?:メール|email|アドレス)?`,
		`依頼者(?:メール|email|アドレス)?`,
		`起票者(?:メール|email|アドレス)?`,
		`担当者(?:メール|email|アドレス)?`,
		`requester(?:_email)?`,
	})

	ownerEmail := emailFinderRegex.FindString(ownerLine)
	requesterEmail := emailFinderRegex.FindString(requesterLine)

	seen := make(map[string]bool)
	var allEmails []string
	for _, e := range emailFinderRegex.FindAllString(text, -1) {
		if !seen[e] {
			seen[e] = true
			allEmails = append(allEmails, e)
		}
	}

	if requesterEmail == "" && ownerEmail == "" && len(allEmails) == 1 {
		requesterEmail = allEmails[0]
	} else if ownerEmail == "" && requesterEmail != "" && len(allEmails) >= 2 {
		for _, e := range allEmails {
			if e != requesterEmail {
				ownerEmail = e
				break
			}
		}
	} else if ownerEmail != "" && requesterEmail == "" && len(allEmails) >= 2 {
		for _, e := range allEmails {
			if e != ownerEmail {
				requesterEmail = e
				break
			}
		}
	}

	return ownerEmail, requesterEmail
}

func extractDeterministic(text string, folders []Folder, now time.Time) ExtractedFields {
	var ex ExtractedFields

	if v := matchLabeledLine(text, []string{`プロジェクト名`, `案件名`, `システム名`, `project\s*name`, `project_name`}); v != "" {
		ex.ProjectName = v
	}

	if v := matchLabeledLine(text, []string{`プロジェクトID`, `希望プロジェクトID`, `project\s*id`, `project_id`}); v != "" {
		fields := strings.Fields(v)
		if len(fields) > 0 {
			token := strings.ToLower(fields[0])
			if gcpProjectIDRegex.MatchString(token) {
				ex.ProjectID = token
			}
		}
	}

	if v := matchLabeledLine(text, []string{`部署(?:名)?`, `部門(?:名)?`, `所属(?:部署)?`, `チーム(?:名)?`, `department`}); v != "" {
		ex.Department = v
	}

	if v := matchLabeledLine(text, []string{`コストセンター`, `費用負担(?:コード|先)?`, `課金コード`, `cost\s*center`, `cost_center`}); v != "" {
		ex.CostCenter = v
	} else if m := costCenterCodeRegex.FindStringSubmatch(text); len(m) > 1 {
		ex.CostCenter = strings.ToUpper(m[1])
	}

	ex.Environment = detectEnvironment(text)
	ex.FolderKey = detectFolderKey(text, folders, ex.Department, ex.Environment)
	ex.OwnerEmail, ex.RequesterEmail = extractEmails(text)

	if v := matchLabeledLine(text, []string{`用途(?:・目的)?`, `目的`, `利用目的`, `背景`, `概要`, `purpose`}); v != "" {
		ex.Purpose = v
	}

	apiSet := make(map[string]bool)
	var apis []string
	for _, rule := range apiKeywordRules {
		for _, re := range rule.patterns {
			if re.MatchString(text) {
				if !apiSet[rule.api] {
					apiSet[rule.api] = true
					apis = append(apis, rule.api)
				}
				break
			}
		}
	}
	for _, explicit := range explicitAPIRegex.FindAllString(text, -1) {
		low := strings.ToLower(explicit)
		if !apiSet[low] {
			apiSet[low] = true
			apis = append(apis, low)
		}
	}
	if len(apis) > 0 {
		ex.APIs = apis
	}

	ex.MonthlyBudgetJPY = parseBudgetJPY(text)
	ex.ReviewDate = parseReviewDate(text, now)

	allowExtIP := allowExternalIPRegex.MatchString(text)
	allowSAKey := allowSAKeyRegex.MatchString(text)
	allowPublicRun := allowPublicCloudRunRegex.MatchString(text)
	if allowExtIP || allowSAKey || allowPublicRun {
		ex.OrgPolicyOverrides = &OrgPolicyOverrides{
			AllowExternalIP:     allowExtIP,
			AllowSAKeyCreation:  allowSAKey,
			AllowPublicCloudRun: allowPublicRun,
		}
	}

	return ex
}

func extractWithGemini(ctx context.Context, text string, folders []Folder, opts ExtractOptions) (*ExtractedFields, error) {
	model := opts.GeminiModel
	if model == "" {
		model = "gemini-2.0-flash"
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	var folderParts []string
	for _, f := range folders {
		folderParts = append(folderParts, fmt.Sprintf("%s (%s: %s)", f.Key, f.DisplayName, f.Description))
	}

	prompt := fmt.Sprintf(`You are a GCP organization project provisioning assistant.
Extract structured fields from the user request below into strict JSON.
Only include fields explicitly stated or clearly implied in the text. Omit or set null for any field NOT present.

Available folder_key values: %s
Allowed environment values: "prod", "stg", "dev", "test", "sandbox"

Return a JSON object with optional keys:
- project_name (string | null)
- project_id (string | null, ^[a-z][a-z0-9-]{4,28}[a-z0-9]$)
- folder_key (string | null)
- environment ("prod" | "stg" | "dev" | "test" | "sandbox" | null)
- owner_email (string | null)
- requester_email (string | null)
- department (string | null)
- cost_center (string | null)
- purpose (string | null)
- apis (string[] of *.googleapis.com)
- monthly_budget_jpy (number | null)
- review_date (string | null, YYYY-MM-DD)
- org_policy_overrides ({ allow_external_ip?: boolean, allow_sa_key_creation?: boolean } | null)

User request:
"""
%s
"""`, strings.Join(folderParts, ", "), text)

	endpoint := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		url.PathEscape(model),
		url.QueryEscape(opts.GeminiAPIKey),
	)

	reqPayload := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]string{{"text": prompt}}},
		},
		"generationConfig": map[string]any{
			"temperature":      0.1,
			"responseMimeType": "application/json",
		},
	}
	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Gemini API HTTP %d", resp.StatusCode)
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, err
	}

	var envelope struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Candidates) == 0 || len(envelope.Candidates[0].Content.Parts) == 0 {
		return nil, nil
	}

	var raw ExtractedFields
	if err := json.Unmarshal([]byte(envelope.Candidates[0].Content.Parts[0].Text), &raw); err != nil {
		return nil, err
	}

	validFolders := make(map[string]bool, len(folders))
	for _, f := range folders {
		validFolders[f.Key] = true
	}

	var cleaned ExtractedFields
	cleaned.ProjectName = strings.TrimSpace(raw.ProjectName)
	if gcpProjectIDRegex.MatchString(strings.TrimSpace(raw.ProjectID)) {
		cleaned.ProjectID = strings.TrimSpace(raw.ProjectID)
	}
	if validFolders[raw.FolderKey] {
		cleaned.FolderKey = raw.FolderKey
	}
	if slices.Contains(allowedEnvironments, raw.Environment) {
		cleaned.Environment = raw.Environment
	}
	if emailRegex.MatchString(strings.TrimSpace(raw.OwnerEmail)) {
		cleaned.OwnerEmail = strings.TrimSpace(raw.OwnerEmail)
	}
	if emailRegex.MatchString(strings.TrimSpace(raw.RequesterEmail)) {
		cleaned.RequesterEmail = strings.TrimSpace(raw.RequesterEmail)
	}
	cleaned.Department = strings.TrimSpace(raw.Department)
	cleaned.CostCenter = strings.TrimSpace(raw.CostCenter)
	cleaned.Purpose = strings.TrimSpace(raw.Purpose)
	for _, a := range raw.APIs {
		low := strings.ToLower(strings.TrimSpace(a))
		if apiServiceRegex.MatchString(low) && !slices.Contains(cleaned.APIs, low) {
			cleaned.APIs = append(cleaned.APIs, low)
		}
	}
	if raw.MonthlyBudgetJPY != nil && *raw.MonthlyBudgetJPY > 0 {
		val := *raw.MonthlyBudgetJPY
		cleaned.MonthlyBudgetJPY = &val
	}
	if dateRegex.MatchString(raw.ReviewDate) {
		cleaned.ReviewDate = raw.ReviewDate
	}
	if raw.OrgPolicyOverrides != nil {
		ov := *raw.OrgPolicyOverrides
		cleaned.OrgPolicyOverrides = &ov
	}
	return &cleaned, nil
}

func mergeExtracted(base, override ExtractedFields) ExtractedFields {
	out := base
	if override.ProjectName != "" {
		out.ProjectName = override.ProjectName
	}
	if override.ProjectID != "" {
		out.ProjectID = override.ProjectID
	}
	if override.FolderKey != "" {
		out.FolderKey = override.FolderKey
	}
	if override.Environment != "" {
		out.Environment = override.Environment
	}
	if override.OwnerEmail != "" {
		out.OwnerEmail = override.OwnerEmail
	}
	if override.RequesterEmail != "" {
		out.RequesterEmail = override.RequesterEmail
	}
	if override.Department != "" {
		out.Department = override.Department
	}
	if override.CostCenter != "" {
		out.CostCenter = override.CostCenter
	}
	if override.Purpose != "" {
		out.Purpose = override.Purpose
	}
	for _, api := range override.APIs {
		if !slices.Contains(out.APIs, api) {
			out.APIs = append(out.APIs, api)
		}
	}
	if override.MonthlyBudgetJPY != nil {
		out.MonthlyBudgetJPY = override.MonthlyBudgetJPY
	}
	if override.ReviewDate != "" {
		out.ReviewDate = override.ReviewDate
	}
	if override.OrgPolicyOverrides != nil {
		out.OrgPolicyOverrides = override.OrgPolicyOverrides
	}
	return out
}

func extractProjectRequest(ctx context.Context, text string, folders []Folder, opts ExtractOptions) ExtractResponse {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	warnings := make([]string, 0)
	extracted := extractDeterministic(text, folders, now)
	method := "rule-based"

	if opts.GeminiAPIKey != "" {
		geminiRes, err := extractWithGemini(ctx, text, folders, opts)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Gemini API呼び出しに失敗したためルールベース抽出にフォールバックしました (%v)", err))
		} else if geminiRes != nil {
			extracted = mergeExtracted(extracted, *geminiRes)
			method = "gemini"
		}
	}

	missing := make([]string, 0)
	if extracted.ProjectName == "" {
		missing = append(missing, "project_name")
	}
	if extracted.ProjectID == "" {
		missing = append(missing, "project_id")
	}
	if extracted.FolderKey == "" {
		missing = append(missing, "folder_key")
	}
	if extracted.Environment == "" {
		missing = append(missing, "environment")
	}
	if extracted.OwnerEmail == "" {
		missing = append(missing, "owner_email")
	}
	if extracted.RequesterEmail == "" {
		missing = append(missing, "requester_email")
	}
	if extracted.Department == "" {
		missing = append(missing, "department")
	}
	if extracted.CostCenter == "" {
		missing = append(missing, "cost_center")
	}
	if extracted.Purpose == "" {
		missing = append(missing, "purpose")
	}
	if extracted.MonthlyBudgetJPY == nil {
		missing = append(missing, "monthly_budget_jpy")
	}
	if extracted.ReviewDate == "" {
		missing = append(missing, "review_date")
	}
	if len(extracted.APIs) == 0 {
		missing = append(missing, "apis")
	}

	if extracted.OrgPolicyOverrides != nil {
		if extracted.OrgPolicyOverrides.AllowExternalIP {
			warnings = append(warnings, "外部IPアドレス許可（allow_external_ip）の例外申請が検出されました。セキュリティレビューが必要です。")
		}
		if extracted.OrgPolicyOverrides.AllowSAKeyCreation {
			warnings = append(warnings, "サービスアカウントキー作成許可（allow_sa_key_creation）の例外申請が検出されました。Workload Identity の利用を推奨します。")
		}
		if extracted.OrgPolicyOverrides.AllowPublicCloudRun {
			warnings = append(warnings, "Cloud Run 外部直接公開許可（allow_public_cloud_run）の例外申請が検出されました。Cloud Load Balancing + Cloud Armor 経由の公開を推奨します。")
		}
	}

	suggestedID := extracted.ProjectID
	if suggestedID == "" {
		suggestedID = suggestProjectID(extracted.FolderKey, extracted.ProjectName, extracted.Environment)
	}

	return ExtractResponse{
		Extracted:          extracted,
		MissingFields:      missing,
		SuggestedProjectID: suggestedID,
		Method:             method,
		Warnings:           warnings,
	}
}
