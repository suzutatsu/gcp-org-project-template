import {
  addMonthsToDate,
  DATE_REGEX,
  EMAIL_REGEX,
  GCP_PROJECT_ID_REGEX,
  suggestProjectId,
} from "./schema.mjs";

const REQUIRED_FIELDS = [
  "project_name",
  "project_id",
  "folder_key",
  "environment",
  "owner_email",
  "requester_email",
  "department",
  "cost_center",
  "purpose",
  "monthly_budget_jpy",
  "review_date",
];

const API_KEYWORDS = [
  { api: "bigquery.googleapis.com", patterns: [/\bbigquery\b/i, /\bbq\b/i, /ビッグクエリ/] },
  {
    api: "storage.googleapis.com",
    patterns: [/\bcloud\s*storage\b/i, /\bgcs\b/i, /storage\.googleapis\.com/i, /クラウドストレージ/],
  },
  { api: "run.googleapis.com", patterns: [/\bcloud\s*run\b/i, /run\.googleapis\.com/i, /クラウドラン/] },
  {
    api: "compute.googleapis.com",
    patterns: [/\bcompute\s*engine\b/i, /\bgce\b/i, /\bvm\b/i, /compute\.googleapis\.com/i],
  },
  {
    api: "container.googleapis.com",
    patterns: [/\bgke\b/i, /\bkubernetes\b/i, /\bk8s\b/i, /container\.googleapis\.com/i],
  },
  {
    api: "sqladmin.googleapis.com",
    patterns: [/\bcloud\s*sql\b/i, /sqladmin\.googleapis\.com/i, /\bpostgres(?:ql)?\b/i, /\bmysql\b/i],
  },
  { api: "pubsub.googleapis.com", patterns: [/\bpub\s*\/?\s*sub\b/i, /pubsub\.googleapis\.com/i] },
  {
    api: "aiplatform.googleapis.com",
    patterns: [/\bvertex\s*ai\b/i, /\bgemini\b/i, /aiplatform\.googleapis\.com/i, /機械学習|生成ai/i],
  },
  { api: "secretmanager.googleapis.com", patterns: [/\bsecret\s*manager\b/i, /secretmanager\.googleapis\.com/i] },
  {
    api: "artifactregistry.googleapis.com",
    patterns: [/\bartifact\s*registry\b/i, /artifactregistry\.googleapis\.com/i, /コンテナレジストリ/],
  },
  {
    api: "cloudfunctions.googleapis.com",
    patterns: [/\bcloud\s*functions\b/i, /cloudfunctions\.googleapis\.com/i],
  },
  { api: "dataflow.googleapis.com", patterns: [/\bdataflow\b/i, /dataflow\.googleapis\.com/i] },
  {
    api: "cloudscheduler.googleapis.com",
    patterns: [/\bcloud\s*scheduler\b/i, /cloudscheduler\.googleapis\.com/i],
  },
  { api: "logging.googleapis.com", patterns: [/\bcloud\s*logging\b/i, /logging\.googleapis\.com/i] },
  { api: "monitoring.googleapis.com", patterns: [/\bcloud\s*monitoring\b/i, /monitoring\.googleapis\.com/i] },
];

function cleanLineValue(raw) {
  return String(raw || "")
    .replace(/^[\s:：\-・*]+/, "")
    .replace(/[\s。、.,]+$/, "")
    .trim();
}

function matchLabeledLine(text, labels) {
  for (const label of labels) {
    const regex = new RegExp(`(?:^|\\n)\\s*(?:[・\\-*■◆●]\\s*)?(?:${label})\\s*[:：]\\s*(.+)`, "i");
    const m = text.match(regex);
    if (m && m[1]) {
      const cleaned = cleanLineValue(m[1]);
      if (cleaned && !/^(未定|不明|なし|tbd|n\/a|-|ー)$/i.test(cleaned)) {
        return cleaned;
      }
    }
  }
  return undefined;
}

function parseBudgetJpy(text) {
  const labeled = matchLabeledLine(text, [
    "月次予算(?:上限)?",
    "月額予算(?:上限)?",
    "予算(?:上限)?",
    "月間予算",
    "monthly\\s*budget",
    "budget",
  ]);
  const target = labeled || text;

  const manMatch = target.match(/([0-9]+(?:\.[0-9]+)?)\s*万(?:円)?/);
  if (manMatch) {
    const val = Math.round(parseFloat(manMatch[1]) * 10000);
    if (val > 0) return val;
  }

  const yenMatch = target.match(/(?:¥|￥|JPY\s*)([0-9,]+)|([0-9,]+)\s*円/i);
  if (yenMatch) {
    const numStr = (yenMatch[1] || yenMatch[2] || "").replace(/,/g, "");
    const val = parseInt(numStr, 10);
    if (!Number.isNaN(val) && val > 0) return val;
  }

  if (labeled) {
    const plainMatch = labeled.match(/([0-9,]+)/);
    if (plainMatch) {
      const val = parseInt(plainMatch[1].replace(/,/g, ""), 10);
      if (!Number.isNaN(val) && val >= 1000) return val;
    }
  }

  return undefined;
}

function parseReviewDate(text, now = new Date()) {
  const labeled = matchLabeledLine(text, [
    "棚卸し(?:時期|予定日|期限|日)?",
    "利用期限",
    "レビュー(?:時期|予定日|日)",
    "review\\s*date",
  ]);
  const target = labeled || text;

  const isoMatch = target.match(/\b(20\d{2})[-/](\d{1,2})[-/](\d{1,2})\b/);
  if (isoMatch) {
    return `${isoMatch[1]}-${isoMatch[2].padStart(2, "0")}-${isoMatch[3].padStart(2, "0")}`;
  }

  const jpMatch = target.match(/(20\d{2})年\s*(\d{1,2})月\s*(\d{1,2})日/);
  if (jpMatch) {
    return `${jpMatch[1]}-${jpMatch[2].padStart(2, "0")}-${jpMatch[3].padStart(2, "0")}`;
  }

  const jpYmMatch = target.match(/(20\d{2})年\s*(\d{1,2})月/);
  if (jpYmMatch && labeled) {
    return `${jpYmMatch[1]}-${jpYmMatch[2].padStart(2, "0")}-01`;
  }

  const relMonths = target.match(/(\d+)\s*(?:ヶ|か|カ)月後/);
  if (relMonths) {
    const n = parseInt(relMonths[1], 10);
    if (n > 0 && n <= 36) return addMonthsToDate(n, now);
  }

  if (/1年後|一年後/.test(target)) {
    return addMonthsToDate(12, now);
  }

  return undefined;
}

function detectEnvironment(text) {
  const labeled = matchLabeledLine(text, ["環境", "environment", "env"]);
  const source = labeled || text;

  if (/\b(?:prod|production)\b|本番/i.test(source)) return "prod";
  if (/\b(?:stg|staging)\b|ステージング/i.test(source)) return "stg";
  if (/\b(?:sandbox|sbx|poc)\b|サンドボックス|技術検証|お試し/i.test(source)) return "sandbox";
  if (/\b(?:test|qa)\b|テスト(?:環境)?|結合テスト/i.test(source)) return "test";
  if (/\b(?:dev|development)\b|開発(?:環境)?/i.test(source)) return "dev";

  return undefined;
}

function detectFolderKey(text, folders, department, env) {
  const labeled = matchLabeledLine(text, ["フォルダ", "folder", "folder_key", "配置先"]);
  const combined = `${labeled || ""} ${department || ""}`.toLowerCase();

  for (const folder of folders) {
    if (
      combined.includes(folder.key.toLowerCase()) ||
      combined.includes(folder.display_name.toLowerCase())
    ) {
      return folder.key;
    }
  }

  const availableKeys = new Set(folders.map((f) => f.key));
  const fullLower = `${labeled || ""} ${department || ""} ${text}`.toLowerCase();

  if (env === "sandbox" && availableKeys.has("sandbox")) {
    return "sandbox";
  }

  const keywordCandidates = [
    { keys: ["sandbox"], pattern: /\bsandbox\b|\bpoc\b|サンドボックス|技術検証|検証用/i },
    {
      keys: ["external"],
      pattern: /\bexternal\b|社外公開|顧客向け|お客様向け|外部公開|エンドユーザー向け|サービス本番/i,
    },
    {
      keys: ["admin"],
      pattern: /\badmin\b|組織管理|共通基盤|情シス|セキュリティ基盤|監査|インフラ管理/i,
    },
    {
      keys: ["internal"],
      pattern: /\binternal\b|社内(?:利用|向け|ツール|分析|業務)|データ分析|開発部|エンジニアリング/i,
    },
  ];

  for (const item of keywordCandidates) {
    if (item.pattern.test(fullLower)) {
      const matchedKey = item.keys.find((k) => availableKeys.has(k));
      if (matchedKey) return matchedKey;
    }
  }

  return undefined;
}

function extractEmails(text) {
  const ownerLine = matchLabeledLine(text, [
    "オーナー(?:メール|email|アドレス)?",
    "責任者(?:メール|email|アドレス)?",
    "管理者(?:メール|email|アドレス)?",
    "owner(?:_email)?",
  ]);
  const requesterLine = matchLabeledLine(text, [
    "申請者(?:メール|email|アドレス)?",
    "依頼者(?:メール|email|アドレス)?",
    "起票者(?:メール|email|アドレス)?",
    "担当者(?:メール|email|アドレス)?",
    "requester(?:_email)?",
  ]);

  const emailFinder = /[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/g;
  let owner_email = ownerLine?.match(emailFinder)?.[0];
  let requester_email = requesterLine?.match(emailFinder)?.[0];

  const allEmails = Array.from(new Set(text.match(emailFinder) || []));
  if (!requester_email && !owner_email && allEmails.length === 1) {
    requester_email = allEmails[0];
  } else if (!owner_email && requester_email && allEmails.length >= 2) {
    owner_email = allEmails.find((e) => e !== requester_email);
  } else if (owner_email && !requester_email && allEmails.length >= 2) {
    requester_email = allEmails.find((e) => e !== owner_email);
  }

  return { owner_email, requester_email };
}

export function extractDeterministic(text, folders, now = new Date()) {
  const extracted = {};

  const projectName = matchLabeledLine(text, [
    "プロジェクト名",
    "案件名",
    "システム名",
    "project\\s*name",
    "project_name",
  ]);
  if (projectName) extracted.project_name = projectName;

  const projectIdRaw = matchLabeledLine(text, [
    "プロジェクトID",
    "希望プロジェクトID",
    "project\\s*id",
    "project_id",
  ]);
  if (projectIdRaw) {
    const token = projectIdRaw.split(/\s+/)[0].toLowerCase();
    if (GCP_PROJECT_ID_REGEX.test(token)) {
      extracted.project_id = token;
    }
  }

  const department = matchLabeledLine(text, [
    "部署(?:名)?",
    "部門(?:名)?",
    "所属(?:部署)?",
    "チーム(?:名)?",
    "department",
  ]);
  if (department) extracted.department = department;

  const costCenterLine = matchLabeledLine(text, [
    "コストセンター",
    "費用負担(?:コード|先)?",
    "課金コード",
    "cost\\s*center",
    "cost_center",
  ]);
  if (costCenterLine) {
    extracted.cost_center = costCenterLine;
  } else {
    const ccMatch = text.match(/\b(CC-[A-Z0-9-]{2,12})\b/i);
    if (ccMatch) extracted.cost_center = ccMatch[1].toUpperCase();
  }

  const environment = detectEnvironment(text);
  if (environment) extracted.environment = environment;

  const folderKey = detectFolderKey(text, folders, department, environment);
  if (folderKey) extracted.folder_key = folderKey;

  const { owner_email, requester_email } = extractEmails(text);
  if (owner_email) extracted.owner_email = owner_email;
  if (requester_email) extracted.requester_email = requester_email;

  const purpose = matchLabeledLine(text, [
    "用途(?:・目的)?",
    "目的",
    "利用目的",
    "背景",
    "概要",
    "purpose",
  ]);
  if (purpose) extracted.purpose = purpose;

  const apis = new Set();
  for (const item of API_KEYWORDS) {
    if (item.patterns.some((re) => re.test(text))) {
      apis.add(item.api);
    }
  }
  const explicitApis = text.match(/[a-z0-9-]+\.googleapis\.com/gi) || [];
  for (const api of explicitApis) {
    apis.add(api.toLowerCase());
  }
  if (apis.size > 0) {
    extracted.apis = Array.from(apis);
  }

  const budget = parseBudgetJpy(text);
  if (budget !== undefined) extracted.monthly_budget_jpy = budget;

  const reviewDate = parseReviewDate(text, now);
  if (reviewDate) extracted.review_date = reviewDate;

  const allowExternalIp =
    /外部\s*ip.*?(?:必要|許可|利用|希望|あり|有効)|external\s*ip.*?(?:need|allow|enable|yes|true)/i.test(text);
  const allowSaKey =
    /(?:サービスアカウントキー|sa\s*キー|sa\s*key).*?(?:必要|許可|発行|作成|希望|あり|有効)/i.test(text);

  if (allowExternalIp || allowSaKey) {
    extracted.org_policy_overrides = {
      allow_external_ip: allowExternalIp,
      allow_sa_key_creation: allowSaKey,
    };
  }

  return extracted;
}

async function extractWithGemini(text, folders, { apiKey, model, fetchImpl }) {
  const folderList = folders.map((f) => `${f.key} (${f.display_name}: ${f.description})`).join(", ");
  const prompt = `You are a GCP organization project provisioning assistant.
Extract structured fields from the user request below into strict JSON.
Only include fields explicitly stated or clearly implied in the text. Omit or set null for any field NOT present (do NOT invent emails, cost centers, budgets, or project IDs).

Available folder_key values: ${folderList}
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
${text}
"""`;

  const endpoint = `https://generativelanguage.googleapis.com/v1beta/models/${encodeURIComponent(
    model
  )}:generateContent?key=${encodeURIComponent(apiKey)}`;

  const res = await fetchImpl(endpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      contents: [{ parts: [{ text: prompt }] }],
      generationConfig: {
        temperature: 0.1,
        responseMimeType: "application/json",
      },
    }),
  });

  if (!res.ok) {
    throw new Error(`Gemini API HTTP ${res.status}`);
  }

  const data = await res.json();
  const rawText = data?.candidates?.[0]?.content?.parts?.[0]?.text;
  if (!rawText) return null;

  const parsed = JSON.parse(rawText);
  const validFolderKeys = new Set(folders.map((f) => f.key));
  const result = {};

  if (typeof parsed.project_name === "string" && parsed.project_name.trim()) {
    result.project_name = parsed.project_name.trim();
  }
  if (typeof parsed.project_id === "string" && GCP_PROJECT_ID_REGEX.test(parsed.project_id.trim())) {
    result.project_id = parsed.project_id.trim();
  }
  if (typeof parsed.folder_key === "string" && validFolderKeys.has(parsed.folder_key)) {
    result.folder_key = parsed.folder_key;
  }
  if (["prod", "stg", "dev", "test", "sandbox"].includes(parsed.environment)) {
    result.environment = parsed.environment;
  }
  if (typeof parsed.owner_email === "string" && EMAIL_REGEX.test(parsed.owner_email.trim())) {
    result.owner_email = parsed.owner_email.trim();
  }
  if (typeof parsed.requester_email === "string" && EMAIL_REGEX.test(parsed.requester_email.trim())) {
    result.requester_email = parsed.requester_email.trim();
  }
  if (typeof parsed.department === "string" && parsed.department.trim()) {
    result.department = parsed.department.trim();
  }
  if (typeof parsed.cost_center === "string" && parsed.cost_center.trim()) {
    result.cost_center = parsed.cost_center.trim();
  }
  if (typeof parsed.purpose === "string" && parsed.purpose.trim()) {
    result.purpose = parsed.purpose.trim();
  }
  if (Array.isArray(parsed.apis)) {
    const validApis = parsed.apis
      .filter((a) => typeof a === "string" && a.endsWith(".googleapis.com"))
      .map((a) => a.toLowerCase());
    if (validApis.length > 0) result.apis = Array.from(new Set(validApis));
  }
  if (typeof parsed.monthly_budget_jpy === "number" && parsed.monthly_budget_jpy > 0) {
    result.monthly_budget_jpy = Math.round(parsed.monthly_budget_jpy);
  }
  if (typeof parsed.review_date === "string" && DATE_REGEX.test(parsed.review_date)) {
    result.review_date = parsed.review_date;
  }
  if (parsed.org_policy_overrides && typeof parsed.org_policy_overrides === "object") {
    result.org_policy_overrides = {
      allow_external_ip: Boolean(parsed.org_policy_overrides.allow_external_ip),
      allow_sa_key_creation: Boolean(parsed.org_policy_overrides.allow_sa_key_creation),
    };
  }

  return result;
}

export async function extractProjectRequest(text, folders, options = {}) {
  const warnings = [];
  const now = options.now || new Date();
  const apiKey = options.geminiApiKey ?? process.env.GEMINI_API_KEY;
  const model = options.geminiModel ?? process.env.GEMINI_MODEL ?? "gemini-2.0-flash";
  const fetchImpl = options.fetchImpl ?? globalThis.fetch;

  const ruleExtracted = extractDeterministic(text, folders, now);
  let extracted = ruleExtracted;
  let method = "rule-based";

  if (apiKey && typeof fetchImpl === "function") {
    try {
      const geminiExtracted = await extractWithGemini(text, folders, { apiKey, model, fetchImpl });
      if (geminiExtracted) {
        extracted = {
          ...ruleExtracted,
          ...geminiExtracted,
          apis: Array.from(new Set([...(ruleExtracted.apis || []), ...(geminiExtracted.apis || [])])),
        };
        if (extracted.apis.length === 0) delete extracted.apis;
        method = "gemini";
      }
    } catch (err) {
      warnings.push(
        `Gemini API呼び出しに失敗したためルールベース抽出にフォールバックしました (${
          err instanceof Error ? err.message : "unknown error"
        })`
      );
    }
  }

  const missing_fields = [];
  for (const field of REQUIRED_FIELDS) {
    const val = extracted[field];
    if (val === undefined || val === null || val === "") {
      missing_fields.push(field);
    }
  }
  if (!extracted.apis || extracted.apis.length === 0) {
    missing_fields.push("apis");
  }

  if (extracted.org_policy_overrides?.allow_external_ip) {
    warnings.push("外部IPアドレス許可（allow_external_ip）の例外申請が検出されました。セキュリティレビューが必要です。");
  }
  if (extracted.org_policy_overrides?.allow_sa_key_creation) {
    warnings.push(
      "サービスアカウントキー作成許可（allow_sa_key_creation）の例外申請が検出されました。Workload Identity の利用を推奨します。"
    );
  }

  const suggested_project_id =
    extracted.project_id ||
    suggestProjectId({
      folder_key: extracted.folder_key,
      project_name: extracted.project_name,
      environment: extracted.environment,
    });

  return {
    extracted,
    missing_fields,
    suggested_project_id,
    method,
    warnings,
  };
}
