const GCP_PROJECT_ID_REGEX = /^[a-z][a-z0-9-]{4,28}[a-z0-9]$/;

const ENV_META = {
  prod: { tag: "Production", label: "PROD / Production", pillClass: "pill pill-red" },
  stg: { tag: "Staging", label: "STG / Staging", pillClass: "pill pill-amber" },
  dev: { tag: "Development", label: "DEV / Development", pillClass: "pill pill-blue" },
  test: { tag: "Test", label: "TEST / Test", pillClass: "pill pill-purple" },
  sandbox: { tag: "Test", label: "SANDBOX / Test", pillClass: "pill pill-slate" },
};

const state = {
  route: window.location.pathname === "/projects" ? "/projects" : "/",
  folders: [],
  projects: [],
  summary: {
    total: 0,
    active: 0,
    closed: 0,
    pending_approval: 0,
    pending_close: 0,
    pending_total: 0,
    rejected: 0,
    review_overdue: 0,
    review_due_soon: 0,
    review_attention: 0,
  },
  storage: { mode: "local", label: "Local", catalog_path: "projects/catalog.json" },
  currentUserEmail: "",
  allowSelfApproval: false,
  workflowRuns: [],
  geminiEnabled: false,
  samples: [],
  commonApis: [],
  fieldLabels: {},
  selectedApis: new Set(["bigquery.googleapis.com", "storage.googleapis.com"]),
  missingFields: new Set(),
  userEditedBudget: false,
  userEditedReviewDate: false,
  closeTarget: null,
  approveTarget: null,
  lastCommands: [],
};

function $(id) {
  return document.getElementById(id);
}

function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [key, val] of Object.entries(attrs)) {
    if (val === undefined || val === null || val === false) continue;
    if (key === "className") node.className = val;
    else if (key === "text") node.textContent = String(val);
    else if (key === "disabled") node.disabled = Boolean(val);
    else if (key.startsWith("on") && typeof val === "function") {
      node.addEventListener(key.slice(2).toLowerCase(), val);
    } else {
      node.setAttribute(key, String(val));
    }
  }
  for (const child of children) {
    if (child === null || child === undefined || child === false) continue;
    if (typeof child === "string") node.appendChild(document.createTextNode(child));
    else node.appendChild(child);
  }
  return node;
}

function addMonths(months) {
  const d = new Date();
  d.setMonth(d.getMonth() + months);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function formatJpy(amount) {
  return new Intl.NumberFormat("ja-JP", {
    style: "currency",
    currency: "JPY",
    maximumFractionDigits: 0,
  }).format(Number(amount) || 0);
}

function getReviewHealth(project) {
  if (project.status === "closed" || project.status === "rejected" || project.status === "pending_approval") {
    return { status: "closed", daysRemaining: null };
  }
  const now = new Date();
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

function suggestProjectId({ folder_key, project_name, environment }) {
  const folderMap = {
    internal: "int",
    external: "ext",
    sandbox: "sbx",
    admin: "adm",
  };
  const prefix = folder_key ? folderMap[folder_key] || folder_key.slice(0, 4) : "prj";
  const slug = String(project_name || "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 14)
    .replace(/-+$/, "");
  const env = environment || "dev";
  let candidate = `corp-${prefix}-${slug.length >= 2 ? slug : "app"}-${env}`.replace(/-+/g, "-");
  if (candidate.length > 30) candidate = candidate.slice(0, 30).replace(/-+$/, "");
  if (candidate.length < 6) candidate = `${candidate}-01`;
  return candidate;
}

function showToast(message, isError = false) {
  const container = $("toast-container");
  const toast = el("div", {
    className: isError ? "toast toast-error" : "toast",
    text: message,
  });
  container.appendChild(toast);
  window.setTimeout(() => {
    toast.remove();
  }, 4200);
}

async function apiJson(url, options = {}) {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `HTTP ${res.status}`);
    err.details = data.details;
    throw err;
  }
  return data;
}

function navigate(route, push = true) {
  state.route = route === "/projects" ? "/projects" : "/";
  if (push && window.location.pathname !== state.route) {
    window.history.pushState({}, "", state.route);
  }
  const isProjects = state.route === "/projects";
  $("screen-provision").classList.toggle("hidden", isProjects);
  $("screen-projects").classList.toggle("hidden", !isProjects);

  document.querySelectorAll(".nav-link").forEach((link) => {
    link.classList.toggle("active", link.getAttribute("data-route") === state.route);
  });

  if (isProjects) {
    $("page-title").textContent = "プロジェクト一覧・棚卸し";
    $("page-subtitle").textContent =
      "発行済みGCPプロジェクトの稼働状況・棚卸し期限の確認、延長およびクローズを実行します。";
    renderInventory();
  } else {
    $("page-title").textContent = "新規プロビジョニング";
    $("page-subtitle").textContent =
      "利用者リクエストから項目を抽出し、承認用PRまたはカタログ更新でGCPプロジェクトを払い出します。";
  }
}

function renderStorageBadges() {
  const isGithub = state.storage.mode === "github";
  const label = isGithub ? "GitHub API" : "Local";
  const pillClass = isGithub ? "pill pill-blue" : "pill pill-slate";

  const sidebarBadge = $("sidebar-storage-badge");
  sidebarBadge.textContent = label;
  sidebarBadge.className = pillClass;

  const headerPill = $("header-storage-pill");
  headerPill.textContent = isGithub
    ? `Storage: GitHub API (${state.storage.github_repo})`
    : "Storage: Local";
  headerPill.className = isGithub ? "pill pill-blue" : "pill pill-slate";

  $("sidebar-storage-detail").textContent = isGithub
    ? `${state.storage.github_repo}@${state.storage.github_branch}`
    : state.storage.catalog_path || "projects/catalog.json";

  const extractBadge = $("sidebar-extract-badge");
  extractBadge.textContent = state.geminiEnabled ? "Gemini AI" : "ルールベース";
  extractBadge.className = state.geminiEnabled ? "pill pill-emerald" : "pill pill-slate";

  // Set sensible default execution mode
  const modeSelect = $("f-execution-mode");
  if (!modeSelect.dataset.userChanged) {
    modeSelect.value = isGithub ? "git_pr" : "catalog_only";
  }
  updateExecutionModeHint();
}

function updateExecutionModeHint() {
  const mode = $("f-execution-mode").value;
  const isGithub = state.storage.mode === "github";
  const hint = $("execution-mode-hint");
  if (mode === "git_pr") {
    hint.textContent = isGithub
      ? "GitHub API で新規ブランチ作成＆承認用PRを自動起票します。承認者のマージ後に Terraform が自動実行されます。"
      : "ローカルで catalog.json 更新＋Gitブランチ/PR作成を試行します（未設定時はPR作成手順を案内）。";
  } else if (mode === "catalog_only") {
    hint.textContent = isGithub
      ? "ベースブランチの projects/catalog.json へ直接コミットします。"
      : "ローカルの ../projects/catalog.json をアトミックに更新し、承認用PR作成コマンドを表示します。";
  } else {
    hint.textContent = isGithub
      ? "projects/catalog.json をコミットし、terraform-projects.yml (workflow_dispatch) を起動します。"
      : "Localモードでは catalog.json のみ更新します（GitHub Actions 直接起動には GITHUB_TOKEN / GITHUB_REPO が必要です）。";
  }
}

function renderFolderOptions() {
  const formSelect = $("f-folder-key");
  const filterSelect = $("filter-folder");
  const prevForm = formSelect.value;
  const prevFilter = filterSelect.value;

  formSelect.replaceChildren(el("option", { value: "", text: "選択してください" }));
  filterSelect.replaceChildren(el("option", { value: "", text: "すべてのフォルダ" }));

  for (const folder of state.folders) {
    formSelect.appendChild(
      el("option", {
        value: folder.key,
        text: `${folder.display_name} (${folder.key}) — ${folder.description}`,
      })
    );
    filterSelect.appendChild(
      el("option", {
        value: folder.key,
        text: `${folder.display_name} (${folder.key})`,
      })
    );
  }

  formSelect.value = prevForm;
  filterSelect.value = prevFilter;
}

function renderSampleButtons() {
  const container = $("sample-buttons");
  container.replaceChildren();
  for (const sample of state.samples) {
    const btn = el(
      "button",
      {
        type: "button",
        className: "sample-btn",
        title: sample.description,
        onClick: () => {
          $("raw-request").value = sample.text;
          showToast(`サンプル「${sample.label}」を貼り付けました。「リクエストから抽出」を押してください。`);
        },
      },
      [
        el("span", { text: sample.label }),
        el("span", { className: "sample-btn-tag", text: sample.badge }),
      ]
    );
    container.appendChild(btn);
  }
}

function renderApiChips() {
  const container = $("api-chips");
  container.replaceChildren();
  const knownIds = new Set(state.commonApis.map((a) => a.id));

  for (const api of state.commonApis) {
    const selected = state.selectedApis.has(api.id);
    container.appendChild(
      el("button", {
        type: "button",
        className: selected ? "api-chip selected" : "api-chip",
        text: `${api.label}`,
        title: api.id,
        onClick: () => {
          if (state.selectedApis.has(api.id)) state.selectedApis.delete(api.id);
          else state.selectedApis.add(api.id);
          renderApiChips();
          refreshMissingHighlights();
          updateJsonPreview();
        },
      })
    );
  }

  // Render any custom APIs not in common list
  for (const apiId of state.selectedApis) {
    if (!knownIds.has(apiId)) {
      container.appendChild(
        el("button", {
          type: "button",
          className: "api-chip selected mono",
          text: `${apiId} ×`,
          onClick: () => {
            state.selectedApis.delete(apiId);
            renderApiChips();
            refreshMissingHighlights();
            updateJsonPreview();
          },
        })
      );
    }
  }
}

function collectFormProject() {
  return {
    project_id: $("f-project-id").value.trim(),
    project_name: $("f-project-name").value.trim(),
    folder_key: $("f-folder-key").value,
    environment: $("f-environment").value,
    owner_email: $("f-owner-email").value.trim(),
    requester_email: $("f-requester-email").value.trim(),
    department: $("f-department").value.trim(),
    cost_center: $("f-cost-center").value.trim(),
    purpose: $("f-purpose").value.trim(),
    apis: Array.from(state.selectedApis),
    monthly_budget_jpy: Number($("f-budget").value) || 0,
    review_date: $("f-review-date").value,
    org_policy_overrides: {
      allow_external_ip: $("f-allow-external-ip").checked,
      allow_sa_key_creation: $("f-allow-sa-key").checked,
      allow_public_cloud_run: $("f-allow-public-cloud-run").checked,
    },
  };
}

function applySandboxPresetIfNeeded() {
  const isSandbox = $("f-folder-key").value === "sandbox" || $("f-environment").value === "sandbox";
  const noteEl = $("sandbox-preset-note");
  if (!isSandbox) {
    noteEl.classList.add("hidden");
    return;
  }
  let applied = false;
  if (!state.userEditedReviewDate) {
    $("f-review-date").value = addMonths(3);
    applied = true;
  }
  if (!state.userEditedBudget && $("f-budget").value.trim() === "") {
    $("f-budget").value = "30000";
    applied = true;
  }
  noteEl.classList.toggle("hidden", !applied && $("f-budget").value !== "30000");
}

function isFieldFilled(fieldName) {
  const p = collectFormProject();
  if (fieldName === "apis") return p.apis.length > 0;
  if (fieldName === "monthly_budget_jpy") return $("f-budget").value.trim() !== "";
  return Boolean(p[fieldName]);
}

function refreshMissingHighlights() {
  const activeMissing = [];
  document.querySelectorAll(".field[data-field]").forEach((wrapper) => {
    const fieldName = wrapper.getAttribute("data-field");
    const tag = wrapper.querySelector(".missing-tag");
    const isStillMissing = state.missingFields.has(fieldName) && !isFieldFilled(fieldName);
    wrapper.classList.toggle("is-missing", isStillMissing);
    if (tag) tag.classList.toggle("hidden", !isStillMissing);
    if (isStillMissing) activeMissing.push(fieldName);
  });

  const summaryBox = $("missing-summary");
  const chipsBox = $("missing-chips");
  if (activeMissing.length === 0) {
    summaryBox.classList.add("hidden");
    chipsBox.replaceChildren();
    return;
  }

  summaryBox.classList.remove("hidden");
  chipsBox.replaceChildren();
  for (const fieldName of activeMissing) {
    const label = state.fieldLabels[fieldName] || fieldName;
    chipsBox.appendChild(
      el("button", {
        type: "button",
        className: "missing-chip",
        text: label,
        onClick: () => {
          const wrapper = document.querySelector(`.field[data-field="${fieldName}"]`);
          if (wrapper) {
            wrapper.scrollIntoView({ behavior: "smooth", block: "center" });
            const input = wrapper.querySelector("input, select, textarea");
            if (input) input.focus();
          }
        },
      })
    );
  }
}

function validateProjectIdLive() {
  const val = $("f-project-id").value.trim();
  const hint = $("project-id-hint");
  if (!val) {
    hint.textContent = "6〜30文字の小文字英数字・ハイフン（先頭は英小文字、末尾は英小文字または数字）";
    hint.className = "field-hint";
    return;
  }
  if (!GCP_PROJECT_ID_REGEX.test(val)) {
    hint.textContent = "形式エラー: ^[a-z][a-z0-9-]{4,28}[a-z0-9]$ に一致させてください";
    hint.className = "field-hint invalid";
    return;
  }
  if (state.projects.some((p) => p.project_id === val)) {
    hint.textContent = "重複エラー: このプロジェクトIDは既にカタログに存在します";
    hint.className = "field-hint invalid";
    return;
  }
  hint.textContent = "有効なGCPプロジェクトID形式です";
  hint.className = "field-hint valid";
}

function updateEnvTagPreview() {
  const env = $("f-environment").value;
  const wrap = $("env-tag-preview");
  const badge = $("env-tag-badge");
  const meta = ENV_META[env];
  if (!meta) {
    wrap.classList.add("hidden");
    return;
  }
  wrap.classList.remove("hidden");
  badge.textContent = `environment=${meta.tag}`;
  badge.className = `${meta.pillClass} mono`;
}

function updateJsonPreview() {
  updateEnvTagPreview();
  const p = collectFormProject();
  const previewObj = {
    ...p,
    status: "pending_approval",
    created_at: new Date().toISOString().replace(/\.\d{3}Z$/, "Z"),
    closed_at: null,
    close_reason: null,
  };
  $("json-preview").textContent = JSON.stringify(previewObj, null, 2);
}

async function handleExtract() {
  const text = $("raw-request").value.trim();
  if (!text) {
    showToast("リクエスト本文を貼り付けてください。", true);
    return;
  }

  const btn = $("btn-extract");
  btn.disabled = true;
  btn.textContent = "抽出中...";
  try {
    const res = await apiJson("/api/extract", {
      method: "POST",
      body: JSON.stringify({ text }),
    });

    const ex = res.extracted || {};
    $("f-project-name").value = ex.project_name || "";
    $("f-project-id").value = ex.project_id || "";
    $("f-folder-key").value = ex.folder_key || "";
    $("f-environment").value = ex.environment || "";
    $("f-owner-email").value = ex.owner_email || "";
    $("f-requester-email").value = ex.requester_email || "";
    $("f-department").value = ex.department || "";
    $("f-cost-center").value = ex.cost_center || "";
    $("f-purpose").value = ex.purpose || "";
    $("f-budget").value = ex.monthly_budget_jpy !== undefined ? String(ex.monthly_budget_jpy) : "";
    $("f-review-date").value = ex.review_date || addMonths(6);
    $("f-allow-external-ip").checked = Boolean(ex.org_policy_overrides?.allow_external_ip);
    $("f-allow-sa-key").checked = Boolean(ex.org_policy_overrides?.allow_sa_key_creation);
    $("f-allow-public-cloud-run").checked = Boolean(ex.org_policy_overrides?.allow_public_cloud_run);
    state.userEditedBudget = ex.monthly_budget_jpy !== undefined;
    state.userEditedReviewDate = Boolean(ex.review_date);
    applySandboxPresetIfNeeded();

    state.selectedApis = new Set(Array.isArray(ex.apis) ? ex.apis : []);
    state.missingFields = new Set(Array.isArray(res.missing_fields) ? res.missing_fields : []);

    renderApiChips();
    validateProjectIdLive();
    refreshMissingHighlights();
    updateJsonPreview();

    const feedback = $("extract-feedback");
    feedback.classList.remove("hidden");
    const methodBadge = $("extract-method-badge");
    methodBadge.textContent = res.method === "gemini" ? "Gemini AI 抽出" : "ルールベース抽出";
    methodBadge.className = res.method === "gemini" ? "pill pill-emerald" : "pill pill-blue";

    const extractedCount = Object.keys(ex).length;
    $("extract-count-text").textContent = `${extractedCount} 項目を抽出 / 未入力 ${state.missingFields.size} 項目`;

    const warningsEl = $("extract-warnings");
    warningsEl.replaceChildren();
    if (Array.isArray(res.warnings) && res.warnings.length > 0) {
      warningsEl.classList.remove("hidden");
      for (const w of res.warnings) {
        warningsEl.appendChild(el("div", { className: "warning-item", text: w }));
      }
    } else {
      warningsEl.classList.add("hidden");
    }

    showToast(
      state.missingFields.size > 0
        ? `抽出完了: ${state.missingFields.size} 件の未入力項目を確認してください。`
        : "全必須項目を抽出しました。内容を確認してプロビジョニングを実行できます。"
    );
  } catch (err) {
    showToast(err.message || "抽出に失敗しました。", true);
  } finally {
    btn.disabled = false;
    btn.textContent = "リクエストから抽出";
  }
}

async function handleProvision(event) {
  event.preventDefault();
  const errorBanner = $("form-error-banner");
  errorBanner.classList.add("hidden");

  const btn = $("btn-provision");
  btn.disabled = true;
  btn.textContent = "実行中...";

  try {
    const payload = {
      project: collectFormProject(),
      mode: $("f-execution-mode").value,
    };
    const res = await apiJson("/api/provision", {
      method: "POST",
      body: JSON.stringify(payload),
    });

    const resultPanel = $("provision-result");
    resultPanel.classList.remove("hidden");
    $("result-approval-notice").textContent = res.approval_notice || "プロビジョニング要求を登録しました。";

    const warnEl = $("result-warning");
    if (res.warning) {
      warnEl.textContent = res.warning;
      warnEl.classList.remove("hidden");
    } else {
      warnEl.classList.add("hidden");
    }

    const linksEl = $("result-links");
    linksEl.replaceChildren();
    if (res.pr_url || res.workflow_url) {
      linksEl.classList.remove("hidden");
      if (res.pr_url) {
        linksEl.appendChild(
          el("a", {
            href: res.pr_url,
            target: "_blank",
            rel: "noopener noreferrer",
            className: "result-link",
            text: `作成された Pull Request を開く (${res.pr_url})`,
          })
        );
      }
      if (res.workflow_url) {
        linksEl.appendChild(
          el("a", {
            href: res.workflow_url,
            target: "_blank",
            rel: "noopener noreferrer",
            className: "result-link",
            text: "GitHub Actions ワークフローを開く",
          })
        );
      }
    } else {
      linksEl.classList.add("hidden");
    }

    const logList = $("result-logs");
    logList.replaceChildren();
    for (const line of res.logs || []) {
      logList.appendChild(el("li", { text: line }));
    }

    $("result-diff").textContent = res.diff || "";
    state.lastCommands = res.next_commands || [];
    $("result-commands").textContent = state.lastCommands.join("\n");

    resultPanel.scrollIntoView({ behavior: "smooth", block: "nearest" });
    showToast(`プロジェクト "${res.project.project_id}" を登録しました。`);
    await loadCatalog();
  } catch (err) {
    const messages = Array.isArray(err.details) && err.details.length > 0 ? err.details.join(" / ") : err.message;
    errorBanner.textContent = messages || "プロビジョニングに失敗しました。";
    errorBanner.classList.remove("hidden");
  } finally {
    btn.disabled = false;
    btn.textContent = "プロビジョニング実行（承認申請）";
  }
}

function buildProgressStepper(project) {
  const wfStatus = project.approval?.workflow_status;
  const isCloseFlow = project.status === "pending_close" || project.status === "closed";

  if (project.status === "rejected") {
    return el("div", { className: "stepper" }, [
      el("span", { className: "step-node done", text: "申請済" }),
      el("span", { className: "step-arrow", text: "→" }),
      el("span", { className: "step-node current-danger", text: "却下" }),
    ]);
  }

  const steps = isCloseFlow
    ? [
        { label: "稼働中", state: "done" },
        {
          label: "クローズ承認待ち",
          state: project.status === "pending_close" ? "current-danger" : "done",
        },
        {
          label: "Terraform削除",
          state:
            project.status === "closed"
              ? wfStatus === "queued" || wfStatus === "in_progress"
                ? "current"
                : "done"
              : "todo",
        },
        {
          label: "クローズ済",
          state: project.status === "closed" && wfStatus !== "queued" && wfStatus !== "in_progress" ? "done" : "todo",
        },
      ]
    : [
        { label: "申請済", state: "done" },
        {
          label: "承認待ち",
          state: project.status === "pending_approval" ? "current" : "done",
        },
        {
          label: "Terraform反映",
          state:
            project.status === "active"
              ? wfStatus === "queued" || wfStatus === "in_progress"
                ? "current"
                : "done"
              : "todo",
        },
        {
          label: "稼働中",
          state: project.status === "active" && wfStatus !== "queued" && wfStatus !== "in_progress" ? "done" : "todo",
        },
      ];

  const nodes = [];
  steps.forEach((step, idx) => {
    if (idx > 0) nodes.push(el("span", { className: "step-arrow", text: "→" }));
    const cls = step.state === "todo" ? "step-node" : `step-node ${step.state}`;
    nodes.push(el("span", { className: cls, text: step.label }));
  });
  return el("div", { className: "stepper" }, nodes);
}

function renderWorkflowRunsBar() {
  const bar = $("workflow-runs-bar");
  if (!state.workflowRuns || state.workflowRuns.length === 0) {
    bar.classList.add("hidden");
    return;
  }
  const latest = state.workflowRuns[0];
  bar.classList.remove("hidden");
  const badge = $("workflow-latest-badge");
  if (latest.status === "in_progress" || latest.status === "queued") {
    badge.className = "pill pill-amber";
    badge.textContent = "反映中";
  } else if (latest.conclusion === "success") {
    badge.className = "pill pill-emerald";
    badge.textContent = "完了";
  } else {
    badge.className = "pill pill-red";
    badge.textContent = `失敗 (${latest.conclusion || latest.status})`;
  }
  $("workflow-latest-title").textContent = latest.display_title || latest.name || "terraform-projects.yml";
  const link = $("workflow-latest-link");
  if (latest.html_url) {
    link.href = latest.html_url;
    link.classList.remove("hidden");
  } else {
    link.classList.add("hidden");
  }
}

function renderInventory() {
  const s = state.summary;
  $("kpi-total").textContent = String(s.total);
  $("kpi-pending").textContent = String(s.pending_total || 0);
  $("kpi-pending-sub").textContent = `新規 ${s.pending_approval || 0} / クローズ ${s.pending_close || 0}`;
  $("kpi-active").textContent = String(s.active);
  $("kpi-attention").textContent = String(s.review_attention);
  $("kpi-attention-sub").textContent = `期限超過 ${s.review_overdue} / 30日以内 ${s.review_due_soon}`;
  $("kpi-closed").textContent = String(s.closed);

  const badgeCount = (s.pending_total || 0) + (s.review_attention || 0);
  const navBadge = $("nav-attention-badge");
  navBadge.textContent = String(badgeCount);
  navBadge.classList.toggle("hidden", badgeCount === 0);

  renderWorkflowRunsBar();

  const query = $("filter-search").value.trim().toLowerCase();
  const folderFilter = $("filter-folder").value;
  const envFilter = $("filter-env").value;
  const statusFilter = $("filter-status").value;
  const pendingOnly = $("filter-pending-only").checked;
  const reviewOnly = $("filter-review-only").checked;

  const folderLookup = new Map(state.folders.map((f) => [f.key, f.display_name]));

  const filtered = state.projects.filter((p) => {
    if (folderFilter && p.folder_key !== folderFilter) return false;
    if (envFilter && p.environment !== envFilter) return false;
    if (statusFilter && p.status !== statusFilter) return false;
    if (pendingOnly && p.status !== "pending_approval" && p.status !== "pending_close") return false;
    const health = getReviewHealth(p);
    if (reviewOnly && health.status !== "overdue" && health.status !== "due_soon") return false;
    if (query) {
      const hay = [
        p.project_id,
        p.project_name,
        p.owner_email,
        p.requester_email,
        p.department,
        p.cost_center,
        p.purpose,
      ]
        .join(" ")
        .toLowerCase();
      if (!hay.includes(query)) return false;
    }
    return true;
  });

  const tbody = $("projects-tbody");
  tbody.replaceChildren();
  $("projects-empty").classList.toggle("hidden", filtered.length > 0);

  const statusMetaMap = {
    pending_approval: { label: "新規承認待ち", pillClass: "pill pill-purple" },
    active: { label: "稼働中", pillClass: "pill pill-emerald" },
    pending_close: { label: "クローズ承認待ち", pillClass: "pill pill-amber" },
    closed: { label: "クローズ済み", pillClass: "pill pill-slate" },
    rejected: { label: "却下", pillClass: "pill pill-red" },
  };

  for (const p of filtered) {
    const health = getReviewHealth(p);
    const statusMeta = statusMetaMap[p.status] || { label: p.status, pillClass: "pill pill-slate" };

    // Col 1: Name / ID / Env & Folder badges
    const envMeta = ENV_META[p.environment] || {
      tag: "Test",
      label: String(p.environment || "").toUpperCase(),
      pillClass: "pill pill-slate",
    };

    const colProject = el("td", {}, [
      el("div", { className: "project-name-cell", text: p.project_name }),
      el("div", { className: "project-id-cell mono", text: p.project_id }),
      el("div", { className: "badge-row" }, [
        el("span", {
          className: envMeta.pillClass,
          text: envMeta.label,
          title: `GCP Resource Manager Tag: environment=${envMeta.tag}`,
        }),
        el("span", { className: "pill pill-slate", text: folderLookup.get(p.folder_key) || p.folder_key }),
      ]),
    ]);

    // Col 2: Owner / Dept / Cost Center / Budget
    const colOwner = el("td", {}, [
      el("div", { text: p.owner_email }),
      el("div", { className: "cell-sub", text: `${p.department} / ${p.cost_center}` }),
      el("div", { className: "cell-sub", text: `月次予算: ${formatJpy(p.monthly_budget_jpy)}` }),
    ]);

    // Col 3: Status & inline progress stepper
    const statusRow = [el("span", { className: statusMeta.pillClass, text: statusMeta.label })];
    const wfStatus = p.approval?.workflow_status;
    if (wfStatus === "queued" || wfStatus === "in_progress") {
      statusRow.push(el("span", { className: "pill pill-amber", text: "反映中" }));
    } else if (wfStatus === "failure") {
      statusRow.push(el("span", { className: "pill pill-red", text: "失敗" }));
    }

    const statusChildren = [el("div", { className: "badge-row" }, statusRow), buildProgressStepper(p)];
    if (p.approval?.approved_by) {
      statusChildren.push(el("div", { className: "cell-sub", text: `承認者: ${p.approval.approved_by}` }));
    }
    if (p.close_reason) {
      statusChildren.push(el("div", { className: "cell-sub", text: `理由: ${p.close_reason}` }));
    }
    const colStatus = el("td", {}, statusChildren);

    // Col 4: Review date & badge
    let reviewBadge = el("span", { className: "pill pill-slate", text: "対象外" });
    if (health.status === "overdue") {
      reviewBadge = el("span", {
        className: "pill pill-red",
        text: `期限超過 (${Math.abs(health.daysRemaining)}日)`,
      });
    } else if (health.status === "due_soon") {
      reviewBadge = el("span", {
        className: "pill pill-amber",
        text: `30日以内 (残${health.daysRemaining}日)`,
      });
    } else if (health.status === "ok") {
      reviewBadge = el("span", { className: "pill pill-emerald", text: "正常" });
    }

    const colReview = el("td", {}, [
      el("div", { className: "review-cell" }, [
        el("span", { className: "mono", text: p.review_date || "—" }),
        reviewBadge,
      ]),
    ]);

    // Col 5: Actions based on status
    const actionButtons = [];
    if (p.status === "pending_approval") {
      actionButtons.push(
        el("button", {
          type: "button",
          className: "btn btn-emerald btn-sm",
          text: "承認して実行",
          onClick: () => openApproveModal(p),
        }),
        el("button", {
          type: "button",
          className: "btn btn-danger-outline btn-sm",
          text: "却下",
          onClick: () => handleReject(p),
        })
      );
    } else if (p.status === "pending_close") {
      actionButtons.push(
        el("button", {
          type: "button",
          className: "btn btn-danger btn-sm",
          text: "クローズ承認",
          onClick: () => openApproveModal(p),
        }),
        el("button", {
          type: "button",
          className: "btn btn-secondary btn-sm",
          text: "取消",
          onClick: () => handleReject(p),
        })
      );
    } else {
      const isInactive = p.status !== "active";
      actionButtons.push(
        el("button", {
          type: "button",
          className: "btn btn-secondary btn-sm",
          text: "棚卸し完了 (+6ヶ月)",
          disabled: isInactive,
          onClick: () => handleReviewExtend(p),
        }),
        el("button", {
          type: "button",
          className: "btn btn-danger-outline btn-sm",
          text: "クローズ",
          disabled: isInactive,
          onClick: () => openCloseModal(p),
        })
      );
    }

    actionButtons.push(
      el("button", {
        type: "button",
        className: "btn btn-secondary btn-sm",
        text: "履歴",
        onClick: () => openAuditModal(p),
      })
    );

    const colActions = el("td", {}, [el("div", { className: "action-cell" }, actionButtons)]);

    tbody.appendChild(el("tr", {}, [colProject, colOwner, colStatus, colReview, colActions]));
  }
}

function showInventoryBanner(message, prUrl) {
  const banner = $("inventory-action-banner");
  banner.replaceChildren(el("span", { text: message }));
  if (prUrl) {
    banner.appendChild(document.createTextNode(" "));
    banner.appendChild(
      el("a", {
        href: prUrl,
        target: "_blank",
        rel: "noopener noreferrer",
        text: `PRを開く (${prUrl})`,
      })
    );
  }
  banner.classList.remove("hidden");
}

async function handleReviewExtend(project) {
  try {
    const res = await apiJson(`/api/projects/${encodeURIComponent(project.project_id)}/review`, {
      method: "POST",
      body: JSON.stringify({}),
    });
    showInventoryBanner(
      `${project.project_id} の棚卸し時期を ${res.project.review_date} に更新しました。${res.approval_notice || ""}`,
      res.pr_url
    );
    showToast(`${project.project_id} の棚卸しを完了 (+6ヶ月) しました。`);
    await loadCatalog();
  } catch (err) {
    showToast(err.message || "棚卸し時期の更新に失敗しました。", true);
  }
}

function openCloseModal(project) {
  state.closeTarget = project;
  $("modal-project-name").textContent = project.project_name;
  $("modal-project-id").textContent = project.project_id;
  $("modal-project-owner").textContent = project.owner_email;
  $("modal-expected-id").textContent = project.project_id;
  $("modal-close-reason").value = "";
  $("modal-confirm-id").value = "";
  $("modal-error").classList.add("hidden");
  $("btn-confirm-close").disabled = true;
  $("close-modal").classList.remove("hidden");
  $("modal-close-reason").focus();
}

function hideCloseModal() {
  state.closeTarget = null;
  $("close-modal").classList.add("hidden");
}

function updateCloseConfirmState() {
  if (!state.closeTarget) return;
  const reasonOk = $("modal-close-reason").value.trim().length > 0;
  const idOk = $("modal-confirm-id").value.trim() === state.closeTarget.project_id;
  $("btn-confirm-close").disabled = !(reasonOk && idOk);
}

async function handleConfirmClose() {
  if (!state.closeTarget) return;
  const target = state.closeTarget;
  const reason = $("modal-close-reason").value.trim();
  const btn = $("btn-confirm-close");
  const modalErr = $("modal-error");
  modalErr.classList.add("hidden");

  btn.disabled = true;
  btn.textContent = "クローズ処理中...";
  try {
    const res = await apiJson(`/api/projects/${encodeURIComponent(target.project_id)}/close`, {
      method: "POST",
      body: JSON.stringify({ close_reason: reason }),
    });
    hideCloseModal();
    showInventoryBanner(
      `${target.project_id} のクローズ申請を登録しました。${res.approval_notice || ""}`,
      res.pr_url
    );
    showToast(`プロジェクト "${target.project_id}" のクローズ申請を登録しました（承認待ち）。`);
    await loadCatalog();
  } catch (err) {
    modalErr.textContent = err.message || "クローズ処理に失敗しました。";
    modalErr.classList.remove("hidden");
    btn.disabled = false;
  } finally {
    btn.textContent = "クローズを実行";
  }
}

function openApproveModal(project) {
  state.approveTarget = project;
  const isClose = project.status === "pending_close";
  $("approve-modal-title").textContent = isClose ? "クローズ承認の確認" : "新規プロビジョニング承認の確認";
  $("approve-modal-action").textContent = isClose ? "プロジェクトクローズ (DELETE / 30日復旧猶予あり)" : "新規プロジェクト作成 (active)";
  $("approve-modal-name").textContent = project.project_name;
  $("approve-modal-id").textContent = project.project_id;
  $("approve-modal-requester").textContent = project.approval?.requested_by || project.requester_email;
  $("approve-modal-notice").textContent = isClose
    ? "承認するとステータスが closed になり、GitHub API モードでは自動的に Terraform による削除ワークフローが起動します。"
    : "承認するとステータスが active になり、GitHub API モードでは自動的に PR マージおよび Terraform apply が起動します。";

  const reasonBox = $("approve-modal-reason-box");
  if (isClose && project.close_reason) {
    reasonBox.textContent = `クローズ理由: ${project.close_reason}`;
    reasonBox.classList.remove("hidden");
  } else {
    reasonBox.classList.add("hidden");
  }

  $("approve-modal-email").value = state.currentUserEmail || "";
  $("approve-modal-error").classList.add("hidden");
  const confirmBtn = $("btn-confirm-approve");
  confirmBtn.textContent = isClose ? "クローズを承認して実行" : "承認して実行";
  confirmBtn.className = isClose ? "btn btn-danger" : "btn btn-emerald";
  updateApproveSoDState();
  $("approve-modal").classList.remove("hidden");
  $("approve-modal-email").focus();
}

function updateApproveSoDState() {
  if (!state.approveTarget) return;
  const requester = (state.approveTarget.approval?.requested_by || state.approveTarget.requester_email || "").trim().toLowerCase();
  const approver = $("approve-modal-email").value.trim().toLowerCase();
  const isSelf = !state.allowSelfApproval && requester !== "" && approver !== "" && requester === approver;
  $("approve-modal-sod-warning").classList.toggle("hidden", !isSelf);
  $("btn-confirm-approve").disabled = isSelf;
}

const AUDIT_ACTION_LABELS = {
  provision_requested: { label: "新規申請", pillClass: "pill pill-blue" },
  provision_approved: { label: "新規承認", pillClass: "pill pill-emerald" },
  provision_rejected: { label: "新規却下", pillClass: "pill pill-red" },
  review_extended: { label: "棚卸し延長", pillClass: "pill pill-blue" },
  close_requested: { label: "クローズ申請", pillClass: "pill pill-amber" },
  close_approved: { label: "クローズ承認", pillClass: "pill pill-slate" },
  close_rejected: { label: "クローズ取消", pillClass: "pill pill-slate" },
};

function openAuditModal(project) {
  $("audit-modal-name").textContent = project.project_name;
  $("audit-modal-id").textContent = project.project_id;
  const timeline = $("audit-timeline");
  timeline.replaceChildren();
  const logs = Array.isArray(project.audit_log) ? project.audit_log : [];
  $("audit-empty").classList.toggle("hidden", logs.length > 0);

  for (const entry of logs) {
    const meta = AUDIT_ACTION_LABELS[entry.action] || { label: entry.action, pillClass: "pill pill-slate" };
    timeline.appendChild(
      el("div", { className: "audit-item" }, [
        el("div", { className: "audit-item-header" }, [
          el("span", { className: meta.pillClass, text: meta.label }),
          el("span", { className: "mono cell-sub", text: entry.at || "" }),
        ]),
        el("div", { className: "audit-item-meta", text: `実行者: ${entry.actor || "system"}` }),
        entry.note ? el("div", { className: "audit-item-note", text: entry.note }) : null,
      ])
    );
  }
  $("audit-modal").classList.remove("hidden");
}

function hideAuditModal() {
  $("audit-modal").classList.add("hidden");
}

function hideApproveModal() {
  state.approveTarget = null;
  $("approve-modal").classList.add("hidden");
}

async function handleConfirmApprove() {
  if (!state.approveTarget) return;
  const target = state.approveTarget;
  const approverEmail = $("approve-modal-email").value.trim();
  const errEl = $("approve-modal-error");
  errEl.classList.add("hidden");

  if (!approverEmail) {
    errEl.textContent = "承認者Emailを入力してください。";
    errEl.classList.remove("hidden");
    return;
  }

  const btn = $("btn-confirm-approve");
  btn.disabled = true;
  try {
    const res = await apiJson(`/api/projects/${encodeURIComponent(target.project_id)}/approve`, {
      method: "POST",
      body: JSON.stringify({ approver_email: approverEmail }),
    });
    hideApproveModal();
    showInventoryBanner(res.approval_notice || `${target.project_id} を承認しました。`, res.workflow_url);
    showToast(`${target.project_id} を承認しました。`);
    await loadCatalog();
  } catch (err) {
    errEl.textContent = err.message || "承認処理に失敗しました。";
    errEl.classList.remove("hidden");
  } finally {
    btn.disabled = false;
  }
}

async function handleReject(project) {
  const isClose = project.status === "pending_close";
  const label = isClose ? "クローズ申請を取り消しますか？" : "この新規プロビジョニング申請を却下しますか？";
  if (!window.confirm(`${project.project_id}: ${label}`)) return;
  try {
    const res = await apiJson(`/api/projects/${encodeURIComponent(project.project_id)}/reject`, {
      method: "POST",
      body: JSON.stringify({ approver_email: state.currentUserEmail || undefined }),
    });
    showInventoryBanner(res.approval_notice || "処理が完了しました。");
    showToast(isClose ? "クローズ申請を取り消しました。" : "申請を却下しました。");
    await loadCatalog();
  } catch (err) {
    showToast(err.message || "処理に失敗しました。", true);
  }
}

async function loadCatalog() {
  try {
    const data = await apiJson("/api/projects");
    state.folders = data.folders || [];
    state.projects = data.projects || [];
    state.summary = data.summary || state.summary;
    state.storage = data.storage || state.storage;
    state.currentUserEmail = data.current_user_email || "";
    state.allowSelfApproval = Boolean(data.allow_self_approval);
    state.geminiEnabled = Boolean(data.gemini_enabled);
    state.samples = data.samples || [];
    state.commonApis = data.common_apis || [];
    state.fieldLabels = data.field_labels || {};

    if (state.storage.mode === "github") {
      try {
        const wf = await apiJson("/api/workflow-runs");
        state.workflowRuns = wf.runs || [];
      } catch {
        state.workflowRuns = [];
      }
    } else {
      state.workflowRuns = [];
    }

    renderStorageBadges();
    renderFolderOptions();
    renderSampleButtons();
    renderApiChips();
    validateProjectIdLive();
    updateJsonPreview();
    renderInventory();
  } catch (err) {
    showToast(`カタログの読み込みに失敗しました: ${err.message}`, true);
  }
}

function bindEvents() {
  document.querySelectorAll(".nav-link").forEach((link) => {
    link.addEventListener("click", (e) => {
      e.preventDefault();
      navigate(link.getAttribute("data-route"));
    });
  });

  window.addEventListener("popstate", () => {
    navigate(window.location.pathname, false);
  });

  $("btn-extract").addEventListener("click", handleExtract);
  $("btn-clear-request").addEventListener("click", () => {
    $("raw-request").value = "";
    $("extract-feedback").classList.add("hidden");
    state.missingFields.clear();
    refreshMissingHighlights();
  });

  $("btn-suggest-id").addEventListener("click", () => {
    const p = collectFormProject();
    $("f-project-id").value = suggestProjectId(p);
    validateProjectIdLive();
    refreshMissingHighlights();
    updateJsonPreview();
  });

  $("btn-add-api").addEventListener("click", () => {
    const input = $("custom-api-input");
    const val = input.value.trim().toLowerCase();
    if (!val) return;
    if (!/^[a-z0-9][a-z0-9-]*\.googleapis\.com$/.test(val)) {
      showToast("API名は *.googleapis.com 形式で入力してください。", true);
      return;
    }
    state.selectedApis.add(val);
    input.value = "";
    renderApiChips();
    refreshMissingHighlights();
    updateJsonPreview();
  });

  $("f-budget").addEventListener("input", () => {
    state.userEditedBudget = $("f-budget").value.trim() !== "";
  });
  $("f-review-date").addEventListener("change", () => {
    state.userEditedReviewDate = $("f-review-date").value.trim() !== "";
  });
  $("f-folder-key").addEventListener("change", applySandboxPresetIfNeeded);
  $("f-environment").addEventListener("change", applySandboxPresetIfNeeded);

  $("provision-form").addEventListener("input", () => {
    validateProjectIdLive();
    refreshMissingHighlights();
    updateJsonPreview();
  });

  $("provision-form").addEventListener("change", () => {
    validateProjectIdLive();
    refreshMissingHighlights();
    updateJsonPreview();
  });

  $("f-execution-mode").addEventListener("change", (e) => {
    e.target.dataset.userChanged = "true";
    updateExecutionModeHint();
  });

  $("provision-form").addEventListener("submit", handleProvision);

  $("btn-go-projects").addEventListener("click", () => navigate("/projects"));
  $("btn-copy-commands").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(state.lastCommands.join("\n"));
      showToast("コマンドをクリップボードにコピーしました。");
    } catch {
      showToast("クリップボードへのコピーに失敗しました。", true);
    }
  });

  $("filter-search").addEventListener("input", renderInventory);
  $("filter-folder").addEventListener("change", renderInventory);
  $("filter-env").addEventListener("change", renderInventory);
  $("filter-status").addEventListener("change", renderInventory);
  $("filter-pending-only").addEventListener("change", renderInventory);
  $("filter-review-only").addEventListener("change", renderInventory);
  $("btn-refresh-projects").addEventListener("click", loadCatalog);

  $("approve-modal-email").addEventListener("input", updateApproveSoDState);
  $("btn-approve-modal-x").addEventListener("click", hideApproveModal);
  $("btn-cancel-approve").addEventListener("click", hideApproveModal);
  $("approve-modal").addEventListener("click", (e) => {
    if (e.target === $("approve-modal")) hideApproveModal();
  });
  $("btn-confirm-approve").addEventListener("click", handleConfirmApprove);

  $("btn-audit-modal-x").addEventListener("click", hideAuditModal);
  $("btn-close-audit").addEventListener("click", hideAuditModal);
  $("audit-modal").addEventListener("click", (e) => {
    if (e.target === $("audit-modal")) hideAuditModal();
  });

  $("btn-close-modal-x").addEventListener("click", hideCloseModal);
  $("btn-cancel-close").addEventListener("click", hideCloseModal);
  $("close-modal").addEventListener("click", (e) => {
    if (e.target === $("close-modal")) hideCloseModal();
  });
  $("modal-close-reason").addEventListener("input", updateCloseConfirmState);
  $("modal-confirm-id").addEventListener("input", updateCloseConfirmState);
  $("btn-confirm-close").addEventListener("click", handleConfirmClose);

  document.querySelectorAll(".chip-btn[data-reason]").forEach((btn) => {
    btn.addEventListener("click", () => {
      $("modal-close-reason").value = btn.getAttribute("data-reason") || "";
      updateCloseConfirmState();
    });
  });
}

// Initialize
$("f-review-date").value = addMonths(6);
bindEvents();
navigate(state.route, false);
loadCatalog();
