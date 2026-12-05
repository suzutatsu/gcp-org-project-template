import http from "node:http";
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import {
  addMonthsToDate,
  ALLOWED_EXECUTION_MODES,
  COMMON_GCP_APIS,
  computeCatalogSummary,
  DATE_REGEX,
  EMAIL_REGEX,
  ENVIRONMENT_TAG_MAP,
  FIELD_LABELS_JA,
  GCP_PROJECT_ID_REGEX,
  validateNewProject,
} from "./lib/schema.mjs";
import { createStorageBackend } from "./lib/storage.mjs";
import { extractProjectRequest } from "./lib/extractor.mjs";
import { SAMPLE_REQUESTS } from "./lib/samples.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const PUBLIC_DIR = path.resolve(__dirname, "public");
const MAX_BODY_BYTES = 256 * 1024;

const MIME_TYPES = {
  ".html": "text/html; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".ico": "image/x-icon",
};

const SECURITY_HEADERS = {
  "Content-Security-Policy":
    "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
  "X-Content-Type-Options": "nosniff",
  "X-Frame-Options": "DENY",
  "Referrer-Policy": "no-referrer",
  "Permissions-Policy": "camera=(), microphone=(), geolocation=()",
};

function sendJson(res, statusCode, payload) {
  const body = JSON.stringify(payload);
  res.writeHead(statusCode, {
    ...SECURITY_HEADERS,
    "Content-Type": "application/json; charset=utf-8",
    "Cache-Control": "no-store",
    "Content-Length": Buffer.byteLength(body),
  });
  res.end(body);
}

function sendError(res, statusCode, message, details) {
  sendJson(res, statusCode, {
    ok: false,
    error: message,
    ...(details ? { details } : {}),
  });
}

async function readJsonBody(req) {
  return new Promise((resolve, reject) => {
    let size = 0;
    const chunks = [];
    req.on("data", (chunk) => {
      size += chunk.length;
      if (size > MAX_BODY_BYTES) {
        reject(Object.assign(new Error("リクエストサイズが大きすぎます (最大 256KB)。"), { statusCode: 413 }));
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on("end", () => {
      const raw = Buffer.concat(chunks).toString("utf-8").trim();
      if (!raw) {
        resolve({});
        return;
      }
      try {
        resolve(JSON.parse(raw));
      } catch {
        reject(Object.assign(new Error("JSON の構文が不正です。"), { statusCode: 400 }));
      }
    });
    req.on("error", (err) => reject(err));
  });
}

function extractAuthenticatedEmail(req) {
  const raw = req.headers["x-goog-authenticated-user-email"];
  if (!raw || typeof raw !== "string") return "";
  const cleaned = raw.replace(/^accounts\.google\.com:/i, "").trim();
  return EMAIL_REGEX.test(cleaned) ? cleaned : "";
}

function buildAddedProjectDiff(project) {
  const lines = JSON.stringify(project, null, 2).split("\n");
  return [
    "--- a/projects/catalog.json",
    "+++ b/projects/catalog.json",
    "@@ +projects[] @@",
    ...lines.map((line) => `+    ${line}`),
  ].join("\n");
}

function buildCloseProjectDiff(project) {
  return [
    "--- a/projects/catalog.json",
    "+++ b/projects/catalog.json",
    `@@ project_id: ${project.project_id} @@`,
    `-    "status": "active",`,
    `+    "status": ${JSON.stringify(project.status)},`,
    `-    "close_reason": null,`,
    `+    "close_reason": ${JSON.stringify(project.close_reason)},`,
  ].join("\n");
}

async function serveStaticFile(res, filePath) {
  const resolved = path.resolve(filePath);
  if (!resolved.startsWith(PUBLIC_DIR + path.sep) && resolved !== PUBLIC_DIR) {
    sendError(res, 403, "Forbidden");
    return;
  }
  try {
    const stat = await fs.stat(resolved);
    if (!stat.isFile()) {
      sendError(res, 404, "Not Found");
      return;
    }
    const data = await fs.readFile(resolved);
    const ext = path.extname(resolved).toLowerCase();
    const contentType = MIME_TYPES[ext] || "application/octet-stream";
    res.writeHead(200, {
      ...SECURITY_HEADERS,
      "Content-Type": contentType,
      "Cache-Control": ext === ".html" ? "no-cache" : "public, max-age=300",
      "Content-Length": data.length,
    });
    res.end(data);
  } catch (err) {
    if (err && err.code === "ENOENT") {
      sendError(res, 404, "Not Found");
      return;
    }
    throw err;
  }
}

export function createAppServer(options = {}) {
  const storage = options.storage || createStorageBackend(options.storageOptions);
  const startedAt = Date.now();

  const server = http.createServer(async (req, res) => {
    try {
      const method = (req.method || "GET").toUpperCase();
      const url = new URL(req.url || "/", `http://${req.headers.host || "localhost"}`);
      const pathname = url.pathname;

      // Health check for Cloud Run
      if (method === "GET" && pathname === "/healthz") {
        sendJson(res, 200, {
          status: "ok",
          storage_mode: storage.mode,
          uptime_sec: Math.floor((Date.now() - startedAt) / 1000),
        });
        return;
      }

      // GET /api/projects
      if (method === "GET" && pathname === "/api/projects") {
        const catalog = await storage.readCatalog();
        const summary = computeCatalogSummary(catalog);
        sendJson(res, 200, {
          version: catalog.version,
          folders: catalog.folders,
          projects: catalog.projects,
          summary,
          storage: storage.getInfo(),
          current_user_email: extractAuthenticatedEmail(req),
          gemini_enabled: Boolean(options.geminiApiKey ?? process.env.GEMINI_API_KEY),
          samples: SAMPLE_REQUESTS,
          common_apis: COMMON_GCP_APIS,
          field_labels: FIELD_LABELS_JA,
        });
        return;
      }

      // GET /api/workflow-runs
      if (method === "GET" && pathname === "/api/workflow-runs") {
        const runs = await storage.listWorkflowRuns(10);
        sendJson(res, 200, {
          ok: true,
          storage_mode: storage.mode,
          runs,
        });
        return;
      }

      // POST /api/extract
      if (method === "POST" && pathname === "/api/extract") {
        const body = await readJsonBody(req);
        const text = typeof body.text === "string" ? body.text.trim() : "";
        if (!text) {
          sendError(res, 400, "リクエスト本文を入力してください。");
          return;
        }
        const catalog = await storage.readCatalog();
        const result = await extractProjectRequest(text, catalog.folders, {
          geminiApiKey: options.geminiApiKey,
          fetchImpl: options.fetchImpl,
        });
        sendJson(res, 200, result);
        return;
      }

      // POST /api/provision
      if (method === "POST" && pathname === "/api/provision") {
        const body = await readJsonBody(req);
        const defaultMode = storage.mode === "github" ? "git_pr" : "catalog_only";
        const mode = body.mode ? String(body.mode) : defaultMode;
        if (!ALLOWED_EXECUTION_MODES.includes(mode)) {
          sendError(res, 400, `不正な実行モードです: ${mode}`);
          return;
        }

        const catalog = await storage.readCatalog();
        const validation = validateNewProject(body.project, catalog);
        if (!validation.valid) {
          sendError(res, 400, validation.errors[0], validation.errors);
          return;
        }

        const newProject = validation.project;
        const updatedCatalog = {
          ...catalog,
          projects: [...catalog.projects, newProject],
        };

        const branchName = `provision/${newProject.project_id}`;
        const commitMessage = `feat(catalog): provision ${newProject.project_id}`;
        const prTitle = `[Provision] ${newProject.project_name} (${newProject.project_id})`;
        const prBody = [
          "## 新規GCPプロジェクト プロビジョニング申請",
          "",
          `- **プロジェクト名**: ${newProject.project_name}`,
          `- **プロジェクトID**: \`${newProject.project_id}\``,
          `- **フォルダ / 環境**: \`${newProject.folder_key}\` / \`${newProject.environment}\` (GCPタグ: \`environment=${ENVIRONMENT_TAG_MAP[newProject.environment] || "Test"}\`)`,
          `- **オーナー / 申請者**: ${newProject.owner_email} / ${newProject.requester_email}`,
          `- **部署 / コストセンター**: ${newProject.department} (${newProject.cost_center})`,
          `- **月次予算上限**: ¥${newProject.monthly_budget_jpy.toLocaleString("ja-JP")}`,
          `- **棚卸し時期**: ${newProject.review_date}`,
          `- **用途**: ${newProject.purpose}`,
          `- **有効化API**: ${newProject.apis.join(", ") || "なし"}`,
          `- **組織ポリシー例外**: external_ip=${newProject.org_policy_overrides.allow_external_ip}, sa_key=${newProject.org_policy_overrides.allow_sa_key_creation}`,
          "",
          "> 承認者のレビュー・マージ後に GitHub Actions で Terraform が自動実行されます。",
        ].join("\n");

        const saveResult = await storage.saveCatalog(updatedCatalog, {
          executionMode: mode,
          branchName,
          commitMessage,
          prTitle,
          prBody,
          workflowAction: "plan",
        });

        if (saveResult.pr_url || saveResult.pr_number) {
          newProject.approval = {
            ...newProject.approval,
            pr_number: saveResult.pr_number || null,
            pr_url: saveResult.pr_url || null,
          };
        }

        const diff = buildAddedProjectDiff(newProject);
        const approvalNotice =
          mode === "git_pr"
            ? "承認待ち (pending_approval) として登録しPRを作成しました。プロジェクト一覧の「承認して実行」ボタンまたはPRマージで Terraform が自動実行されます。"
            : "承認待ち (pending_approval) として projects/catalog.json に登録しました。プロジェクト一覧画面の「承認して実行」ボタンから承認・反映できます。";

        const nextCommands =
          storage.mode === "local"
            ? [
                `git checkout -b ${branchName}`,
                "git add projects/catalog.json",
                `git commit -m "${commitMessage}"`,
                `gh pr create --title "${prTitle}" --body "承認者のレビュー・マージ後に Terraform が自動実行されます"`,
                "# (ローカル検証用) cd terraform/environments/projects && terraform init && terraform plan",
              ]
            : [
                "# GitHub PR 上で terraform plan を確認後、承認者がマージすると terraform apply が自動実行されます。",
              ];

        sendJson(res, 201, {
          ok: true,
          project: newProject,
          mode,
          storage_mode: storage.mode,
          logs: saveResult.logs,
          diff,
          next_commands: nextCommands,
          pr_url: saveResult.pr_url,
          workflow_url: saveResult.workflow_url,
          approval_notice: approvalNotice,
          warning: saveResult.warning,
        });
        return;
      }

      // POST /api/projects/:id/review
      const reviewMatch = pathname.match(/^\/api\/projects\/([^/]+)\/review$/);
      if (method === "POST" && reviewMatch) {
        const projectId = decodeURIComponent(reviewMatch[1]);
        if (!GCP_PROJECT_ID_REGEX.test(projectId)) {
          sendError(res, 400, "不正なプロジェクトIDです。");
          return;
        }
        const body = await readJsonBody(req);
        const catalog = await storage.readCatalog();
        const idx = catalog.projects.findIndex((p) => p.project_id === projectId);
        if (idx === -1) {
          sendError(res, 404, `プロジェクト "${projectId}" が見つかりません。`);
          return;
        }
        const target = catalog.projects[idx];
        if (target.status !== "active") {
          sendError(res, 409, "クローズ済みプロジェクトの棚卸し時期は更新できません。");
          return;
        }

        const nextReviewDate =
          typeof body.review_date === "string" && DATE_REGEX.test(body.review_date)
            ? body.review_date
            : addMonthsToDate(6);

        const updatedProject = {
          ...target,
          review_date: nextReviewDate,
        };
        const updatedProjects = [...catalog.projects];
        updatedProjects[idx] = updatedProject;

        const mode = storage.mode === "github" ? (body.mode || "git_pr") : "catalog_only";
        const branchName = `review/${projectId}-${nextReviewDate}`;
        const commitMessage = `chore(catalog): extend review date for ${projectId} to ${nextReviewDate}`;
        const saveResult = await storage.saveCatalog(
          { ...catalog, projects: updatedProjects },
          {
            executionMode: mode,
            branchName,
            commitMessage,
            prTitle: `[Review] ${projectId} 棚卸し完了 (${nextReviewDate} へ延長)`,
            prBody: `プロジェクト \`${projectId}\` の棚卸しを確認し、次回棚卸し時期を \`${nextReviewDate}\` に延長しました。\n\n承認者のレビュー・マージ後に反映されます。`,
          }
        );

        sendJson(res, 200, {
          ok: true,
          project: updatedProject,
          storage_mode: storage.mode,
          logs: saveResult.logs,
          pr_url: saveResult.pr_url,
          approval_notice:
            storage.mode === "github"
              ? "棚卸し更新の PR を作成しました。承認者のレビュー・マージ後に反映されます。"
              : "ローカルの projects/catalog.json の棚卸し時期を更新しました。",
          warning: saveResult.warning,
        });
        return;
      }

      // POST /api/projects/:id/close (transitions active -> pending_close)
      const closeMatch = pathname.match(/^\/api\/projects\/([^/]+)\/close$/);
      if (method === "POST" && closeMatch) {
        const projectId = decodeURIComponent(closeMatch[1]);
        if (!GCP_PROJECT_ID_REGEX.test(projectId)) {
          sendError(res, 400, "不正なプロジェクトIDです。");
          return;
        }
        const body = await readJsonBody(req);
        const closeReason = typeof body.close_reason === "string" ? body.close_reason.trim() : "";
        if (!closeReason || closeReason.length > 500) {
          sendError(res, 400, "クローズ理由を入力してください（500文字以内）。");
          return;
        }

        const catalog = await storage.readCatalog();
        const idx = catalog.projects.findIndex((p) => p.project_id === projectId);
        if (idx === -1) {
          sendError(res, 404, `プロジェクト "${projectId}" が見つかりません。`);
          return;
        }
        const target = catalog.projects[idx];
        if (target.status !== "active") {
          sendError(res, 409, `プロジェクト "${projectId}" は稼働中 (active) ではないためクローズ申請できません (現在: ${target.status})。`);
          return;
        }

        const requestedAt = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
        const requesterEmail = extractAuthenticatedEmail(req) || target.owner_email;
        const updatedProject = {
          ...target,
          status: "pending_close",
          closed_at: null,
          close_reason: closeReason,
          approval: {
            ...(target.approval || {}),
            requested_by: requesterEmail,
            requested_at: requestedAt,
            approved_by: null,
            approved_at: null,
            workflow_status: "pending_close",
          },
        };
        const updatedProjects = [...catalog.projects];
        updatedProjects[idx] = updatedProject;

        const defaultMode = storage.mode === "github" ? "git_pr" : "catalog_only";
        const mode = body.mode && ALLOWED_EXECUTION_MODES.includes(body.mode) ? body.mode : defaultMode;
        const branchName = `close/${projectId}`;
        const commitMessage = `chore(catalog): request close for ${projectId}`;
        const prTitle = `[Close] ${target.project_name} (${projectId}) のクローズ申請`;
        const prBody = [
          "## GCPプロジェクト クローズ承認申請",
          "",
          `- **プロジェクト名**: ${target.project_name}`,
          `- **プロジェクトID**: \`${projectId}\``,
          `- **クローズ申請日時**: ${requestedAt}`,
          `- **クローズ理由**: ${closeReason}`,
          "",
          "> 管理画面の「クローズ承認」ボタンまたはPRマージにより `status: \"closed\"` へ遷移し、Terraform により削除されます（GCP側で最大30日間の復旧猶予期間あり）。",
        ].join("\n");

        const saveResult = await storage.saveCatalog(
          { ...catalog, projects: updatedProjects },
          {
            executionMode: mode,
            branchName,
            commitMessage,
            prTitle,
            prBody,
          }
        );

        const diff = buildCloseProjectDiff(updatedProject);
        const approvalNotice =
          mode === "git_pr"
            ? "クローズ承認待ち (pending_close) としてPRを作成しました。一覧画面の「クローズ承認」ボタンから承認・実行できます（承認されるまでGCPプロジェクトは削除されません）。"
            : "クローズ承認待ち (pending_close) に更新しました。一覧画面の「クローズ承認」ボタンから承認するとクローズが完了します。";

        const nextCommands =
          storage.mode === "local"
            ? [
                `git checkout -b ${branchName}`,
                "git add projects/catalog.json",
                `git commit -m "${commitMessage}"`,
                `gh pr create --title "${prTitle}" --body "クローズ理由: ${closeReason}"`,
              ]
            : ["# 一覧画面の「クローズ承認」ボタンから承認すると Terraform が自動実行されます。"];

        sendJson(res, 200, {
          ok: true,
          project: updatedProject,
          mode,
          storage_mode: storage.mode,
          logs: saveResult.logs,
          diff,
          pr_url: saveResult.pr_url,
          approval_notice: approvalNotice,
          next_commands: nextCommands,
          warning: saveResult.warning,
        });
        return;
      }

      // POST /api/projects/:id/approve (pending_approval -> active, pending_close -> closed)
      const approveMatch = pathname.match(/^\/api\/projects\/([^/]+)\/approve$/);
      if (method === "POST" && approveMatch) {
        const projectId = decodeURIComponent(approveMatch[1]);
        if (!GCP_PROJECT_ID_REGEX.test(projectId)) {
          sendError(res, 400, "不正なプロジェクトIDです。");
          return;
        }
        const body = await readJsonBody(req);
        const approverEmail =
          (typeof body.approver_email === "string" ? body.approver_email.trim() : "") ||
          extractAuthenticatedEmail(req);
        if (!EMAIL_REGEX.test(approverEmail)) {
          sendError(res, 400, "承認者のメールアドレスを正しく入力してください。");
          return;
        }

        const catalog = await storage.readCatalog();
        const idx = catalog.projects.findIndex((p) => p.project_id === projectId);
        if (idx === -1) {
          sendError(res, 404, `プロジェクト "${projectId}" が見つかりません。`);
          return;
        }
        const target = catalog.projects[idx];
        if (target.status !== "pending_approval" && target.status !== "pending_close") {
          sendError(res, 409, `プロジェクト "${projectId}" は承認待ち状態ではありません (現在: ${target.status})。`);
          return;
        }

        const nowIso = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
        const isProvisionApproval = target.status === "pending_approval";
        const nextStatus = isProvisionApproval ? "active" : "closed";
        const logs = [];

        if (storage.mode === "github" && target.approval?.pr_number) {
          const mergeRes = await storage.mergePullRequest(
            target.approval.pr_number,
            `approve(${projectId}): ${isProvisionApproval ? "provision" : "close"} approved by ${approverEmail}`
          );
          if (mergeRes.log) logs.push(mergeRes.log);
        }

        const updatedProject = {
          ...target,
          status: nextStatus,
          closed_at: isProvisionApproval ? target.closed_at : nowIso,
          approval: {
            ...(target.approval || {}),
            approved_by: approverEmail,
            approved_at: nowIso,
            workflow_status: storage.mode === "github" ? "queued" : "completed",
          },
        };
        const updatedProjects = [...catalog.projects];
        updatedProjects[idx] = updatedProject;

        const saveResult = await storage.saveCatalog(
          { ...catalog, projects: updatedProjects },
          {
            executionMode: storage.mode === "github" ? "github_actions" : "catalog_only",
            commitMessage: `approve(catalog): ${isProvisionApproval ? "activate" : "close"} ${projectId} by ${approverEmail}`,
            workflowAction: "apply",
          }
        );

        logs.push(...(saveResult.logs || []));
        const approvalNotice = isProvisionApproval
          ? storage.mode === "github"
            ? `新規プロビジョニングを承認しました（承認者: ${approverEmail}）。GitHub Actions (terraform apply) を自動起動しました。`
            : `新規プロビジョニングを承認し、稼働中 (active) に更新しました（承認者: ${approverEmail}）。`
          : storage.mode === "github"
          ? `クローズを承認しました（承認者: ${approverEmail}）。GitHub Actions (terraform apply) を自動起動しました（GCP側で最大30日間復旧可能）。`
          : `クローズを承認し、クローズ済み (closed) に更新しました（承認者: ${approverEmail}）。`;

        sendJson(res, 200, {
          ok: true,
          project: updatedProject,
          storage_mode: storage.mode,
          logs,
          workflow_url: saveResult.workflow_url,
          approval_notice: approvalNotice,
          warning: saveResult.warning,
        });
        return;
      }

      // POST /api/projects/:id/reject (pending_approval -> rejected, pending_close -> active)
      const rejectMatch = pathname.match(/^\/api\/projects\/([^/]+)\/reject$/);
      if (method === "POST" && rejectMatch) {
        const projectId = decodeURIComponent(rejectMatch[1]);
        if (!GCP_PROJECT_ID_REGEX.test(projectId)) {
          sendError(res, 400, "不正なプロジェクトIDです。");
          return;
        }
        const body = await readJsonBody(req);
        const reason = typeof body.reason === "string" ? body.reason.trim() : "";
        const approverEmail =
          (typeof body.approver_email === "string" ? body.approver_email.trim() : "") ||
          extractAuthenticatedEmail(req) ||
          null;

        const catalog = await storage.readCatalog();
        const idx = catalog.projects.findIndex((p) => p.project_id === projectId);
        if (idx === -1) {
          sendError(res, 404, `プロジェクト "${projectId}" が見つかりません。`);
          return;
        }
        const target = catalog.projects[idx];
        if (target.status !== "pending_approval" && target.status !== "pending_close") {
          sendError(res, 409, `プロジェクト "${projectId}" は承認待ち状態ではありません (現在: ${target.status})。`);
          return;
        }

        const nowIso = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
        const isProvisionReject = target.status === "pending_approval";
        const updatedProject = isProvisionReject
          ? {
              ...target,
              status: "rejected",
              close_reason: reason || "承認者により却下",
              approval: {
                ...(target.approval || {}),
                approved_by: approverEmail,
                approved_at: nowIso,
                workflow_status: "rejected",
              },
            }
          : {
              ...target,
              status: "active",
              close_reason: null,
              approval: {
                ...(target.approval || {}),
                workflow_status: "completed",
              },
            };

        const updatedProjects = [...catalog.projects];
        updatedProjects[idx] = updatedProject;

        const saveResult = await storage.saveCatalog(
          { ...catalog, projects: updatedProjects },
          {
            executionMode: "catalog_only",
            commitMessage: `chore(catalog): ${isProvisionReject ? "reject" : "cancel close for"} ${projectId}`,
          }
        );

        sendJson(res, 200, {
          ok: true,
          project: updatedProject,
          storage_mode: storage.mode,
          logs: saveResult.logs,
          approval_notice: isProvisionReject
            ? `プロジェクト "${projectId}" の申請を却下 (rejected) しました。`
            : `プロジェクト "${projectId}" のクローズ申請を取り消し、稼働中 (active) に戻しました。`,
        });
        return;
      }

      // Reject unknown API paths
      if (pathname.startsWith("/api/")) {
        sendError(res, 404, "APIエンドポイントが見つかりません。");
        return;
      }

      // SPA routes: / and /projects
      if (method === "GET" && (pathname === "/" || pathname === "/projects")) {
        await serveStaticFile(res, path.join(PUBLIC_DIR, "index.html"));
        return;
      }

      // Static assets in public/
      if (method === "GET") {
        let decodedPath;
        try {
          decodedPath = decodeURIComponent(pathname);
        } catch {
          sendError(res, 400, "Bad Request");
          return;
        }
        if (decodedPath.includes("\0") || decodedPath.includes("..")) {
          sendError(res, 403, "Forbidden");
          return;
        }
        const safeRelPath = decodedPath.replace(/^\/+/, "");
        await serveStaticFile(res, path.join(PUBLIC_DIR, safeRelPath));
        return;
      }

      sendError(res, 405, "Method Not Allowed");
    } catch (err) {
      const statusCode = err && typeof err.statusCode === "number" ? err.statusCode : 500;
      const message =
        statusCode >= 500
          ? "サーバー内部エラーが発生しました。"
          : err instanceof Error
          ? err.message
          : "リクエストを処理できませんでした。";
      if (statusCode >= 500) {
        console.error("[admin-ui] Internal error:", err);
      }
      if (!res.headersSent) {
        sendError(res, statusCode, message);
      }
    }
  });

  return server;
}

const isDirectRun =
  process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;

if (isDirectRun) {
  const port = Number(process.env.PORT) || 8080;
  const host = process.env.HOST || "0.0.0.0";
  const storage = createStorageBackend();
  const server = createAppServer({ storage });

  server.listen(port, host, () => {
    const info = storage.getInfo();
    console.log(
      `[gcp-org-admin-ui] Listening on http://${host}:${port} (storage=${info.mode}${
        info.github_repo ? `, repo=${info.github_repo}` : ""
      })`
    );
  });

  const shutdown = () => {
    server.close(() => process.exit(0));
  };
  process.on("SIGINT", shutdown);
  process.on("SIGTERM", shutdown);
}
