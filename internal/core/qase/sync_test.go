package qase

import (
	"testing"
)

func TestBuildBaselineAndComputeSyncPlan(t *testing.T) {
	doc := ExportDocument{
		Suites: []ExportSuite{
			{
				ID:    100,
				Title: "Auth",
				Cases: []ExportCase{
					{ID: 1, Title: "Login works", Priority: "high", Severity: "normal", Type: "functional", Behavior: "positive", StepsType: "classic"},
					{ID: 2, Title: "Logout works", Priority: "low", Severity: "normal", Type: "functional", Behavior: "positive", StepsType: "classic"},
				},
				Suites: []ExportSuite{},
			},
		},
	}

	baseline := BuildBaseline("S52", 100, doc)
	plan0 := ComputeSyncPlan(baseline, doc)
	if len(plan0.SuitesToCreate)+len(plan0.SuitesToUpdate)+len(plan0.SuitesToDelete)+
		len(plan0.CasesToCreate)+len(plan0.CasesToUpdate)+len(plan0.CasesToDelete) != 0 {
		t.Fatalf("expected clean diff immediately after baseline, got %+v", plan0)
	}
	if plan0.UnchangedCases != 2 || plan0.UnchangedSuites != 1 {
		t.Fatalf("unexpected unchanged counts: %+v", plan0)
	}

	// Modify case 1, remove case 2, add case 3 (AI-generated local ID 999), add new suite 888.
	edited := ExportDocument{
		Suites: []ExportSuite{
			{
				ID:    100,
				Title: "Auth",
				Cases: []ExportCase{
					{ID: 1, Title: "Login works (rewritten)", Priority: "high", Severity: "normal", Type: "functional", Behavior: "positive", StepsType: "classic"},
					{ID: 999, Title: "Password reset", Priority: "medium", Severity: "normal", Type: "functional", Behavior: "positive", StepsType: "classic"},
				},
				Suites: []ExportSuite{
					{
						ID:    888,
						Title: "OAuth",
						Cases: []ExportCase{},
					},
				},
			},
		},
	}

	plan := ComputeSyncPlan(baseline, edited)
	if len(plan.CasesToUpdate) != 1 || plan.CasesToUpdate[0].ID != 1 {
		t.Fatalf("expected case 1 updated, got %+v", plan.CasesToUpdate)
	}
	if len(plan.CasesToCreate) != 1 || plan.CasesToCreate[0].ID != 999 || plan.CasesToCreate[0].ParentID != 100 {
		t.Fatalf("expected case 999 created under parent suite 100, got %+v", plan.CasesToCreate)
	}
	if len(plan.CasesToDelete) != 1 || plan.CasesToDelete[0].ID != 2 {
		t.Fatalf("expected case 2 marked deleted, got %+v", plan.CasesToDelete)
	}
	if len(plan.SuitesToCreate) != 1 || plan.SuitesToCreate[0].ID != 888 || plan.SuitesToCreate[0].ParentID != 100 {
		t.Fatalf("expected suite 888 created under parent 100, got %+v", plan.SuitesToCreate)
	}
}

func TestSuitesDeleteSortedLeafFirst(t *testing.T) {
	doc := ExportDocument{
		Suites: []ExportSuite{
			{
				ID:    10,
				Title: "Root",
				Suites: []ExportSuite{
					{
						ID:    20,
						Title: "Child",
						Suites: []ExportSuite{
							{ID: 30, Title: "Grandchild"},
						},
					},
				},
			},
		},
	}
	baseline := BuildBaseline("S52", 0, doc)
	plan := ComputeSyncPlan(baseline, ExportDocument{Suites: []ExportSuite{}})
	if len(plan.SuitesToDelete) != 3 {
		t.Fatalf("expected 3 suites to delete, got %+v", plan.SuitesToDelete)
	}
	got := []int64{plan.SuitesToDelete[0].ID, plan.SuitesToDelete[1].ID, plan.SuitesToDelete[2].ID}
	if got[0] != 30 || got[1] != 20 || got[2] != 10 {
		t.Fatalf("expected leaf-first order [30 20 10], got %v", got)
	}
}
