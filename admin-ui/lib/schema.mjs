export const GCP_PROJECT_ID_REGEX = /^[a-z][a-z0-9-]{4,28}[a-z0-9]$/;
export const EMAIL_REGEX = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
export const DATE_REGEX = /^\d{4}-\d{2}-\d{2}$/;
export const API_SERVICE_REGEX = /^[a-z0-9][a-z0-9-]*\.googleapis\.com$/;

export const ALLOWED_ENVIRONMENTS = ["prod", "stg", "dev", "test", "sandbox"];
export const ALLOWED_EXECUTION_MODES = ["catalog_only", "git_pr", "github_actions"];
export const ALLOWED_STATUSES = ["pending_approval", "active", "pending_close", "closed", "rejected"];

export const ENVIRONMENT_TAG_MAP = {
  prod: "Production",
  stg: "Staging",
  dev: "Development",
  test: "Test",
  sandbox: "Test",
};

export const DEFAULT_FOLDERS = [
  { key: "internal", display_name: "Internal", description: "社内利用プロジェクト" },
  { key: "external", display_name: "External", description: "社外公開・顧客向けプロジェクト" },
  { key: "sandbox", display_name: "Sandbox", description: "検証・PoC・サンドボックス" },
  { key: "admin", display_name: "Admin", description: "組織管理・共通基盤" },
];

export const COMMON_GCP_APIS = [
  { id: "bigquery.googleapis.com", label: "BigQuery", category: "データ分析" },
  { id: "storage.googleapis.com", label: "Cloud Storage", category: "ストレージ" },
  { id: "run.googleapis.com", label: "Cloud Run", category: "コンピュート" },
  { id: "compute.googleapis.com", label: "Compute Engine", category: "コンピュート" },
  { id: "container.googleapis.com", label: "GKE", category: "コンピュート" },
  { id: "sqladmin.googleapis.com", label: "Cloud SQL", category: "データベース" },
  { id: "pubsub.googleapis.com", label: "Pub/Sub", category: "メッセージング" },
  { id: "aiplatform.googleapis.com", label: "Vertex AI", category: "AI / ML" },
  { id: "secretmanager.googleapis.com", label: "Secret Manager", category: "セキュリティ" },
  { id: "artifactregistry.googleapis.com", label: "Artifact Registry", category: "CI/CD" },
  { id: "cloudfunctions.googleapis.com", label: "Cloud Functions", category: "サーバーレス" },
  { id: "dataflow.googleapis.com", label: "Dataflow", category: "データ分析" },
  { id: "cloudscheduler.googleapis.com", label: "Cloud Scheduler", category: "運用" },
  { id: "logging.googleapis.com", label: "Cloud Logging", category: "運用" },
  { id: "monitoring.googleapis.com", label: "Cloud Monitoring", category: "運用" },
];

export const FIELD_LABELS_JA = {
  project_name: "プロジェクト名",
  project_id: "プロジェクトID",
  folder_key: "フォルダ",
  environment: "環境",
  owner_email: "オーナーEmail",
  requester_email: "申請者Email",
  department: "部署",
  cost_center: "コストセンター",
  purpose: "用途・目的",
  apis: "有効化API",
  monthly_budget_jpy: "月次予算上限 (JPY)",
  review_date: "棚卸し時期",
};

export function addMonthsToDate(months, baseDate = new Date()) {
  const d = new Date(baseDate.getTime());
  d.setMonth(d.getMonth() + months);
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  return `${yyyy}-${mm}-${dd}`;
}

export function getReviewHealth(project, now = new Date()) {
  if (project.status === "closed" || project.status === "rejected" || project.status === "pending_approval") {
    return { status: "closed", daysRemaining: null };
  }
  const todayUtc = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  const parts = String(project.review_date || "").split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => Number.isNaN(n))) {
    return { status: "overdue", daysRemaining: -1 };
  }
  const reviewUtc = Date.UTC(parts[0], parts[1] - 1, parts[2]);
  const diffDays = Math.floor((reviewUtc - todayUtc) / (1000 * 60 * 60 * 24));
  if (diffDays < 0) return { status: "overdue", daysRemaining: diffDays };
  if (diffDays <= 30) return { status: "due_soon", daysRemaining: diffDays };
  return { status: "ok", daysRemaining: diffDays };
}

export function computeCatalogSummary(catalog, now = new Date()) {
  let active = 0;
  let closed = 0;
  let pending_approval = 0;
  let pending_close = 0;
  let rejected = 0;
  let review_overdue = 0;
  let review_due_soon = 0;

  for (const project of catalog.projects || []) {
    if (project.status === "closed") {
      closed += 1;
      continue;
    }
    if (project.status === "rejected") {
      rejected += 1;
      continue;
    }
    if (project.status === "pending_approval") {
      pending_approval += 1;
      continue;
    }
    if (project.status === "pending_close") {
      pending_close += 1;
    } else {
      active += 1;
    }
    const health = getReviewHealth(project, now);
    if (health.status === "overdue") review_overdue += 1;
    else if (health.status === "due_soon") review_due_soon += 1;
  }

  return {
    total: (catalog.projects || []).length,
    active,
    closed,
    pending_approval,
    pending_close,
    pending_total: pending_approval + pending_close,
    rejected,
    review_overdue,
    review_due_soon,
    review_attention: review_overdue + review_due_soon,
  };
}

export function suggestProjectId({ folder_key, project_name, environment }) {
  const folderMap = {
    internal: "int",
    external: "ext",
    sandbox: "sbx",
    admin: "adm",
  };
  const folderPrefix = folder_key
    ? folderMap[folder_key] || String(folder_key).toLowerCase().replace(/[^a-z0-9]/g, "").slice(0, 5)
    : "prj";

  const rawSlug = String(project_name || "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 14)
    .replace(/-+$/, "");

  const envSuffix = ALLOWED_ENVIRONMENTS.includes(environment) ? environment : "dev";
  const middle = rawSlug.length >= 2 ? rawSlug : "app";

  let candidate = `corp-${folderPrefix}-${middle}-${envSuffix}`
    .replace(/-+/g, "-")
    .replace(/^-+|-+$/g, "");

  if (candidate.length > 30) candidate = candidate.slice(0, 30).replace(/-+$/, "");
  if (candidate.length < 6) candidate = `${candidate}-01`;
  if (!/^[a-z]/.test(candidate)) candidate = `p-${candidate}`.slice(0, 30).replace(/-+$/, "");
  if (!/[a-z0-9]$/.test(candidate)) candidate = `${candidate.slice(0, 29)}0`;
  return candidate;
}

export function validateNewProject(input, catalog) {
  const errors = [];
  if (!input || typeof input !== "object") {
    return { valid: false, errors: ["リクエストボディが不正です。"] };
  }

  const project_id = String(input.project_id || "").trim();
  const project_name = String(input.project_name || "").trim();
  const folder_key = String(input.folder_key || "").trim();
  const environment = String(input.environment || "").trim();
  const owner_email = String(input.owner_email || "").trim();
  const requester_email = String(input.requester_email || "").trim();
  const department = String(input.department || "").trim();
  const cost_center = String(input.cost_center || "").trim();
  const purpose = String(input.purpose || "").trim();
  const review_date = String(input.review_date || "").trim();
  const monthly_budget_jpy = Number(input.monthly_budget_jpy);

  if (!project_name || project_name.length > 100) {
    errors.push("プロジェクト名は1〜100文字で入力してください。");
  }
  if (!GCP_PROJECT_ID_REGEX.test(project_id)) {
    errors.push("プロジェクトIDは6〜30文字の小文字英数字とハイフン（先頭は英小文字、末尾は英小文字または数字）で入力してください。");
  } else if ((catalog.projects || []).some((p) => p.project_id === project_id)) {
    errors.push(`プロジェクトID "${project_id}" は既にカタログに存在します。`);
  }

  const validFolderKeys = new Set((catalog.folders || []).map((f) => f.key));
  if (!folder_key || !validFolderKeys.has(folder_key)) {
    errors.push("有効なフォルダを選択してください。");
  }
  if (!ALLOWED_ENVIRONMENTS.includes(environment)) {
    errors.push("環境は prod / stg / dev / test / sandbox のいずれかを選択してください。");
  }
  if (!EMAIL_REGEX.test(owner_email)) {
    errors.push("オーナーEmailの形式が正しくありません。");
  }
  if (!EMAIL_REGEX.test(requester_email)) {
    errors.push("申請者Emailの形式が正しくありません。");
  }
  if (!department || department.length > 100) {
    errors.push("部署を入力してください。");
  }
  if (!cost_center || cost_center.length > 50) {
    errors.push("コストセンターを入力してください。");
  }
  if (!purpose || purpose.length > 500) {
    errors.push("用途・目的を入力してください（500文字以内）。");
  }
  if (!Number.isFinite(monthly_budget_jpy) || monthly_budget_jpy < 0 || monthly_budget_jpy > 100000000) {
    errors.push("月次予算上限は0以上の数値（JPY）で入力してください。");
  }
  if (!DATE_REGEX.test(review_date) || Number.isNaN(Date.parse(review_date))) {
    errors.push("棚卸し時期は YYYY-MM-DD 形式で入力してください。");
  }

  const rawApis = Array.isArray(input.apis) ? input.apis : [];
  const apis = Array.from(
    new Set(
      rawApis
        .map((a) => String(a || "").trim().toLowerCase())
        .filter(Boolean)
    )
  );
  for (const api of apis) {
    if (!API_SERVICE_REGEX.test(api)) {
      errors.push(`API名 "${api}" の形式が不正です（例: bigquery.googleapis.com）。`);
    }
  }

  const overrides = input.org_policy_overrides && typeof input.org_policy_overrides === "object"
    ? {
        allow_external_ip: Boolean(input.org_policy_overrides.allow_external_ip),
        allow_sa_key_creation: Boolean(input.org_policy_overrides.allow_sa_key_creation),
      }
    : {
        allow_external_ip: false,
        allow_sa_key_creation: false,
      };

  if (errors.length > 0) {
    return { valid: false, errors };
  }

  const nowIso = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
  return {
    valid: true,
    errors: [],
    project: {
      project_id,
      project_name,
      folder_key,
      environment,
      owner_email,
      requester_email,
      department,
      cost_center,
      purpose,
      apis,
      monthly_budget_jpy: Math.round(monthly_budget_jpy),
      review_date,
      status: "pending_approval",
      created_at: nowIso,
      closed_at: null,
      close_reason: null,
      org_policy_overrides: overrides,
      approval: {
        requested_by: requester_email,
        requested_at: nowIso,
        approved_by: null,
        approved_at: null,
        pr_number: null,
        pr_url: null,
        workflow_status: "pending_approval",
      },
    },
  };
}
