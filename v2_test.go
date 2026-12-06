package libsolver

import (
	"testing"
)

func TestV2_RepoPriorityBeatsNewerVersion(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{{Name: "mesa", Action: ActionInstall}},
		},
		RemoteRepo: []Package{
			{Name: "mesa", Version: "24.2.0", Architecture: "x86_64", Repository: "core", RepoPriority: 100, Impact: ImpactSession},
			{Name: "mesa", Version: "25.0.0", Architecture: "x86_64", Repository: "thirdparty", RepoPriority: 50, Impact: ImpactSession},
		},
	}

	out := Resolve(input)
	if out.Status != "SUCCESS" {
		t.Fatalf("expected SUCCESS, got %s: %+v", out.Status, out.ConflictReport)
	}
	if len(out.TransactionPlan) != 1 {
		t.Fatalf("expected 1 record, got %d", len(out.TransactionPlan))
	}
	rec := out.TransactionPlan[0]
	if rec.NewVersion != "24.2.0" || rec.Repository != "core" {
		t.Fatalf("expected core 24.2.0 (priority 100), got %s from %s", rec.NewVersion, rec.Repository)
	}
	if out.MaxImpact != ImpactSession {
		t.Fatalf("expected max_impact=%s, got %s", ImpactSession, out.MaxImpact)
	}
}

func TestV2_PinnedPackageBlocksUpgradeWithSuggestion(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{{Name: "glibc", Action: ActionUpgrade}},
		},
		LocalDB: []Package{
			{Name: "glibc", Version: "2.44", Architecture: "x86_64", Essential: true, Pinned: true, Impact: ImpactCriticalRuntime},
		},
		RemoteRepo: []Package{
			{Name: "glibc", Version: "2.45", Architecture: "x86_64", Essential: true, Impact: ImpactCriticalRuntime},
		},
	}

	out := Resolve(input)
	if out.Status != "ERROR" {
		t.Fatalf("expected ERROR for pinned upgrade, got SUCCESS: %+v", out.TransactionPlan)
	}
	if out.ConflictReport == nil || len(out.ConflictReport.Suggestions) == 0 {
		t.Fatalf("expected actionable unhold suggestion, got %+v", out.ConflictReport)
	}
}

func TestV2_MultiArchForeignSatisfiesCrossArchDep(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{{Name: "game-helper:i386", Action: ActionInstall}},
		},
		LocalDB: []Package{
			{Name: "bash", Version: "5.3", Architecture: "x86_64", MultiArch: MultiArchForeign},
		},
		RemoteRepo: []Package{
			{
				Name:         "game-helper",
				Version:      "1.0",
				Architecture: "i386",
				Impact:       ImpactNone,
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "bash", Constraint: ">=5.0"}}},
				},
			},
		},
	}

	out := Resolve(input)
	if out.Status != "SUCCESS" {
		t.Fatalf("expected SUCCESS using foreign bash:x86_64, got %s: %+v", out.Status, out.ConflictReport)
	}
	if len(out.TransactionPlan) != 1 || out.TransactionPlan[0].PackageName != "game-helper" {
		t.Fatalf("unexpected plan: %+v", out.TransactionPlan)
	}
}

func TestV2_MaxImpactAggregation(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{{Name: "app", Action: ActionInstall}},
		},
		RemoteRepo: []Package{
			{Name: "glibc", Version: "2.44", Architecture: "x86_64", Essential: true, Impact: ImpactCriticalRuntime},
			{
				Name:         "app",
				Version:      "1.0",
				Architecture: "x86_64",
				Impact:       ImpactSession,
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "glibc", Constraint: ">=2.44"}}},
				},
			},
		},
	}

	out := Resolve(input)
	if out.Status != "SUCCESS" {
		t.Fatalf("expected SUCCESS, got %+v", out.ConflictReport)
	}
	if out.MaxImpact != ImpactCriticalRuntime {
		t.Fatalf("expected max_impact=%s, got %s", ImpactCriticalRuntime, out.MaxImpact)
	}
}
