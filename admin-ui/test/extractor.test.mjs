import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { extractProjectRequest } from "../lib/extractor.mjs";
import { DEFAULT_FOLDERS } from "../lib/schema.mjs";
import { SAMPLE_REQUESTS } from "../lib/samples.mjs";

describe("extractor (rule-based)", () => {
  it("extracts all fields from a complete BigQuery analytics request", async () => {
    const sample = SAMPLE_REQUESTS.find((s) => s.id === "bigquery-analytics");
    const res = await extractProjectRequest(sample.text, DEFAULT_FOLDERS, { geminiApiKey: "" });

    assert.equal(res.method, "rule-based");
    assert.equal(res.extracted.project_name, "Marketing DWH Analytics Dev");
    assert.equal(res.extracted.project_id, "corp-int-mkt-dwh-dev");
    assert.equal(res.extracted.folder_key, "internal");
    assert.equal(res.extracted.environment, "dev");
    assert.equal(res.extracted.owner_email, "suzuki@example.com");
    assert.equal(res.extracted.requester_email, "takahashi@example.com");
    assert.equal(res.extracted.cost_center, "CC-2040");
    assert.equal(res.extracted.monthly_budget_jpy, 80000);
    assert.equal(res.extracted.review_date, "2027-06-30");
    assert.ok(res.extracted.apis.includes("bigquery.googleapis.com"));
    assert.ok(res.extracted.apis.includes("storage.googleapis.com"));
    assert.ok(res.extracted.apis.includes("aiplatform.googleapis.com"));
    assert.equal(res.missing_fields.length, 0);
  });

  it("detects sandbox environment, relative review date, and external IP override warning", async () => {
    const sample = SAMPLE_REQUESTS.find((s) => s.id === "poc-sandbox");
    const fixedNow = new Date("2026-12-05T00:00:00Z");
    const res = await extractProjectRequest(sample.text, DEFAULT_FOLDERS, {
      geminiApiKey: "",
      now: fixedNow,
    });

    assert.equal(res.extracted.folder_key, "sandbox");
    assert.equal(res.extracted.environment, "sandbox");
    assert.equal(res.extracted.monthly_budget_jpy, 30000);
    assert.equal(res.extracted.review_date, "2027-06-05");
    assert.equal(res.extracted.org_policy_overrides?.allow_external_ip, true);
    assert.ok(res.warnings.some((w) => w.includes("allow_external_ip")));
    assert.ok(res.missing_fields.includes("project_id"));
    assert.ok(res.suggested_project_id.startsWith("corp-sbx-"));
  });

  it("reports missing_fields for incomplete Slack requests and detects prod + external folder", async () => {
    const sample = SAMPLE_REQUESTS.find((s) => s.id === "incomplete-slack");
    const res = await extractProjectRequest(sample.text, DEFAULT_FOLDERS, { geminiApiKey: "" });

    assert.equal(res.extracted.environment, "prod");
    assert.equal(res.extracted.folder_key, "external");
    assert.equal(res.extracted.requester_email, "watanabe@example.com");
    assert.ok(res.extracted.apis.includes("run.googleapis.com"));
    assert.ok(res.extracted.apis.includes("storage.googleapis.com"));
    assert.ok(res.missing_fields.includes("project_name"));
    assert.ok(res.missing_fields.includes("owner_email"));
    assert.ok(res.missing_fields.includes("cost_center"));
    assert.ok(res.missing_fields.includes("monthly_budget_jpy"));
  });

  it("extracts test and stg environments accurately", async () => {
    const resTest = await extractProjectRequest("テスト環境でAPI検証をしたいです。", DEFAULT_FOLDERS, {
      geminiApiKey: "",
    });
    assert.equal(resTest.extracted.environment, "test");

    const resStg = await extractProjectRequest("環境: stg\nフォルダ: admin", DEFAULT_FOLDERS, {
      geminiApiKey: "",
    });
    assert.equal(resStg.extracted.environment, "stg");
    assert.equal(resStg.extracted.folder_key, "admin");
  });
});
