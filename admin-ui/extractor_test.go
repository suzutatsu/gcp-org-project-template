package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestExtractCompleteBigQueryRequest(t *testing.T) {
	var text string
	for _, s := range sampleRequests {
		if s.ID == "bigquery-analytics" {
			text = s.Text
			break
		}
	}
	res := extractProjectRequest(context.Background(), text, defaultFolders, ExtractOptions{
		Now: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
	})

	if res.Method != "rule-based" {
		t.Fatalf("expected rule-based, got %q", res.Method)
	}
	if res.Extracted.ProjectName != "Marketing DWH Analytics Dev" {
		t.Errorf("unexpected project_name: %q", res.Extracted.ProjectName)
	}
	if res.Extracted.ProjectID != "corp-int-mkt-dwh-dev" {
		t.Errorf("unexpected project_id: %q", res.Extracted.ProjectID)
	}
	if res.Extracted.FolderKey != "internal" {
		t.Errorf("unexpected folder_key: %q", res.Extracted.FolderKey)
	}
	if res.Extracted.Environment != "dev" {
		t.Errorf("unexpected environment: %q", res.Extracted.Environment)
	}
	if res.Extracted.OwnerEmail != "suzuki@example.com" {
		t.Errorf("unexpected owner_email: %q", res.Extracted.OwnerEmail)
	}
	if res.Extracted.RequesterEmail != "takahashi@example.com" {
		t.Errorf("unexpected requester_email: %q", res.Extracted.RequesterEmail)
	}
	if res.Extracted.CostCenter != "CC-2040" {
		t.Errorf("unexpected cost_center: %q", res.Extracted.CostCenter)
	}
	if res.Extracted.MonthlyBudgetJPY == nil || *res.Extracted.MonthlyBudgetJPY != 80000 {
		t.Errorf("unexpected monthly_budget_jpy: %v", res.Extracted.MonthlyBudgetJPY)
	}
	if res.Extracted.ReviewDate != "2027-06-30" {
		t.Errorf("unexpected review_date: %q", res.Extracted.ReviewDate)
	}
	if !slices.Contains(res.Extracted.APIs, "bigquery.googleapis.com") ||
		!slices.Contains(res.Extracted.APIs, "storage.googleapis.com") ||
		!slices.Contains(res.Extracted.APIs, "aiplatform.googleapis.com") {
		t.Errorf("missing expected APIs: %v", res.Extracted.APIs)
	}
	if len(res.MissingFields) != 0 {
		t.Errorf("expected no missing fields, got %v", res.MissingFields)
	}
}

func TestExtractPoCSandboxRequest(t *testing.T) {
	var text string
	for _, s := range sampleRequests {
		if s.ID == "poc-sandbox" {
			text = s.Text
			break
		}
	}
	fixedNow := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	res := extractProjectRequest(context.Background(), text, defaultFolders, ExtractOptions{Now: fixedNow})

	if res.Extracted.FolderKey != "sandbox" {
		t.Errorf("expected sandbox folder, got %q", res.Extracted.FolderKey)
	}
	if res.Extracted.Environment != "sandbox" {
		t.Errorf("expected sandbox env, got %q", res.Extracted.Environment)
	}
	if res.Extracted.MonthlyBudgetJPY == nil || *res.Extracted.MonthlyBudgetJPY != 30000 {
		t.Errorf("expected 30000 budget, got %v", res.Extracted.MonthlyBudgetJPY)
	}
	if res.Extracted.ReviewDate != "2027-06-05" {
		t.Errorf("expected 2027-06-05 review_date, got %q", res.Extracted.ReviewDate)
	}
	if res.Extracted.OrgPolicyOverrides == nil || !res.Extracted.OrgPolicyOverrides.AllowExternalIP {
		t.Errorf("expected allow_external_ip=true")
	}
	if !slices.Contains(res.MissingFields, "project_id") {
		t.Errorf("expected project_id in missing_fields: %v", res.MissingFields)
	}
	if !strings.HasPrefix(res.SuggestedProjectID, "corp-sbx-") {
		t.Errorf("unexpected suggested_project_id: %q", res.SuggestedProjectID)
	}
}

func TestExtractIncompleteAndEnvironments(t *testing.T) {
	var text string
	for _, s := range sampleRequests {
		if s.ID == "incomplete-slack" {
			text = s.Text
			break
		}
	}
	res := extractProjectRequest(context.Background(), text, defaultFolders, ExtractOptions{})
	if res.Extracted.Environment != "prod" {
		t.Errorf("expected prod, got %q", res.Extracted.Environment)
	}
	if res.Extracted.FolderKey != "external" {
		t.Errorf("expected external, got %q", res.Extracted.FolderKey)
	}
	if !slices.Contains(res.MissingFields, "owner_email") || !slices.Contains(res.MissingFields, "cost_center") {
		t.Errorf("expected missing owner_email & cost_center, got %v", res.MissingFields)
	}

	testRes := extractProjectRequest(context.Background(), "テスト環境でAPI検証をしたいです。", defaultFolders, ExtractOptions{})
	if testRes.Extracted.Environment != "test" {
		t.Errorf("expected test env, got %q", testRes.Extracted.Environment)
	}

	stgRes := extractProjectRequest(context.Background(), "環境: stg\nフォルダ: admin", defaultFolders, ExtractOptions{})
	if stgRes.Extracted.Environment != "stg" || stgRes.Extracted.FolderKey != "admin" {
		t.Errorf("expected stg/admin, got %q/%q", stgRes.Extracted.Environment, stgRes.Extracted.FolderKey)
	}
}

func TestValidateNewProject(t *testing.T) {
	cat := Catalog{
		Version: "1.0",
		Folders: defaultFolders,
		Projects: []Project{
			{ProjectID: "corp-int-existing-dev"},
		},
	}

	_, errs := validateNewProject(&NewProjectInput{
		ProjectID:        "corp-int-existing-dev",
		ProjectName:      "Dup",
		FolderKey:        "internal",
		Environment:      "dev",
		OwnerEmail:       "a@example.com",
		RequesterEmail:   "b@example.com",
		Department:       "Eng",
		CostCenter:       "CC-1",
		Purpose:          "test",
		MonthlyBudgetJPY: 1000,
		ReviewDate:       "2027-06-01",
	}, cat, time.Now())
	if len(errs) == 0 {
		t.Fatalf("expected duplicate project_id error")
	}

	proj, errs := validateNewProject(&NewProjectInput{
		ProjectID:        "corp-int-valid-test",
		ProjectName:      "Valid Test",
		FolderKey:        "internal",
		Environment:      "test",
		OwnerEmail:       "a@example.com",
		RequesterEmail:   "b@example.com",
		Department:       "Eng",
		CostCenter:       "CC-1",
		Purpose:          "テスト用途",
		APIs:             []string{"bigquery.googleapis.com"},
		MonthlyBudgetJPY: 25000,
		ReviewDate:       "2027-06-01",
	}, cat, time.Now())
	if len(errs) > 0 {
		t.Fatalf("unexpected validation errors: %v", errs)
	}
	if proj.Status != "pending_approval" {
		t.Errorf("expected pending_approval, got %q", proj.Status)
	}
}
