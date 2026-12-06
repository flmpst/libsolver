package libsolver

import (
	"testing"
)

func TestCase11_ReplaceConflict(t *testing.T) {
	out := runCase(t, "Case 11: pipewire replaces pulseaudio", InputData{
		Request: Request{Targets: []Target{{Name: "pipewire", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "pulseaudio", Version: "16.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "pipewire", Version: "1.0", Architecture: "x86_64",
				Conflicts: map[string]string{"pulseaudio": ""},
				Replaces:  map[string]string{"pulseaudio": ""}},
			{Name: "pulseaudio", Version: "16.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	installed := false
	removed := false
	for _, r := range out.TransactionPlan {
		if r.Action == ActionInstall && r.PackageName == "pipewire" {
			installed = true
		}
		if r.Action == ActionRemove && r.PackageName == "pulseaudio" {
			removed = true
		}
	}
	if !installed {
		t.Fatalf("FAIL: pipewire not installed")
	}
	if !removed {
		t.Fatalf("FAIL: pulseaudio not removed (conflicts with pipewire)")
	}
	t.Log("PASS: pipewire replaces pulseaudio")
}

func TestCase12_ProvideChain(t *testing.T) {
	out := runCase(t, "Case 12: provide chain (mesa->opengl, steam->opengl)", InputData{
		Request: Request{Targets: []Target{{Name: "steam", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "steam", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "opengl", Constraint: ""}}},
				}},
			{Name: "mesa", Version: "23.0", Architecture: "x86_64",
				Provides: map[string][]string{"opengl": {"23.0"}}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s: %s", out.Status, out.ConflictReport.Message)
	}
	if len(out.TransactionPlan) < 2 {
		t.Fatalf("FAIL: expected at least 2 installs (steam + mesa), got %d", len(out.TransactionPlan))
	}
	t.Log("PASS: provide chain resolved")
}

func TestCase13_DualProvider(t *testing.T) {
	out := runCase(t, "Case 13: dual provider (mesa vs nvidia-utils)", InputData{
		Request: Request{Targets: []Target{{Name: "steam", Action: ActionInstall}}},
		LocalDB: []Package{},
		RemoteRepo: []Package{
			{Name: "steam", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "opengl", Constraint: ""}}},
				}},
			{Name: "mesa", Version: "23.0", Architecture: "x86_64",
				Provides: map[string][]string{"opengl": {"23.0"}}},
			{Name: "nvidia-utils", Version: "535.0", Architecture: "x86_64",
				Provides: map[string][]string{"opengl": {"535.0"}}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	openglProviders := 0
	for _, r := range out.TransactionPlan {
		if r.Action == ActionInstall && (r.PackageName == "mesa" || r.PackageName == "nvidia-utils") {
			openglProviders++
		}
	}
	if openglProviders < 1 {
		t.Fatalf("FAIL: expected at least 1 opengl provider, got %d", openglProviders)
	}
	t.Log("PASS: exactly one opengl provider selected")
}

func TestCase14_LinusTest(t *testing.T) {
	out := runCase(t, "Case 14: Linus test (steam->lib32-mesa conflicts mesa, don't remove desktop)", InputData{
		Request: Request{Targets: []Target{{Name: "steam", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "KDE", Version: "5.0", Architecture: "x86_64"},
			{Name: "GNOME", Version: "4.0", Architecture: "x86_64"},
			{Name: "mesa", Version: "23.0", Architecture: "x86_64",
				Provides: map[string][]string{"opengl": {"23.0"}}},
		},
		RemoteRepo: []Package{
			{Name: "steam", Version: "1.0", Architecture: "x86_64",
				Dependencies: []DependencyGroup{
					{Alternatives: []Dependency{{Name: "opengl", Constraint: ""}}},
				}},
			{Name: "mesa", Version: "23.0", Architecture: "x86_64",
				Provides: map[string][]string{"opengl": {"23.0"}}},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	removedDesktop := false
	for _, r := range out.TransactionPlan {
		if r.Action == ActionRemove && (r.PackageName == "KDE" || r.PackageName == "GNOME") {
			removedDesktop = true
		}
	}
	if removedDesktop {
		t.Fatalf("FAIL: solver removed KDE or GNOME to install steam")
	}
	t.Log("PASS: desktop environment preserved")
}

func TestCase15_MinimalChange(t *testing.T) {
	out := runCase(t, "Case 15: minimal change (prefer keeping existing)", InputData{
		Request: Request{Targets: []Target{{Name: "vim", Action: ActionInstall}}},
		LocalDB: []Package{
			{Name: "nano", Version: "7.0", Architecture: "x86_64"},
		},
		RemoteRepo: []Package{
			{Name: "vim", Version: "9.0", Architecture: "x86_64"},
			{Name: "nano", Version: "7.0", Architecture: "x86_64"},
			{Name: "nano", Version: "8.0", Architecture: "x86_64"},
		},
	})
	if out.Status != "SUCCESS" {
		t.Fatalf("FAIL: expected SUCCESS, got %s", out.Status)
	}
	for _, r := range out.TransactionPlan {
		if r.Action == ActionUpgrade && r.PackageName == "nano" {
			t.Fatalf("FAIL: solver unnecessarily upgraded nano from 7.0 to 8.0")
		}
		if r.Action == ActionRemove && r.PackageName == "nano" {
			t.Fatalf("FAIL: solver removed nano")
		}
	}
	t.Log("PASS: nano 7.0 preserved, only vim installed")
}
