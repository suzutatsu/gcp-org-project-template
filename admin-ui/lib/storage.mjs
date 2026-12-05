import fs from "node:fs/promises";
import path from "node:path";
import crypto from "node:crypto";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";
import { DEFAULT_FOLDERS } from "./schema.mjs";

const execFileAsync = promisify(execFile);
const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ADMIN_UI_DIR = path.resolve(__dirname, "..");

function normalizeCatalog(parsed) {
  return {
    version: parsed?.version || "1.0",
    folders: Array.isArray(parsed?.folders) && parsed.folders.length > 0 ? parsed.folders : DEFAULT_FOLDERS,
    projects: Array.isArray(parsed?.projects) ? parsed.projects : [],
  };
}

export class LocalStorageBackend {
  constructor(options = {}) {
    this.mode = "local";
    const configuredPath = options.catalogPath || process.env.CATALOG_PATH;
    this.catalogPath = configuredPath
      ? path.resolve(ADMIN_UI_DIR, configuredPath)
      : path.resolve(ADMIN_UI_DIR, "..", "projects", "catalog.json");
    this.repoRoot = options.repoRoot || path.resolve(ADMIN_UI_DIR, "..");
  }

  getInfo() {
    return {
      mode: "local",
      label: "Local",
      catalog_path: path.relative(this.repoRoot, this.catalogPath) || this.catalogPath,
    };
  }

  async readCatalog() {
    try {
      const raw = await fs.readFile(this.catalogPath, "utf-8");
      return normalizeCatalog(JSON.parse(raw));
    } catch (err) {
      if (err && err.code === "ENOENT") {
        return normalizeCatalog({});
      }
      throw err;
    }
  }

  async writeCatalogAtomic(catalog) {
    const dir = path.dirname(this.catalogPath);
    await fs.mkdir(dir, { recursive: true });
    const tmpName = `.catalog.${crypto.randomBytes(6).toString("hex")}.tmp`;
    const tmpPath = path.join(dir, tmpName);
    const content = `${JSON.stringify(catalog, null, 2)}\n`;
    await fs.writeFile(tmpPath, content, "utf-8");
    await fs.rename(tmpPath, this.catalogPath);
  }

  async saveCatalog(catalog, opts = {}) {
    const executionMode = opts.executionMode || "catalog_only";
    const logs = [];
    let pr_url;
    let warning;

    await this.writeCatalogAtomic(catalog);
    logs.push(`[Local] ${path.relative(this.repoRoot, this.catalogPath)} をアトミックに更新しました。`);

    if (executionMode === "git_pr") {
      const branchName = opts.branchName || `provision/${Date.now()}`;
      const commitMessage = opts.commitMessage || "chore(catalog): update projects/catalog.json";
      try {
        await execFileAsync("git", ["rev-parse", "--is-inside-work-tree"], { cwd: this.repoRoot });
        await execFileAsync("git", ["checkout", "-b", branchName], { cwd: this.repoRoot });
        await execFileAsync("git", ["add", this.catalogPath], { cwd: this.repoRoot });
        await execFileAsync("git", ["commit", "-m", commitMessage], { cwd: this.repoRoot });
        logs.push(`[Git] ブランチ "${branchName}" にコミットを作成しました。`);
        try {
          const { stdout } = await execFileAsync(
            "gh",
            [
              "pr",
              "create",
              "--title",
              opts.prTitle || commitMessage,
              "--body",
              opts.prBody || "Updated via GCP Project Admin UI",
            ],
            { cwd: this.repoRoot }
          );
          pr_url = stdout.trim();
          logs.push(`[GitHub] Pull Request を作成しました: ${pr_url}`);
        } catch (ghErr) {
          warning = `ローカルコミットは完了しましたが、gh pr create をスキップしました (${
            ghErr instanceof Error ? ghErr.message.split("\n")[0] : "gh未設定"
          })`;
          logs.push(`[Warn] ${warning}`);
        }
      } catch (gitErr) {
        warning = `catalog.json は更新済みですが、Gitブランチ/PR作成をスキップしました (${
          gitErr instanceof Error ? gitErr.message.split("\n")[0] : "git未設定"
        })`;
        logs.push(`[Warn] ${warning}`);
      }
    } else if (executionMode === "github_actions") {
      warning =
        "Localモードのため GitHub Actions は自動起動されませんでした。Cloud Run 等の環境で GITHUB_TOKEN / GITHUB_REPO を設定すると直接トリガーできます。";
      logs.push(`[Info] ${warning}`);
    }

    return { logs, pr_url, warning };
  }

  async mergePullRequest() {
    return { merged: false, log: "[Local] ローカルモードのため PR マージはスキップしました。" };
  }

  async listWorkflowRuns() {
    return [];
  }
}

export class GitHubStorageBackend {
  constructor(options) {
    this.mode = "github";
    this.token = options.token;
    this.repo = options.repo; // "owner/repo"
    this.branch = options.branch || "main";
    this.catalogPath = options.catalogPath || "projects/catalog.json";
    this.workflowFile = options.workflowFile || "terraform-projects.yml";
    this.apiBase = (options.apiBase || "https://api.github.com").replace(/\/+$/, "");
    this.fetchImpl = options.fetchImpl || globalThis.fetch;

    if (!this.token || !this.repo || !/^[^/]+\/[^/]+$/.test(this.repo)) {
      throw new Error("GitHubStorageBackend requires valid token and repo (owner/repo)");
    }
  }

  getInfo() {
    return {
      mode: "github",
      label: "GitHub API",
      github_repo: this.repo,
      github_branch: this.branch,
      catalog_path: this.catalogPath,
    };
  }

  async ghRequest(method, apiPath, body) {
    const url = `${this.apiBase}${apiPath}`;
    const headers = {
      Authorization: `Bearer ${this.token}`,
      Accept: "application/vnd.github+json",
      "X-GitHub-Api-Version": "2022-11-28",
      "User-Agent": "gcp-org-admin-ui",
    };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    const res = await this.fetchImpl(url, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    if (res.status === 204) {
      return { status: 204, data: null };
    }
    const text = await res.text();
    let data = null;
    try {
      data = text ? JSON.parse(text) : null;
    } catch {
      data = { message: text };
    }
    if (!res.ok) {
      const msg = data?.message || `HTTP ${res.status}`;
      const error = new Error(`GitHub API エラー (${method} ${apiPath}): ${msg}`);
      error.status = res.status;
      throw error;
    }
    return { status: res.status, data };
  }

  async readCatalogWithSha(ref = this.branch) {
    const encodedPath = this.catalogPath
      .split("/")
      .map((s) => encodeURIComponent(s))
      .join("/");
    try {
      const { data } = await this.ghRequest(
        "GET",
        `/repos/${this.repo}/contents/${encodedPath}?ref=${encodeURIComponent(ref)}`
      );
      const contentStr = Buffer.from(String(data.content || "").replace(/\n/g, ""), "base64").toString("utf-8");
      return {
        catalog: normalizeCatalog(JSON.parse(contentStr)),
        sha: data.sha || null,
      };
    } catch (err) {
      if (err && err.status === 404) {
        return { catalog: normalizeCatalog({}), sha: null };
      }
      throw err;
    }
  }

  async readCatalog() {
    const { catalog } = await this.readCatalogWithSha(this.branch);
    return catalog;
  }

  async saveCatalog(catalog, opts = {}) {
    const executionMode = opts.executionMode || "catalog_only";
    const commitMessage = opts.commitMessage || "chore(catalog): update projects/catalog.json";
    const logs = [];
    let pr_url;
    let workflow_url;
    let warning;

    const encodedPath = this.catalogPath
      .split("/")
      .map((s) => encodeURIComponent(s))
      .join("/");
    const contentBase64 = Buffer.from(`${JSON.stringify(catalog, null, 2)}\n`, "utf-8").toString("base64");

    const { sha: currentFileSha } = await this.readCatalogWithSha(this.branch);

    if (executionMode === "git_pr") {
      const branchName = opts.branchName || `provision/catalog-${Date.now()}`;
      const { data: refData } = await this.ghRequest(
        "GET",
        `/repos/${this.repo}/git/ref/heads/${encodeURIComponent(this.branch)}`
      );
      const baseSha = refData?.object?.sha;
      if (!baseSha) {
        throw new Error(`ベースブランチ "${this.branch}" のコミットSHAを取得できませんでした。`);
      }

      await this.ghRequest("POST", `/repos/${this.repo}/git/refs`, {
        ref: `refs/heads/${branchName}`,
        sha: baseSha,
      });
      logs.push(`[GitHub API] ブランチ "${branchName}" を作成しました。`);

      const putBody = {
        message: commitMessage,
        content: contentBase64,
        branch: branchName,
      };
      if (currentFileSha) putBody.sha = currentFileSha;

      await this.ghRequest("PUT", `/repos/${this.repo}/contents/${encodedPath}`, putBody);
      logs.push(`[GitHub API] ${this.catalogPath} を "${branchName}" へコミットしました。`);

      const { data: prData } = await this.ghRequest("POST", `/repos/${this.repo}/pulls`, {
        title: opts.prTitle || commitMessage,
        head: branchName,
        base: this.branch,
        body: opts.prBody || "GCP Project Admin UI から作成された変更です。",
      });
      pr_url = prData?.html_url;
      const pr_number = prData?.number || null;
      logs.push(`[GitHub API] Pull Request #${pr_number || ""} を作成しました: ${pr_url || "(created)"}`);
      return { logs, pr_url, pr_number, workflow_url, warning };
    } else {
      const putBody = {
        message: commitMessage,
        content: contentBase64,
        branch: this.branch,
      };
      if (currentFileSha) putBody.sha = currentFileSha;

      await this.ghRequest("PUT", `/repos/${this.repo}/contents/${encodedPath}`, putBody);
      logs.push(`[GitHub API] ${this.catalogPath} を "${this.branch}" ブランチへ直接コミットしました。`);

      if (executionMode === "github_actions") {
        try {
          await this.ghRequest(
            "POST",
            `/repos/${this.repo}/actions/workflows/${encodeURIComponent(this.workflowFile)}/dispatches`,
            {
              ref: this.branch,
              inputs: {
                action: opts.workflowAction || "plan",
              },
            }
          );
          workflow_url = `https://github.com/${this.repo}/actions/workflows/${this.workflowFile}`;
          logs.push(`[GitHub Actions] ${this.workflowFile} (workflow_dispatch) をトリガーしました。`);
        } catch (wfErr) {
          warning = `catalog.json のコミットは成功しましたが、workflow_dispatch の起動に失敗しました (${
            wfErr instanceof Error ? wfErr.message : "unknown error"
          })`;
          logs.push(`[Warn] ${warning}`);
        }
      }
    }

    return { logs, pr_url, pr_number: null, workflow_url, warning };
  }

  async mergePullRequest(prNumber, commitTitle) {
    if (!prNumber) return { merged: false, log: null };
    try {
      await this.ghRequest("PUT", `/repos/${this.repo}/pulls/${prNumber}/merge`, {
        commit_title: commitTitle || `Merge PR #${prNumber}`,
        merge_method: "squash",
      });
      return { merged: true, log: `[GitHub API] Pull Request #${prNumber} をマージしました。` };
    } catch (err) {
      return {
        merged: false,
        log: `[Warn] PR #${prNumber} のマージをスキップしました (${err instanceof Error ? err.message : "unknown"})`,
      };
    }
  }

  async listWorkflowRuns(limit = 10) {
    const { data } = await this.ghRequest(
      "GET",
      `/repos/${this.repo}/actions/workflows/${encodeURIComponent(this.workflowFile)}/runs?per_page=${limit}`
    );
    const runs = Array.isArray(data?.workflow_runs) ? data.workflow_runs : [];
    return runs.map((r) => ({
      id: r.id,
      name: r.name,
      display_title: r.display_title,
      status: r.status,
      conclusion: r.conclusion,
      html_url: r.html_url,
      created_at: r.created_at,
      updated_at: r.updated_at,
    }));
  }
}

export function createStorageBackend(options = {}) {
  const token = options.githubToken ?? process.env.GITHUB_TOKEN;
  const repo = options.githubRepo ?? process.env.GITHUB_REPO ?? process.env.GITHUB_REPOSITORY;

  if (token && repo) {
    return new GitHubStorageBackend({
      token,
      repo,
      branch: options.githubBranch ?? process.env.GITHUB_BRANCH ?? "main",
      catalogPath: options.githubCatalogPath ?? process.env.GITHUB_CATALOG_PATH ?? "projects/catalog.json",
      workflowFile: options.githubWorkflowFile ?? process.env.GITHUB_WORKFLOW_FILE ?? "terraform-projects.yml",
      apiBase: options.githubApiBase,
      fetchImpl: options.fetchImpl,
    });
  }

  return new LocalStorageBackend({
    catalogPath: options.catalogPath,
    repoRoot: options.repoRoot,
  });
}
