import { describe, it } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { GitHubStorageBackend, LocalStorageBackend } from "../lib/storage.mjs";
import { DEFAULT_FOLDERS } from "../lib/schema.mjs";

describe("LocalStorageBackend", () => {
  it("reads default catalog when missing and writes atomically", async () => {
    const tmpDir = await fs.mkdtemp(path.join(os.tmpdir(), "admin-ui-local-"));
    const catalogPath = path.join(tmpDir, "projects", "catalog.json");
    try {
      const backend = new LocalStorageBackend({ catalogPath, repoRoot: tmpDir });
      assert.equal(backend.getInfo().mode, "local");

      const initial = await backend.readCatalog();
      assert.equal(initial.projects.length, 0);
      assert.equal(initial.folders.length, DEFAULT_FOLDERS.length);

      const updated = {
        ...initial,
        projects: [
          {
            project_id: "corp-int-demo-dev",
            project_name: "Demo Dev",
            folder_key: "internal",
            environment: "dev",
            owner_email: "owner@example.com",
            requester_email: "req@example.com",
            department: "Engineering",
            cost_center: "CC-1001",
            purpose: "テスト",
            apis: ["storage.googleapis.com"],
            monthly_budget_jpy: 10000,
            review_date: "2027-06-01",
            status: "active",
            created_at: "2026-12-05T00:00:00Z",
            closed_at: null,
            close_reason: null,
            org_policy_overrides: { allow_external_ip: false, allow_sa_key_creation: false },
          },
        ],
      };

      const saveRes = await backend.saveCatalog(updated, { executionMode: "catalog_only" });
      assert.ok(saveRes.logs.length > 0);

      const reread = await backend.readCatalog();
      assert.equal(reread.projects.length, 1);
      assert.equal(reread.projects[0].project_id, "corp-int-demo-dev");
    } finally {
      await fs.rm(tmpDir, { recursive: true, force: true });
    }
  });
});

describe("GitHubStorageBackend (mocked fetch)", () => {
  it("reads catalog via GitHub Contents API and creates branch + PR in git_pr mode", async () => {
    const calls = [];
    const sampleCatalog = {
      version: "1.0",
      folders: DEFAULT_FOLDERS,
      projects: [],
    };
    const encoded = Buffer.from(JSON.stringify(sampleCatalog), "utf-8").toString("base64");

    const mockFetch = async (url, init = {}) => {
      const method = init.method || "GET";
      calls.push({ method, url, body: init.body ? JSON.parse(init.body) : null });

      if (method === "GET" && url.includes("/contents/projects/catalog.json")) {
        return new Response(JSON.stringify({ sha: "file-sha-123", content: encoded }), { status: 200 });
      }
      if (method === "GET" && url.includes("/git/ref/heads/main")) {
        return new Response(JSON.stringify({ object: { sha: "base-commit-sha-456" } }), { status: 200 });
      }
      if (method === "POST" && url.includes("/git/refs")) {
        return new Response(JSON.stringify({ ref: "refs/heads/provision/corp-int-test-dev" }), { status: 201 });
      }
      if (method === "PUT" && url.includes("/contents/projects/catalog.json")) {
        return new Response(JSON.stringify({ content: { sha: "new-file-sha-789" } }), { status: 200 });
      }
      if (method === "POST" && url.includes("/pulls")) {
        return new Response(
          JSON.stringify({ html_url: "https://github.com/suzutatsu/gcp-org-project-template/pull/42" }),
          { status: 201 }
        );
      }
      return new Response(JSON.stringify({ message: "unexpected call" }), { status: 500 });
    };

    const backend = new GitHubStorageBackend({
      token: "ghp_test_token",
      repo: "suzutatsu/gcp-org-project-template",
      branch: "main",
      fetchImpl: mockFetch,
    });

    assert.equal(backend.getInfo().mode, "github");
    const cat = await backend.readCatalog();
    assert.equal(cat.folders.length, 4);

    const res = await backend.saveCatalog(cat, {
      executionMode: "git_pr",
      branchName: "provision/corp-int-test-dev",
      commitMessage: "feat(catalog): provision corp-int-test-dev",
      prTitle: "[Provision] Test",
      prBody: "PR body",
    });

    assert.equal(res.pr_url, "https://github.com/suzutatsu/gcp-org-project-template/pull/42");
    assert.ok(calls.some((c) => c.method === "POST" && c.url.includes("/git/refs")));
    assert.ok(
      calls.some(
        (c) =>
          c.method === "PUT" &&
          c.url.includes("/contents/projects/catalog.json") &&
          c.body?.branch === "provision/corp-int-test-dev" &&
          c.body?.sha === "file-sha-123"
      )
    );
    assert.ok(calls.some((c) => c.method === "POST" && c.url.includes("/pulls")));
  });

  it("commits directly and triggers workflow_dispatch in github_actions mode", async () => {
    const calls = [];
    const encoded = Buffer.from(
      JSON.stringify({ version: "1.0", folders: DEFAULT_FOLDERS, projects: [] }),
      "utf-8"
    ).toString("base64");

    const mockFetch = async (url, init = {}) => {
      const method = init.method || "GET";
      calls.push({ method, url });
      if (method === "GET" && url.includes("/contents/")) {
        return new Response(JSON.stringify({ sha: "sha-1", content: encoded }), { status: 200 });
      }
      if (method === "PUT" && url.includes("/contents/")) {
        return new Response(JSON.stringify({ content: { sha: "sha-2" } }), { status: 200 });
      }
      if (method === "POST" && url.includes("/actions/workflows/terraform-projects.yml/dispatches")) {
        return new Response(null, { status: 204 });
      }
      return new Response("unexpected", { status: 500 });
    };

    const backend = new GitHubStorageBackend({
      token: "ghp_test_token",
      repo: "suzutatsu/gcp-org-project-template",
      fetchImpl: mockFetch,
    });

    const res = await backend.saveCatalog(
      { version: "1.0", folders: DEFAULT_FOLDERS, projects: [] },
      { executionMode: "github_actions" }
    );
    assert.ok(res.workflow_url.includes("terraform-projects.yml"));
    assert.ok(calls.some((c) => c.method === "POST" && c.url.includes("/dispatches")));
  });
});
