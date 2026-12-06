package libsolver

import (
	"testing"
)

func runCase(t *testing.T, name string, input InputData) OutputData {
	t.Helper()
	t.Log("=== " + name + " ===")
	out := Resolve(input)
	t.Logf("Status: %s, ErrorCode: %d", out.Status, out.ErrorCode)
	for _, r := range out.TransactionPlan {
		t.Logf("  %s %s:%s %s -> %s [%s]", r.Action, r.PackageName, r.Architecture, r.OldVersion, r.NewVersion, r.Reason)
	}
	if out.ConflictReport != nil {
		t.Logf("ConflictReport: %s", out.ConflictReport.Message)
		for _, c := range out.ConflictReport.Conflicts {
			t.Logf("  CONFLICT: %s %s <-> %s %s", c.PackageA, c.VersionA, c.PackageB, c.VersionB)
		}
		for _, u := range out.ConflictReport.UnsatDependencies {
			t.Logf("  UNSAT DEP: %s(%s) needs %s %s", u.Package, u.Version, u.DepName, u.Constraint)
		}
	}
	return out
}

func TestCase1_SimpleUpgrade(t *testing.T) {
	out := runCase(t, "Case 1: Simple Upgrade", InputData{
		Request: Request{Targets: []Target{{Name: "liba", Action: ActionUpgrade}}},
		LocalDB: []Package{
			{Name: "liba", Version: "1.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "liba", Version: "2.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	foundUpgrade := false
	for _, r := range out.TransactionPlan {
		if r.Action == ActionUpgrade && r.PackageName == "liba" && r.OldVersion == "1.0" && r.NewVersion == "2.0" {
			foundUpgrade = true
		}
	}
	if !foundUpgrade {
		t.Fatalf("FAIL: no UPGRADE liba 1.0->2.0 found")
	}
	t.Log("PASS")
}

func TestCase2_UpgradeBreaksDep(t *testing.T) {
	out := runCase(t, "Case 2: Upgrade breaks dependency", InputData{
		Request: Request{Targets: []Target{{Name: "liba", Action: ActionUpgrade}}},
		LocalDB: []Package{
			{Name: "liba", Version: "1.0", Architecture: "x86_64"},
			{Name: "app", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "liba", Constraint: "=1.0"}}},
				}},
		},
		RemoteRepo: []Package{
			{Name: "liba", Version: "2.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR (app needs liba=1.0, only 2.0 available), got %s", out.Status)
	}
	t.Log("PASS: correctly rejected")
}

func TestCase3_VirtualProvides(t *testing.T) {
	out := runCase(t, "Case 3: Virtual provides selection", InputData{
		Request: Request{Targets: []Target{{Name: "video-encoder", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "ffmpeg", Version: "6.0", Architecture: "x86_64",
				Provides: map[string][]string{"video-encoder": {"6.0"}}},
			{Name: "libav", Version: "5.0", Architecture: "x86_64",
				Provides: map[string][]string{"video-encoder": {"5.0"}}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	if len(out.TransactionPlan) < 1 {
		t.Fatalf("FAIL: no installs")
	}
	t.Log("PASS: at least one provider selected")
}

func TestCase4_ProvidesConflict(t *testing.T) {
	out := runCase(t, "Case 4: Provides + Conflict", InputData{
		Request: Request{Targets: []Target{{Name: "video-encoder", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "ffmpeg", Version: "6.0", Architecture: "x86_64",
				Provides: map[string][]string{"video-encoder": {"6.0"}},
				Conflicts: map[string]string{"libav": ""}},
			{Name: "libav", Version: "5.0", Architecture: "x86_64",
				Provides: map[string][]string{"video-encoder": {"5.0"}},
				Conflicts: map[string]string{"ffmpeg": ""}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS (pick one), got %s", out.Status)
	}
	installed := 0
	for _, r := range out.TransactionPlan {
		if r.Action == ActionInstall {
			installed++
		}
	}
	if installed != 1 {
		t.Fatalf("FAIL: expected exactly 1 install, got %d", installed)
	}
	t.Log("PASS: exactly one provider installed")
}

func TestCase5_CircularDeps(t *testing.T) {
	out := runCase(t, "Case 5: Circular dependencies", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "B", Constraint: ""}}},
				}},
			{Name: "B", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "A", Constraint: ""}}},
				}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS (circular deps are valid in SAT), got %s", out.Status)
	}
	if len(out.TransactionPlan) < 2 {
		t.Fatalf("FAIL: expected at least 2 installs (A and B), got %d", len(out.TransactionPlan))
	}
	t.Log("PASS: circular deps resolved")
}

func TestCase6_EssentialRemove(t *testing.T) {
	out := runCase(t, "Case 6: Essential remove", InputData{
		Request: Request{Targets: []Target{{Name: "glibc", Action: ActionRemove}}},
		LocalDB: []Package{
			{Name: "glibc", Version: "2.35", Architecture: "x86_64", Essential: true},
		},
		RemoteRepo: []Package{},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR (cannot remove essential), got %s", out.Status)
	}
	t.Log("PASS: essential removal rejected")
}

func TestCase7_DependentRemove(t *testing.T) {
	out := runCase(t, "Case 7: Dependent remove propagation", InputData{
		Request: Request{Targets: []Target{{Name: "ffmpeg", Action: ActionRemove}}},
		LocalDB: []Package{
			{Name: "ffmpeg", Version: "6.0", Architecture: "x86_64"},
			{Name: "app", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "ffmpeg", Constraint: ""}}},
				}},
		},
		RemoteRepo: []Package{},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	removed := make(map[string]bool)
	for _, r := range out.TransactionPlan {
		if r.Action == ActionRemove {
			removed[r.PackageName] = true
		}
	}
	if !removed["ffmpeg"] {
		t.Fatalf("FAIL: ffmpeg not removed")
	}
	if !removed["app"] {
		t.Fatalf("FAIL: app not removed (depends on ffmpeg)")
	}
	t.Log("PASS: both ffmpeg and app removed")
}

func TestCase8_MixedTransaction(t *testing.T) {
	out := runCase(t, "Case 8: Mixed transaction (upgrade A + remove B, A2 needs B2)", InputData{
		Request: Request{Targets: []Target{
			{Name: "A", Action: ActionUpgrade},
			{Name: "B", Action: ActionRemove},
		}},
		LocalDB: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64"},
			{Name: "B", Version: "1.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "A", Version: "2.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "B", Constraint: ">=1.0"}}},
				}},
			{Name: "B", Version: "1.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR (A2 needs B, but B is being removed), got %s", out.Status)
	}
	t.Log("PASS: correctly rejected mixed conflict")
}

func TestCase9_MultiArch(t *testing.T) {
	out := runCase(t, "Case 9: Multi-arch install", InputData{
		Request: Request{Targets: []Target{{Name: "libfoo:i686", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "libfoo", Version: "1.0", Architecture: "x86_64"},
			{Name: "libfoo", Version: "1.0", Architecture: "i686"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	for _, r := range out.TransactionPlan {
		if r.PackageName == "libfoo" && r.Architecture == "x86_64" {
			t.Fatalf("FAIL: x86_64 libfoo should NOT be installed")
		}
	}
	if len(out.TransactionPlan) != 1 {
		t.Fatalf("FAIL: expected exactly 1 install, got %d", len(out.TransactionPlan))
	}
	t.Log("PASS: only i686 installed")
}

func TestCase10_VersionConstraintSelect(t *testing.T) {
	out := runCase(t, "Case 10: Version constraint selection", InputData{
		Request: Request{Targets: []Target{{Name: "app", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "app", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "liba", Constraint: "<3.0"}}},
				}},
			{Name: "liba", Version: "1.0", Architecture: "x86_64"},
			{Name: "liba", Version: "2.0", Architecture: "x86_64"},
			{Name: "liba", Version: "3.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	for _, r := range out.TransactionPlan {
		if r.PackageName == "liba" && r.NewVersion == "3.0" {
			t.Fatalf("FAIL: liba 3.0 installed but constraint is <3.0")
		}
	}
	libaInstalled := false
	for _, r := range out.TransactionPlan {
		if r.PackageName == "liba" {
			libaInstalled = true
			if r.NewVersion != "2.0" && r.NewVersion != "1.0" {
				t.Fatalf("FAIL: expected liba 2.0 or 1.0, got %s", r.NewVersion)
			}
		}
	}
	if !libaInstalled {
		t.Fatalf("FAIL: no liba installed")
	}
	t.Log("PASS: correct version selected")
}
