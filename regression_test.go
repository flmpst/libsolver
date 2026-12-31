package libsolver

import (
	"testing"
)

func runRegress(t *testing.T, name string, input InputData) OutputData {
	t.Helper()
	t.Log("=== " + name + " ===")
	out := Resolve(input)
	t.Logf("Status: %s", out.Status)
	for _, r := range out.TransactionPlan {
		t.Logf("  %s %s:%s %s -> %s [%s]", r.Action, r.PackageName, r.Architecture, r.OldVersion, r.NewVersion, r.Reason)
	}
	return out
}

func TestR01_LocalPreservation(t *testing.T) {
	out := runRegress(t, "R01: Local package preservation (implicit dep conflict)", InputData{
		Request: Request{Targets: []Target{{Name: "OBS", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64"},
			{Name: "B", Version: "1.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "OBS", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "X"}}},
				}},
			{Name: "X", Version: "1.0", Architecture: "x86_64",
				Conflicts: map[string]string{"B": ""}},
		},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR (implicit dep can't remove local), got %s", out.Status)
	}
	for _, r := range out.TransactionPlan {
		if r.Action == ActionRemove && r.PackageName == "B" {
			t.Fatalf("FAIL: solver removed B via implicit dependency")
		}
	}
	t.Log("PASS")
}

func TestR02_EssentialProtection(t *testing.T) {
	out := runRegress(t, "R02: Essential protection", InputData{
		Request: Request{Targets: []Target{{Name: "glibc", Action: ActionRemove}}},
		LocalDB: []Package{
			{Name: "glibc", Version: "2.35", Architecture: "x86_64", Essential: true},
		},
		RemoteRepo: []Package{},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR, got %s", out.Status)
	}
	t.Log("PASS")
}

func TestR03_DiamondDependency(t *testing.T) {
	out := runRegress(t, "R03: Diamond dependency", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "B"}}},
					{Alternatives: []Dependency{{Name: "C"}}},
				}},
			{Name: "B", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "D"}}},
				}},
			{Name: "C", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "D"}}},
				}},
			{Name: "D", Version: "1.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	installed := make(map[string]bool)
	for _, r := range out.TransactionPlan {
		if r.Action == ActionInstall {
			installed[r.PackageName] = true
		}
	}
	for _, pkg := range []string{"A", "B", "C", "D"} {
		if !installed[pkg] {
			t.Fatalf("FAIL: %s not installed", pkg)
		}
	}
	t.Log("PASS")
}

func TestR04_ExistingAlternativePreference(t *testing.T) {
	out := runRegress(t, "R04: Existing alternative preference", InputData{
		Request: Request{Targets: []Target{{Name: "OBS", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "pulseaudio", Version: "16.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "OBS", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{
						{Name: "pipewire-pulse"},
						{Name: "pulseaudio"},
					}},
				}},
			{Name: "pipewire-pulse", Version: "1.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	for _, r := range out.TransactionPlan {
		if r.Action == ActionRemove && r.PackageName == "pulseaudio" {
			t.Fatalf("FAIL: solver removed pulseaudio")
		}
		if r.Action == ActionInstall && r.PackageName == "pipewire-pulse" {
			t.Fatalf("FAIL: solver installed pipewire-pulse when pulseaudio exists")
		}
	}
	t.Log("PASS")
}

func TestR05_CircularDependency(t *testing.T) {
	out := runRegress(t, "R05: Circular dependency", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "B"}}},
				}},
			{Name: "B", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "A"}}},
				}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	t.Log("PASS")
}

func TestR06_UpgradeLatestVersion(t *testing.T) {
	out := runRegress(t, "R06: Upgrade picks latest", InputData{
		Request: Request{Targets: []Target{{Name: "liba", Action: ActionUpgrade}}},
		LocalDB: []Package{
			{Name: "liba", Version: "1.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "liba", Version: "1.1", Architecture: "x86_64"},
			{Name: "liba", Version: "1.2", Architecture: "x86_64"},
			{Name: "liba", Version: "2.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	found := false
	for _, r := range out.TransactionPlan {
		if r.Action == ActionUpgrade && r.NewVersion == "2.0" {
			found = true
		}
	}
	if !found {
		t.Fatalf("FAIL: expected upgrade to 2.0")
	}
	t.Log("PASS")
}

func TestR07_EpochVersionComparison(t *testing.T) {
	out := runRegress(t, "R07: Epoch priority", InputData{
		Request: Request{Targets: []Target{{Name: "liba", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "liba", Version: "0:9999.0", Architecture: "x86_64"},
			{Name: "liba", Version: "1:1.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	installed := false
	for _, r := range out.TransactionPlan {
		if r.Action == ActionInstall && r.NewVersion == "1:1.0" {
			installed = true
		}
	}
	if !installed {
		t.Fatalf("FAIL: expected install of 1:1.0 (epoch wins)")
	}
	t.Log("PASS")
}

func TestR08_RemoveCascade(t *testing.T) {
	out := runRegress(t, "R08: Remove cascade", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionRemove}}},
		LocalDB: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64"},
			{Name: "B", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "A"}}},
				}},
			{Name: "C", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "B"}}},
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
	for _, pkg := range []string{"A", "B", "C"} {
		if !removed[pkg] {
			t.Fatalf("FAIL: %s not removed", pkg)
		}
	}
	t.Log("PASS")
}

func TestR09_AlternativeRecovery(t *testing.T) {
	out := runRegress(t, "R09: Alternative recovery", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionRemove}}},
		LocalDB: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64"},
			{Name: "B", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{
						{Name: "A"},
						{Name: "D"},
					}},
				}},
			{Name: "C", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "B"}}},
				}},
		},
		RemoteRepo: []Package{
			{Name: "D", Version: "1.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	removed := make(map[string]bool)
	installed := make(map[string]bool)
	for _, r := range out.TransactionPlan {
		if r.Action == ActionRemove {
			removed[r.PackageName] = true
		}
		if r.Action == ActionInstall {
			installed[r.PackageName] = true
		}
	}
	if !removed["A"] {
		t.Fatalf("FAIL: A not removed")
	}
	if !installed["D"] {
		t.Fatalf("FAIL: D not installed as alternative")
	}
	if removed["B"] || removed["C"] {
		t.Fatalf("FAIL: B or C should not be removed")
	}
	t.Log("PASS")
}

func TestR10_MultiArchIsolation(t *testing.T) {
	out := runRegress(t, "R10: Multi-arch isolation", InputData{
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
			t.Fatalf("FAIL: x86_64 libfoo should not be installed")
		}
	}
	t.Log("PASS")
}

func TestR11_MinimalChangeOptimization(t *testing.T) {
	out := runRegress(t, "R11: Minimal change optimization", InputData{
		Request: Request{Targets: []Target{{Name: "app", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "providerA", Version: "1.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "app", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{
						{Name: "providerA"},
						{Name: "providerB"},
					}},
				}},
			{Name: "providerB", Version: "1.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	for _, r := range out.TransactionPlan {
		if r.Action == ActionRemove && r.PackageName == "providerA" {
			t.Fatalf("FAIL: solver removed providerA")
		}
		if r.Action == ActionInstall && r.PackageName == "providerB" {
			t.Fatalf("FAIL: solver installed providerB when providerA exists")
		}
	}
	t.Log("PASS")
}

func TestR12_SelfDependency(t *testing.T) {
	out := runRegress(t, "R12: Self dependency", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "A"}}},
				}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	t.Log("PASS")
}

func TestR13_SelfConflict(t *testing.T) {
	out := runRegress(t, "R13: Self conflict", InputData{
		Request: Request{Targets: []Target{{Name: "A", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "A", Version: "1.0", Architecture: "x86_64",
				Conflicts: map[string]string{"A": ""}},
		},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR, got %s", out.Status)
	}
	t.Log("PASS")
}

func TestR14_ProviderConflict(t *testing.T) {
	out := runRegress(t, "R14: Provider conflict", InputData{
		Request: Request{Targets: []Target{{Name: "game", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "game", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "opengl"}}},
				}},
			{Name: "mesa", Version: "1.0", Architecture: "x86_64",
				Provides:     map[string][]string{"opengl": {"4.5"}},
				Conflicts:    map[string]string{"nvidia": ""}},
			{Name: "nvidia", Version: "1.0", Architecture: "x86_64",
				Provides:     map[string][]string{"opengl": {"535.0"}},
				Conflicts:    map[string]string{"mesa": ""}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	providers := 0
	for _, r := range out.TransactionPlan {
		if r.Action == ActionInstall && (r.PackageName == "mesa" || r.PackageName == "nvidia") {
			providers++
		}
	}
	if providers != 1 {
		t.Fatalf("FAIL: expected exactly 1 provider, got %d", providers)
	}
	t.Log("PASS")
}

func TestR15_UnsatisfiedProviderConstraint(t *testing.T) {
	out := runRegress(t, "R15: Unsatisfied provider constraint", InputData{
		Request: Request{Targets: []Target{{Name: "game", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "game", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "opengl", Constraint: ">=4.6"}}},
				}},
			{Name: "mesa", Version: "1.0", Architecture: "x86_64",
				Provides: map[string][]string{"opengl": {"4.5"}}},
		},
	})
	if out.Status != "ERROR" {
		t.Fatalf("FAIL: expected ERROR, got %s", out.Status)
	}
	t.Log("PASS")
}

func TestR16_UnrelatedMissingDepDoesNotBlockInstall(t *testing.T) {
	out := runRegress(t, "R16: Unrelated missing dep does not block install", InputData{
		Request: Request{Targets: []Target{{Name: "gcc", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "gcc", Version: "16.2.0", Architecture: "x86_64"},
			{Name: "broken", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "nonexistent-lib"}}},
				}},
		},
		RemoteRepo: []Package{
			{Name: "gcc", Version: "16.2.0", Architecture: "x86_64"},
			{Name: "other-broken", Version: "2.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "missing-dep"}}},
				}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %+v", out)
	}
	t.Log("PASS")
}

func TestR17_MultilibPackageCrossArchSONAMEDep(t *testing.T) {
	out := runRegress(t, "R17: Multilib x86_64 package depending on explicit (i386) SONAME", InputData{
		Request: Request{Targets: []Target{{Name: "gcc", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "glibc", Version: "2.44", Architecture: "x86_64", MultiArch: MultiArchSame,
				Provides: map[string][]string{"libc.so.6(x86_64)": {""}}},
			{Name: "glibc", Version: "2.44", Architecture: "i386", MultiArch: MultiArchSame,
				Provides: map[string][]string{"libc.so.6(i386)": {""}}},
		},
		RemoteRepo: []Package{
			{Name: "gcc", Version: "16.2.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "libc.so.6(x86_64)"}}},
					{Alternatives: []Dependency{{Name: "libc.so.6(i386)"}}},
				}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %+v", out)
	}
	t.Log("PASS")
}
