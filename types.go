package libsolver

const (
	ActionInstall   = "INSTALL"
	ActionUpgrade   = "UPGRADE"
	ActionDowngrade = "DOWNGRADE"
	ActionRemove    = "REMOVE"

	ReasonUserRequest = "user-request"
	ReasonDependency  = "dependency"
	ReasonConflict    = "conflict"
	ReasonReplacement = "replacement"

	MultiArchNone    = "none"
	MultiArchSame    = "same"
	MultiArchForeign = "foreign"

	ImpactNone            = "none"
	ImpactSession         = "session"
	ImpactReboot          = "reboot"
	ImpactCriticalRuntime = "critical_runtime"

	DefaultRepoPriority = 50
)

func ImpactRank(impact string) int {
	switch impact {
	case ImpactSession:
		return 1
	case ImpactReboot:
		return 2
	case ImpactCriticalRuntime:
		return 3
	default:
		return 0
	}
}

func MaxImpact(a, b string) string {
	if ImpactRank(b) > ImpactRank(a) {
		return b
	}
	if a == "" {
		return ImpactNone
	}
	return a
}

func EffectivePriority(p Package) int {
	if p.RepoPriority == 0 {
		return DefaultRepoPriority
	}
	return p.RepoPriority
}

type Target struct {
	Name   string `json:"name"`
	Action string `json:"action"`
}

type Request struct {
	Action            string   `json:"action,omitempty"`
	Targets           []Target `json:"targets"`
	AllowRemove       bool     `json:"allow_remove,omitempty"`
	AllowVendorChange bool     `json:"allow_vendor_change,omitempty"`
}

type Dependency struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint,omitempty"`
}

type DependencyGroup struct {
	Alternatives []Dependency `json:"any_of"`
}

type Package struct {
	Name         string              `json:"name"`
	Version      string              `json:"version"`
	Architecture string              `json:"architecture"`
	Essential    bool                `json:"essential,omitempty"`
	Protected    bool                `json:"protected,omitempty"`
	Pinned       bool                `json:"pinned,omitempty"`
	MultiArch    string              `json:"multi_arch,omitempty"`
	Impact       string              `json:"impact,omitempty"`
	Repository   string              `json:"repository,omitempty"`
	RepoPriority int                 `json:"repo_priority,omitempty"`
	Dependencies []DependencyGroup   `json:"dependencies,omitempty"`
	Conflicts    map[string]string   `json:"conflicts,omitempty"`
	Breaks       map[string]string   `json:"breaks,omitempty"`
	Provides     map[string][]string `json:"provides,omitempty"`
	Replaces     map[string]string   `json:"replaces,omitempty"`
}

type InputData struct {
	Request    Request   `json:"request"`
	LocalDB    []Package `json:"local_db"`
	RemoteRepo []Package `json:"remote_repo"`
}

type TransactionRecord struct {
	Action       string `json:"action"`
	PackageName  string `json:"package_name"`
	Architecture string `json:"architecture"`
	OldVersion   string `json:"old_version,omitempty"`
	NewVersion   string `json:"new_version,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Impact       string `json:"impact,omitempty"`
	Repository   string `json:"repository,omitempty"`
}

type OutputData struct {
	Status          string              `json:"status"`
	ErrorCode       int                 `json:"error_code"`
	MaxImpact       string              `json:"max_impact,omitempty"`
	TransactionPlan []TransactionRecord `json:"transaction_plan,omitempty"`
	ConflictReport  *ConflictReport     `json:"conflict_report,omitempty"`
}

type ConflictEntry struct {
	PackageA string `json:"package_a"`
	VersionA string `json:"version_a"`
	PackageB string `json:"package_b"`
	VersionB string `json:"version_b"`
	Type     string `json:"type"`
}

type UnsatDependency struct {
	Package    string `json:"package"`
	Version    string `json:"version"`
	DepName    string `json:"dep_name"`
	Constraint string `json:"constraint,omitempty"`
}

type ConflictReport struct {
	Conflicts          []ConflictEntry   `json:"conflicts,omitempty"`
	UnsatDependencies  []UnsatDependency `json:"unsat_dependencies,omitempty"`
	EssentialViolation string            `json:"essential_violation,omitempty"`
	Suggestions        []string          `json:"suggestions,omitempty"`
	Message            string            `json:"message"`
}

func PkgKey(p Package) string {
	if p.Repository != "" {
		return p.Name + "@" + p.Architecture + ":" + p.Version + "#" + p.Repository
	}
	return p.Name + "@" + p.Architecture + ":" + p.Version
}

func EntityKey(p Package) string { return p.Name + "@" + p.Architecture }
