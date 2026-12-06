package libsolver

import (
	"testing"
)

func TestBasicInstall(t *testing.T) {
	out := Resolve(InputData{
		Request: Request{
			Targets: []Target{
				{Name: "vim", Action: ActionInstall},
			},
		},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "vim", Version: "9.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "glibc", Constraint: ">=2.31"}}},
				}},
			{Name: "glibc", Version: "2.35", Architecture: "x86_64", Essential: true},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("expected SUCCESS, got %s: %s", out.Status, out.ConflictReport.Message)
	}
	if len(out.TransactionPlan) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(out.TransactionPlan))
	}
}

func TestConflict(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{
				{Name: "foo", Action: ActionInstall},
				{Name: "bar", Action: ActionInstall},
			},
		},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "foo", Version: "1.0", Architecture: "x86_64",
				Conflicts: map[string]string{"bar": ""}},
			{Name: "bar", Version: "1.0", Architecture: "x86_64"},
		},
	}
	out := Resolve(input)
	if out.Status != "ERROR" {
		t.Fatalf("expected ERROR for conflict, got %s", out.Status)
	}
}

func TestVirtualProvides(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{
				{Name: "editor", Action: ActionInstall},
			},
		},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "vim", Version: "9.0", Architecture: "x86_64",
				Provides: map[string][]string{"editor": {"9.0"}}},
			{Name: "nano", Version: "7.0", Architecture: "x86_64",
				Provides: map[string][]string{"editor": {"7.0"}}},
		},
	}
		out := Resolve(input)
	if out.Status != "SUCCESS" {
		t.Fatalf("expected SUCCESS, got %s: %s", out.Status, out.ConflictReport.Message)
	}
	if len(out.TransactionPlan) < 1 {
		t.Fatalf("expected at least 1 install, got %d", len(out.TransactionPlan))
	}
	for _, rec := range out.TransactionPlan {
		if rec.Action != ActionInstall {
			t.Errorf("expected INSTALL, got %s for %s", rec.Action, rec.PackageName)
		}
	}
}

func TestEssentialProtection(t *testing.T) {
	input := InputData{
		Request: Request{
			Targets: []Target{
				{Name: "glibc", Action: ActionRemove},
			},
		},
		LocalDB: []Package{
			{Name: "glibc", Version: "2.35", Architecture: "x86_64", Essential: true},
		},
		RemoteRepo: []Package{},
	}
	out := Resolve(input)
	if out.Status != "ERROR" {
		t.Fatalf("expected ERROR removing essential, got %s", out.Status)
	}
}

func TestEVRComparison(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0", "2.0", -1},
		{"2.0", "1.0", 1},
		{"1.0", "1.0", 0},
		{"1.0~rc1", "1.0", -1},
		{"1.0", "1.0~rc1", 1},
		{"1.0alpha", "1.0beta", -1},
		{"1.0:1.0", "1.0:2.0", -1},
	}
	for _, tc := range tests {
		got := CompareEVR(tc.a, tc.b)
		if got != tc.want {
			t.Errorf("CompareEVR(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
