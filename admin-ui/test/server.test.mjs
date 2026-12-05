import { describe, it } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { createAppServer } from "../server.mjs";
import { LocalStorageBackend } from "../lib/storage.mjs";
import { DEFAULT_FOLDERS } from "../lib/schema.mjs";

async function startTestServer() {
  const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), "admin-ui-srv-"));
  const catalogPath = path.join(tmpDir, "projects", "catalog.json");
  await fs.mkdir(path.dirname(catalogPath), { recursive: true });
  await fs.writeFile(
    catalogPath,
    JSON.stringify({ version: "1.0", folders: DEFAULT_FOLDERS, projects: [] }, null, 2),
    "utf-8"
  );

  const storage = new LocalStorageBackend({ catalogPath, repoRoot: tmpDir });
  const server = createAppServer({ storage, geminiApiKey: "" });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address();
  const baseUrl = `http://127.0.0.1:${port}`;

  return {
    baseUrl,
    close: async () => {
      await new Promise((resolve) => server.close(resolve));
      await fs.rm(tmpDir, { recursive: true, force: true });
    },
  };
}

describe("HTTP Server & API integration", () => {
  it("serves /healthz, HTML routes, security headers, IAP user email, and blocks path traversal", async () => {
    const ctx = await startTestServer();
    try {
      const healthRes = await fetch(`${ctx.baseUrl}/healthz`);
      assert.equal(healthRes.status, 200);
      assert.equal(healthRes.headers.get("x-content-type-options"), "nosniff");
      assert.equal(healthRes.headers.get("x-frame-options"), "DENY");
      assert.ok(healthRes.headers.get("content-security-policy")?.includes("default-src 'self'"));
      const health = await healthRes.json();
      assert.equal(health.status, "ok");
      assert.equal(health.storage_mode, "local");

      const rootRes = await fetch(`${ctx.baseUrl}/`);
      assert.equal(rootRes.status, 200);
      assert.ok((await rootRes.text()).includes("GCP Project Admin"));

      const projectsHtmlRes = await fetch(`${ctx.baseUrl}/projects`);
      assert.equal(projectsHtmlRes.status, 200);

      const iapListRes = await fetch(`${ctx.baseUrl}/api/projects`, {
        headers: { "X-Goog-Authenticated-User-Email": "accounts.google.com:admin@example.com" },
      });
      assert.equal(iapListRes.status, 200);
      const iapListData = await iapListRes.json();
      assert.equal(iapListData.current_user_email, "admin@example.com");

      const wfRes = await fetch(`${ctx.baseUrl}/api/workflow-runs`);
      assert.equal(wfRes.status, 200);
      const wfData = await wfRes.json();
      assert.equal(wfData.ok, true);
      assert.deepEqual(wfData.runs, []);

      const traversalRes = await fetch(`${ctx.baseUrl}/..%2Fserver.mjs`);
      assert.equal(traversalRes.status, 403);
    } finally {
      await ctx.close();
    }
  });

  it("supports full approval lifecycle: extract -> provision (pending_approval) -> approve (active) -> review -> close (pending_close) -> reject (active) -> close -> approve (closed)", async () => {
    const ctx = await startTestServer();
    try {
      // 1. Extract
      const exRes = await fetch(`${ctx.baseUrl}/api/extract`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text: "本番環境で顧客向けサービスを作りたいです。BigQuery使用。" }),
      });
      assert.equal(exRes.status, 200);
      const exData = await exRes.json();
      assert.equal(exData.extracted.environment, "prod");
      assert.equal(exData.extracted.folder_key, "external");
      assert.ok(exData.missing_fields.includes("owner_email"));

      // 2. Provision -> pending_approval
      const provRes = await fetch(`${ctx.baseUrl}/api/provision`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          mode: "catalog_only",
          project: {
            project_id: "corp-ext-shop-prod",
            project_name: "External Shop Prod",
            folder_key: "external",
            environment: "prod",
            owner_email: "tanaka@example.com",
            requester_email: "sato@example.com",
            department: "Product",
            cost_center: "CC-3001",
            purpose: "顧客向けEC基盤の本番環境",
            apis: ["bigquery.googleapis.com", "run.googleapis.com"],
            monthly_budget_jpy: 120000,
            review_date: "2027-06-01",
            org_policy_overrides: { allow_external_ip: false, allow_sa_key_creation: false },
          },
        }),
      });
      assert.equal(provRes.status, 201);
      const provData = await provRes.json();
      assert.equal(provData.ok, true);
      assert.equal(provData.project.status, "pending_approval");
      assert.equal(provData.project.approval.requested_by, "sato@example.com");

      // Duplicate ID must be rejected
      const dupRes = await fetch(`${ctx.baseUrl}/api/provision`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          mode: "catalog_only",
          project: provData.project,
        }),
      });
      assert.equal(dupRes.status, 400);

      // 3. Approve provision -> active
      const approveProvRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/approve`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ approver_email: "approver@example.com" }),
      });
      assert.equal(approveProvRes.status, 200);
      const approveProvData = await approveProvRes.json();
      assert.equal(approveProvData.project.status, "active");
      assert.equal(approveProvData.project.approval.approved_by, "approver@example.com");

      // 4. List KPI check
      const listRes = await fetch(`${ctx.baseUrl}/api/projects`);
      assert.equal(listRes.status, 200);
      const listData = await listRes.json();
      assert.equal(listData.summary.total, 1);
      assert.equal(listData.summary.active, 1);
      assert.equal(listData.summary.pending_total, 0);

      // 5. Review extend
      const revRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/review`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ review_date: "2027-12-01" }),
      });
      assert.equal(revRes.status, 200);
      const revData = await revRes.json();
      assert.equal(revData.project.review_date, "2027-12-01");

      // 6. Close request (reject empty reason first) -> pending_close
      const badCloseRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/close`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ close_reason: "   " }),
      });
      assert.equal(badCloseRes.status, 400);

      const closeReqRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/close`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ close_reason: "サービス終了のためクローズ" }),
      });
      assert.equal(closeReqRes.status, 200);
      const closeReqData = await closeReqRes.json();
      assert.equal(closeReqData.project.status, "pending_close");
      assert.equal(closeReqData.project.closed_at, null);

      // 7. Cancel close request (reject pending_close -> active)
      const cancelCloseRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/reject`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({}),
      });
      assert.equal(cancelCloseRes.status, 200);
      const cancelCloseData = await cancelCloseRes.json();
      assert.equal(cancelCloseData.project.status, "active");
      assert.equal(cancelCloseData.project.close_reason, null);

      // 8. Close request again -> approve -> closed
      const closeReq2 = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/close`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ close_reason: "正式終了のためクローズ" }),
      });
      assert.equal(closeReq2.status, 200);

      const approveCloseRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/approve`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ approver_email: "approver@example.com" }),
      });
      assert.equal(approveCloseRes.status, 200);
      const approveCloseData = await approveCloseRes.json();
      assert.equal(approveCloseData.project.status, "closed");
      assert.ok(approveCloseData.project.closed_at);

      // Closing again returns 409
      const recloseRes = await fetch(`${ctx.baseUrl}/api/projects/corp-ext-shop-prod/close`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ close_reason: "重複" }),
      });
      assert.equal(recloseRes.status, 409);
    } finally {
      await ctx.close();
    }
  });

  it("supports rejecting a pending_approval request", async () => {
    const ctx = await startTestServer();
    try {
      const provRes = await fetch(`${ctx.baseUrl}/api/provision`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          mode: "catalog_only",
          project: {
            project_id: "corp-sbx-reject-test",
            project_name: "Reject Test",
            folder_key: "sandbox",
            environment: "test",
            owner_email: "a@example.com",
            requester_email: "b@example.com",
            department: "Engineering",
            cost_center: "CC-9999",
            purpose: "却下フローテスト",
            apis: ["storage.googleapis.com"],
            monthly_budget_jpy: 10000,
            review_date: "2027-06-01",
            org_policy_overrides: { allow_external_ip: false, allow_sa_key_creation: false },
          },
        }),
      });
      assert.equal(provRes.status, 201);

      const rejRes = await fetch(`${ctx.baseUrl}/api/projects/corp-sbx-reject-test/reject`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ reason: "予算未承認のため却下", approver_email: "approver@example.com" }),
      });
      assert.equal(rejRes.status, 200);
      const rejData = await rejRes.json();
      assert.equal(rejData.project.status, "rejected");
      assert.equal(rejData.project.close_reason, "予算未承認のため却下");
    } finally {
      await ctx.close();
    }
  });
});
