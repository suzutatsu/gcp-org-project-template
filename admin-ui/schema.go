package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	gcpProjectIDRegex = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	emailRegex        = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	dateRegex         = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	apiServiceRegex   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.googleapis\.com$`)
	nonSlugRegex      = regexp.MustCompile(`[^a-z0-9]+`)
	multiDashRegex    = regexp.MustCompile(`-+`)
)

var allowedEnvironments = []string{"prod", "stg", "dev", "test", "sandbox"}
var allowedExecutionModes = []string{"catalog_only", "git_pr", "github_actions"}

var environmentTagMap = map[string]string{
	"prod":    "Production",
	"stg":     "Staging",
	"dev":     "Development",
	"test":    "Test",
	"sandbox": "Test",
}

type Folder struct {
	Key         string `json:"key"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
}

type OrgPolicyOverrides struct {
	AllowExternalIP     bool `json:"allow_external_ip"`
	AllowSAKeyCreation  bool `json:"allow_sa_key_creation"`
	AllowPublicCloudRun bool `json:"allow_public_cloud_run"`
}

type AuditEntry struct {
	Action string `json:"action"`
	Actor  string `json:"actor"`
	At     string `json:"at"`
	Note   string `json:"note"`
}

type ApprovalInfo struct {
	RequestedBy    string  `json:"requested_by"`
	RequestedAt    string  `json:"requested_at"`
	ApprovedBy     *string `json:"approved_by"`
	ApprovedAt     *string `json:"approved_at"`
	PRNumber       *int    `json:"pr_number"`
	PRURL          *string `json:"pr_url"`
	WorkflowStatus *string `json:"workflow_status"`
}

type Project struct {
	ProjectID          string             `json:"project_id"`
	ProjectName        string             `json:"project_name"`
	FolderKey          string             `json:"folder_key"`
	Environment        string             `json:"environment"`
	OwnerEmail         string             `json:"owner_email"`
	RequesterEmail     string             `json:"requester_email"`
	Department         string             `json:"department"`
	CostCenter         string             `json:"cost_center"`
	Purpose            string             `json:"purpose"`
	APIs               []string           `json:"apis"`
	MonthlyBudgetJPY   int                `json:"monthly_budget_jpy"`
	ReviewDate         string             `json:"review_date"`
	Status             string             `json:"status"`
	CreatedAt          string             `json:"created_at"`
	ClosedAt           *string            `json:"closed_at"`
	CloseReason        *string            `json:"close_reason"`
	OrgPolicyOverrides OrgPolicyOverrides `json:"org_policy_overrides"`
	Approval           *ApprovalInfo      `json:"approval,omitempty"`
	AuditLog           []AuditEntry       `json:"audit_log,omitempty"`
}

type Catalog struct {
	Version  string    `json:"version"`
	Folders  []Folder  `json:"folders"`
	Projects []Project `json:"projects"`
}

type CatalogSummary struct {
	Total           int `json:"total"`
	Active          int `json:"active"`
	Closed          int `json:"closed"`
	PendingApproval int `json:"pending_approval"`
	PendingClose    int `json:"pending_close"`
	PendingTotal    int `json:"pending_total"`
	Rejected        int `json:"rejected"`
	ReviewOverdue   int `json:"review_overdue"`
	ReviewDueSoon   int `json:"review_due_soon"`
	ReviewAttention int `json:"review_attention"`
}

type GcpAPIOption struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Category string `json:"category"`
}

type SampleRequest struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Badge       string `json:"badge"`
	Description string `json:"description"`
	Text        string `json:"text"`
}

type NewProjectInput struct {
	ProjectID          string              `json:"project_id"`
	ProjectName        string              `json:"project_name"`
	FolderKey          string              `json:"folder_key"`
	Environment        string              `json:"environment"`
	OwnerEmail         string              `json:"owner_email"`
	RequesterEmail     string              `json:"requester_email"`
	Department         string              `json:"department"`
	CostCenter         string              `json:"cost_center"`
	Purpose            string              `json:"purpose"`
	APIs               []string            `json:"apis"`
	MonthlyBudgetJPY   float64             `json:"monthly_budget_jpy"`
	ReviewDate         string              `json:"review_date"`
	OrgPolicyOverrides *OrgPolicyOverrides `json:"org_policy_overrides"`
}

var defaultFolders = []Folder{
	{Key: "internal", DisplayName: "Internal", Description: "社内利用プロジェクト"},
	{Key: "external", DisplayName: "External", Description: "社外公開・顧客向けプロジェクト"},
	{Key: "sandbox", DisplayName: "Sandbox", Description: "検証・PoC・サンドボックス"},
	{Key: "admin", DisplayName: "Admin", Description: "組織管理・共通基盤"},
}

var commonGcpAPIs = []GcpAPIOption{
	{ID: "bigquery.googleapis.com", Label: "BigQuery", Category: "データ分析"},
	{ID: "storage.googleapis.com", Label: "Cloud Storage", Category: "ストレージ"},
	{ID: "run.googleapis.com", Label: "Cloud Run", Category: "コンピュート"},
	{ID: "compute.googleapis.com", Label: "Compute Engine", Category: "コンピュート"},
	{ID: "container.googleapis.com", Label: "GKE", Category: "コンピュート"},
	{ID: "sqladmin.googleapis.com", Label: "Cloud SQL", Category: "データベース"},
	{ID: "pubsub.googleapis.com", Label: "Pub/Sub", Category: "メッセージング"},
	{ID: "aiplatform.googleapis.com", Label: "Vertex AI", Category: "AI / ML"},
	{ID: "secretmanager.googleapis.com", Label: "Secret Manager", Category: "セキュリティ"},
	{ID: "artifactregistry.googleapis.com", Label: "Artifact Registry", Category: "CI/CD"},
	{ID: "cloudfunctions.googleapis.com", Label: "Cloud Functions", Category: "サーバーレス"},
	{ID: "dataflow.googleapis.com", Label: "Dataflow", Category: "データ分析"},
	{ID: "cloudscheduler.googleapis.com", Label: "Cloud Scheduler", Category: "運用"},
	{ID: "logging.googleapis.com", Label: "Cloud Logging", Category: "運用"},
	{ID: "monitoring.googleapis.com", Label: "Cloud Monitoring", Category: "運用"},
}

var fieldLabelsJA = map[string]string{
	"project_name":       "プロジェクト名",
	"project_id":         "プロジェクトID",
	"folder_key":         "フォルダ",
	"environment":        "環境",
	"owner_email":        "オーナーEmail",
	"requester_email":    "申請者Email",
	"department":         "部署",
	"cost_center":        "コストセンター",
	"purpose":            "用途・目的",
	"apis":               "有効化API",
	"monthly_budget_jpy": "月次予算上限 (JPY)",
	"review_date":        "棚卸し時期",
}

func strPtr(s string) *string {
	return &s
}

func appendAuditLog(p *Project, action, actor, at, note string) {
	if actor == "" {
		actor = "system"
	}
	p.AuditLog = append(p.AuditLog, AuditEntry{
		Action: action,
		Actor:  actor,
		At:     at,
		Note:   note,
	})
}

func intPtr(n int) *int {
	return &n
}

func nowISO(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

func addMonthsToDate(months int, base time.Time) string {
	target := base.AddDate(0, months, 0)
	return target.Format("2006-01-02")
}

func getReviewHealth(p Project, now time.Time) (string, *int) {
	if p.Status == "closed" || p.Status == "rejected" || p.Status == "pending_approval" {
		return "closed", nil
	}
	todayUTC := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	reviewTime, err := time.Parse("2006-01-02", p.ReviewDate)
	if err != nil {
		neg := -1
		return "overdue", &neg
	}
	diffDays := int(reviewTime.Sub(todayUTC).Hours() / 24)
	if diffDays < 0 {
		return "overdue", &diffDays
	}
	if diffDays <= 30 {
		return "due_soon", &diffDays
	}
	return "ok", &diffDays
}

func computeCatalogSummary(catalog Catalog, now time.Time) CatalogSummary {
	var s CatalogSummary
	s.Total = len(catalog.Projects)

	for _, p := range catalog.Projects {
		switch p.Status {
		case "closed":
			s.Closed++
			continue
		case "rejected":
			s.Rejected++
			continue
		case "pending_approval":
			s.PendingApproval++
			continue
		case "pending_close":
			s.PendingClose++
		default:
			s.Active++
		}
		health, _ := getReviewHealth(p, now)
		if health == "overdue" {
			s.ReviewOverdue++
		} else if health == "due_soon" {
			s.ReviewDueSoon++
		}
	}

	s.PendingTotal = s.PendingApproval + s.PendingClose
	s.ReviewAttention = s.ReviewOverdue + s.ReviewDueSoon
	return s
}

func suggestProjectID(folderKey, projectName, environment string) string {
	folderMap := map[string]string{
		"internal": "int",
		"external": "ext",
		"sandbox":  "sbx",
		"admin":    "adm",
	}
	folderPrefix := "prj"
	if folderKey != "" {
		if mapped, ok := folderMap[folderKey]; ok {
			folderPrefix = mapped
		} else {
			cleaned := nonSlugRegex.ReplaceAllString(strings.ToLower(folderKey), "")
			if len(cleaned) > 5 {
				cleaned = cleaned[:5]
			}
			if cleaned != "" {
				folderPrefix = cleaned
			}
		}
	}

	rawSlug := strings.Trim(nonSlugRegex.ReplaceAllString(strings.ToLower(projectName), "-"), "-")
	if len(rawSlug) > 14 {
		rawSlug = strings.TrimRight(rawSlug[:14], "-")
	}
	middle := "app"
	if len(rawSlug) >= 2 {
		middle = rawSlug
	}

	envSuffix := "dev"
	if slices.Contains(allowedEnvironments, environment) {
		envSuffix = environment
	}

	candidate := strings.Trim(multiDashRegex.ReplaceAllString(fmt.Sprintf("corp-%s-%s-%s", folderPrefix, middle, envSuffix), "-"), "-")
	if len(candidate) > 30 {
		candidate = strings.TrimRight(candidate[:30], "-")
	}
	if len(candidate) < 6 {
		candidate += "-01"
	}
	if candidate[0] < 'a' || candidate[0] > 'z' {
		candidate = "p-" + candidate
		if len(candidate) > 30 {
			candidate = strings.TrimRight(candidate[:30], "-")
		}
	}
	last := candidate[len(candidate)-1]
	if !((last >= 'a' && last <= 'z') || (last >= '0' && last <= '9')) {
		if len(candidate) >= 30 {
			candidate = candidate[:29] + "0"
		} else {
			candidate += "0"
		}
	}
	return candidate
}

func validateNewProject(input *NewProjectInput, catalog Catalog, now time.Time) (Project, []string) {
	if input == nil {
		return Project{}, []string{"リクエストボディが不正です。"}
	}

	var errs []string
	projectID := strings.TrimSpace(input.ProjectID)
	projectName := strings.TrimSpace(input.ProjectName)
	folderKey := strings.TrimSpace(input.FolderKey)
	environment := strings.TrimSpace(input.Environment)
	ownerEmail := strings.TrimSpace(input.OwnerEmail)
	requesterEmail := strings.TrimSpace(input.RequesterEmail)
	department := strings.TrimSpace(input.Department)
	costCenter := strings.TrimSpace(input.CostCenter)
	purpose := strings.TrimSpace(input.Purpose)
	reviewDate := strings.TrimSpace(input.ReviewDate)

	if projectName == "" || len([]rune(projectName)) > 100 {
		errs = append(errs, "プロジェクト名は1〜100文字で入力してください。")
	}
	if !gcpProjectIDRegex.MatchString(projectID) {
		errs = append(errs, "プロジェクトIDは6〜30文字の小文字英数字とハイフン（先頭は英小文字、末尾は英小文字または数字）で入力してください。")
	} else {
		for _, existing := range catalog.Projects {
			if existing.ProjectID == projectID {
				errs = append(errs, fmt.Sprintf("プロジェクトID %q は既にカタログに存在します。", projectID))
				break
			}
		}
	}

	folderValid := false
	for _, f := range catalog.Folders {
		if f.Key == folderKey {
			folderValid = true
			break
		}
	}
	if folderKey == "" || !folderValid {
		errs = append(errs, "有効なフォルダを選択してください。")
	}
	if !slices.Contains(allowedEnvironments, environment) {
		errs = append(errs, "環境は prod / stg / dev / test / sandbox のいずれかを選択してください。")
	}
	if !emailRegex.MatchString(ownerEmail) {
		errs = append(errs, "オーナーEmailの形式が正しくありません。")
	}
	if !emailRegex.MatchString(requesterEmail) {
		errs = append(errs, "申請者Emailの形式が正しくありません。")
	}
	if department == "" || len([]rune(department)) > 100 {
		errs = append(errs, "部署を入力してください。")
	}
	if costCenter == "" || len([]rune(costCenter)) > 50 {
		errs = append(errs, "コストセンターを入力してください。")
	}
	if purpose == "" || len([]rune(purpose)) > 500 {
		errs = append(errs, "用途・目的を入力してください（500文字以内）。")
	}
	if math.IsNaN(input.MonthlyBudgetJPY) || math.IsInf(input.MonthlyBudgetJPY, 0) || input.MonthlyBudgetJPY < 0 || input.MonthlyBudgetJPY > 100000000 {
		errs = append(errs, "月次予算上限は0以上の数値（JPY）で入力してください。")
	}
	if !dateRegex.MatchString(reviewDate) {
		errs = append(errs, "棚卸し時期は YYYY-MM-DD 形式で入力してください。")
	} else if _, err := time.Parse("2006-01-02", reviewDate); err != nil {
		errs = append(errs, "棚卸し時期は有効な日付 (YYYY-MM-DD) で入力してください。")
	}

	seenAPI := make(map[string]bool)
	apis := make([]string, 0, len(input.APIs))
	for _, raw := range input.APIs {
		api := strings.ToLower(strings.TrimSpace(raw))
		if api == "" || seenAPI[api] {
			continue
		}
		if !apiServiceRegex.MatchString(api) {
			errs = append(errs, fmt.Sprintf("API名 %q の形式が不正です（例: bigquery.googleapis.com）。", api))
			continue
		}
		seenAPI[api] = true
		apis = append(apis, api)
	}

	var overrides OrgPolicyOverrides
	if input.OrgPolicyOverrides != nil {
		overrides = *input.OrgPolicyOverrides
	}

	if len(errs) > 0 {
		return Project{}, errs
	}

	ts := nowISO(now)
	proj := Project{
		ProjectID:          projectID,
		ProjectName:        projectName,
		FolderKey:          folderKey,
		Environment:        environment,
		OwnerEmail:         ownerEmail,
		RequesterEmail:     requesterEmail,
		Department:         department,
		CostCenter:         costCenter,
		Purpose:            purpose,
		APIs:               apis,
		MonthlyBudgetJPY:   int(math.Round(input.MonthlyBudgetJPY)),
		ReviewDate:         reviewDate,
		Status:             "pending_approval",
		CreatedAt:          ts,
		ClosedAt:           nil,
		CloseReason:        nil,
		OrgPolicyOverrides: overrides,
		Approval: &ApprovalInfo{
			RequestedBy:    requesterEmail,
			RequestedAt:    ts,
			ApprovedBy:     nil,
			ApprovedAt:     nil,
			PRNumber:       nil,
			PRURL:          nil,
			WorkflowStatus: strPtr("pending_approval"),
		},
		AuditLog: []AuditEntry{
			{
				Action: "provision_requested",
				Actor:  requesterEmail,
				At:     ts,
				Note:   "新規プロビジョニング申請",
			},
		},
	}
	return proj, nil
}
