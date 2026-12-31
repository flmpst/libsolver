package libsolver

import (
	"fmt"
	"strings"
)

type CNFBuilder struct {
	solver          *CDCLSolver
	pkgToID         map[string]int
	idToPkg         map[int]Package
	nextID          int
	localPkgIDs     map[int]bool
	essentialPkgIDs map[int]bool
	pinnedPkgIDs    map[int]bool
	protectedPkgIDs map[int]bool
	providerIndex   map[string][]int
	forcedFalseIDs  map[int]bool
	targetActionMap map[string]string
	conflictMsg     string
	unsatDeps       []UnsatDependency
	conflictPairs   []ConflictEntry
}

func NewCNFBuilder() *CNFBuilder {
	return &CNFBuilder{
		pkgToID:         make(map[string]int),
		idToPkg:         make(map[int]Package),
		nextID:          1,
		localPkgIDs:     make(map[int]bool),
		essentialPkgIDs: make(map[int]bool),
		pinnedPkgIDs:    make(map[int]bool),
		protectedPkgIDs: make(map[int]bool),
		providerIndex:   make(map[string][]int),
		forcedFalseIDs:  make(map[int]bool),
		targetActionMap: make(map[string]string),
	}
}

func (b *CNFBuilder) InitPool(remote, local []Package, req Request) {
	for _, t := range req.Targets {
		ek := t.Name
		for i, c := range t.Name {
			if c == ':' {
				ek = t.Name[:i] + "@" + t.Name[i+1:]
				break
			}
		}
		b.targetActionMap[ek] = t.Action
	}

	seen := make(map[string]bool)
	all := append(append([]Package{}, local...), remote...)

	uniqueProviderMap := make(map[string]map[int]struct{})
	localSet := make(map[string]bool)
	for _, p := range local {
		localSet[PkgKey(p)] = true
	}

	for _, pkg := range all {
		k := PkgKey(pkg)
		if seen[k] {
			continue
		}
		seen[k] = true

		id := b.nextID
		b.nextID++
		b.idToPkg[id] = pkg
		b.pkgToID[k] = id

		if _, ok := uniqueProviderMap[pkg.Name]; !ok {
			uniqueProviderMap[pkg.Name] = make(map[int]struct{})
		}
		uniqueProviderMap[pkg.Name][id] = struct{}{}

		for cap := range pkg.Provides {
			if _, ok := uniqueProviderMap[cap]; !ok {
				uniqueProviderMap[cap] = make(map[int]struct{})
			}
			uniqueProviderMap[cap][id] = struct{}{}
		}

		if localSet[k] {
			b.localPkgIDs[id] = true
		}
		if pkg.Essential {
			b.essentialPkgIDs[id] = true
		}
		if localSet[k] && pkg.Pinned {
			b.pinnedPkgIDs[id] = true
		}
		if localSet[k] && pkg.Protected {
			b.protectedPkgIDs[id] = true
		}
	}

	for capName, idSet := range uniqueProviderMap {
		for id := range idSet {
			b.providerIndex[capName] = append(b.providerIndex[capName], id)
		}
	}
}

func (b *CNFBuilder) hasAnyTarget(pkgName, arch string) bool {
	ek := pkgName + "@" + arch
	if _, ok := b.targetActionMap[ek]; ok {
		return true
	}
	if _, ok := b.targetActionMap[pkgName]; ok {
		return true
	}
	return false
}

func (b *CNFBuilder) BuildClauses(req Request, localDB []Package) {
	b.solver = NewCDCLSolver(b.nextID)
	b.solver.SetLocalIDs(b.localPkgIDs)

	// Group essential packages by entity so multiple remote versions of an essential package (e.g. glibc 2.44 & 2.45)
	// require at-least-one version instead of forcing all versions simultaneously true (which caused UNSAT).
	essentialByEntity := make(map[string][]int)
	for eid := range b.essentialPkgIDs {
		ek := EntityKey(b.idToPkg[eid])
		essentialByEntity[ek] = append(essentialByEntity[ek], eid)
	}
	for _, eids := range essentialByEntity {
		// Only force keep if a local version of this essential entity is installed.
		hasLocal := false
		for _, id := range eids {
			if b.localPkgIDs[id] {
				hasLocal = true
				break
			}
		}
		if hasLocal {
			b.solver.AddClause(eids)
		}
	}
	for pid := range b.pinnedPkgIDs {
		b.solver.AddClause([]int{pid})
	}
	if !req.AllowRemove {
		for prid := range b.protectedPkgIDs {
			pp := b.idToPkg[prid]
			if b.targetActionMap[EntityKey(pp)] != ActionRemove && b.targetActionMap[pp.Name] != ActionRemove {
				b.solver.AddClause([]int{prid})
			}
		}
	}

	protectedClosure := b.computeProtectedClosure()
	for pid := range protectedClosure {
		if !b.essentialPkgIDs[pid] {
			b.solver.AddClause([]int{pid})
		}
	}

	removedSet := make(map[string]bool)
	for _, t := range req.Targets {
		if t.Action == ActionRemove {
			removedSet[t.Name] = true
		}
	}

	changed := true
	for changed {
		changed = false
		for lid := range b.localPkgIDs {
			if removedSet[b.idToPkg[lid].Name] {
				continue
			}
			for _, depGroup := range b.idToPkg[lid].Dependencies {
				if len(depGroup.Alternatives) == 1 {
					dep := depGroup.Alternatives[0]
					if removedSet[dep.Name] {
						removedSet[b.idToPkg[lid].Name] = true
						changed = true
						break
					}
				}
			}
		}
	}

	explicitTargets := make(map[string]bool)
	for _, t := range req.Targets {
		if t.Action == ActionInstall || t.Action == ActionUpgrade {
			explicitTargets[t.Name] = true
		}
	}

	for lid := range b.localPkgIDs {
		pkg := b.idToPkg[lid]
		if b.hasAnyTarget(pkg.Name, pkg.Architecture) {
			continue
		}

		replacedByTarget := false
		for etName := range explicitTargets {
			for _, etID := range b.providerIndex[etName] {
				etPkg := b.idToPkg[etID]
				if etPkg.Name != etName {
					continue
				}
				if _, hasConflict := pkg.Conflicts[etName]; hasConflict {
					if _, replaces := etPkg.Replaces[pkg.Name]; replaces {
						replacedByTarget = true
					}
					break
				}
				if _, hasConflict := etPkg.Conflicts[pkg.Name]; hasConflict {
					if _, replaces := etPkg.Replaces[pkg.Name]; replaces {
						replacedByTarget = true
					}
					break
				}
			}
		}

		if replacedByTarget {
			continue
		}

		forceKeep := true
		for etName := range explicitTargets {
			for _, etID := range b.providerIndex[etName] {
				etPkg := b.idToPkg[etID]
				if etPkg.Name != etName {
					continue
				}
				if _, hasConflict := pkg.Conflicts[etName]; hasConflict {
					forceKeep = true
					break
				}
				if _, hasConflict := etPkg.Conflicts[pkg.Name]; hasConflict {
					forceKeep = true
					break
				}
			}
		}

		for _, depGroup := range pkg.Dependencies {
			for _, dep := range depGroup.Alternatives {
				if removedSet[dep.Name] {
					forceKeep = false
					break
				}
			}
		}

		if forceKeep {
			if pkg.Pinned {
				b.solver.AddClause([]int{lid})
			} else {
				// Pin the entity (allow implicit upgrade to a newer version of the same entity if required by a new target,
				// while still preventing silent removal of installed packages).
				var entityVersions []int
				for _, candID := range b.providerIndex[pkg.Name] {
					cp := b.idToPkg[candID]
					if cp.Name == pkg.Name && cp.Architecture == pkg.Architecture && CompareEVR(cp.Version, pkg.Version) >= 0 {
						entityVersions = append(entityVersions, candID)
					}
				}
				if len(entityVersions) > 0 {
					b.solver.AddClause(entityVersions)
				} else {
					b.solver.AddClause([]int{lid})
				}
			}
		}
	}

	for id, pkg := range b.idToPkg {
		for conflictName, constraint := range pkg.Conflicts {
			for _, cID := range b.providerIndex[conflictName] {
				cp := b.idToPkg[cID]
				matched := false
				if cp.Name == conflictName {
					matched = matchConstraint(cp.Version, constraint)
				} else if provVers, ok := cp.Provides[conflictName]; ok {
					for _, pv := range provVers {
						if matchConstraint(pv, constraint) {
							matched = true
							break
						}
					}
				}
				if matched {
					b.solver.AddClause([]int{-id, -cID})
					b.conflictPairs = append(b.conflictPairs, ConflictEntry{
						PackageA: pkg.Name, VersionA: pkg.Version,
						PackageB: cp.Name, VersionB: cp.Version,
						Type:     "conflict",
					})
				}
			}
		}
	}

	localEntityVersion := make(map[string]string)
	for _, lp := range localDB {
		localEntityVersion[EntityKey(lp)] = lp.Version
	}

	for _, target := range req.Targets {
		name, arch := target.Name, ""
		for i, c := range target.Name {
			if c == ':' {
				name, arch = target.Name[:i], target.Name[i+1:]
				break
			}
		}

		var cands []int
		for _, id := range b.providerIndex[name] {
			if arch == "" || b.idToPkg[id].Architecture == arch {
				cands = append(cands, id)
			}
		}

		if len(cands) == 0 {
			b.conflictMsg = fmt.Sprintf("无法在数据库中定位请求的目标包或虚拟能力: %s", target.Name)
			return
		}

		switch target.Action {
		case ActionRemove:
			for _, id := range cands {
				if !b.solver.AddClause([]int{-id}) {
					b.conflictMsg = fmt.Sprintf("无法移除核心包: %s(%s)", b.idToPkg[id].Name, b.idToPkg[id].Version)
					return
				}
				b.forcedFalseIDs[id] = true
			}
		case ActionUpgrade:
			var validCands []int
			for _, id := range cands {
				pkg := b.idToPkg[id]
				pkgEk := EntityKey(pkg)
				localVer, hasLocal := localEntityVersion[pkgEk]
				if hasLocal && CompareEVR(pkg.Version, localVer) <= 0 {
					b.solver.AddClause([]int{-id})
					b.forcedFalseIDs[id] = true
				} else {
					validCands = append(validCands, id)
				}
			}
			if len(validCands) > 0 {
				b.solver.AddClause(validCands)
			}
		case ActionDowngrade:
			var validCands []int
			for _, id := range cands {
				pkg := b.idToPkg[id]
				pkgEk := EntityKey(pkg)
				localVer, hasLocal := localEntityVersion[pkgEk]
				if hasLocal && CompareEVR(pkg.Version, localVer) >= 0 {
					b.solver.AddClause([]int{-id})
					b.forcedFalseIDs[id] = true
				} else {
					validCands = append(validCands, id)
				}
			}
			if len(validCands) > 0 {
				b.solver.AddClause(validCands)
			}
		default:
			b.solver.AddClause(cands)
		}
	}

	groups := make(map[string][]int)
	for id, pkg := range b.idToPkg {
		groups[EntityKey(pkg)] = append(groups[EntityKey(pkg)], id)
	}
	for _, ids := range groups {
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				b.solver.AddClause([]int{-ids[i], -ids[j]})
			}
		}
	}

	for id, pkg := range b.idToPkg {
		if b.forcedFalseIDs[id] {
			continue
		}

		for repName, repConstraint := range pkg.Replaces {
			for _, rID := range b.providerIndex[repName] {
				if rID == id {
					continue
				}
				rPkg := b.idToPkg[rID]
				if matchConstraint(rPkg.Version, repConstraint) {
					b.solver.AddClause([]int{-id, -rID})
					b.conflictPairs = append(b.conflictPairs, ConflictEntry{
						PackageA: pkg.Name, VersionA: pkg.Version,
						PackageB: rPkg.Name, VersionB: rPkg.Version,
						Type:     "replaces",
					})
				}
			}
		}

		for _, depGroup := range pkg.Dependencies {
			var totalGroupSatisfiers []int
			for _, dep := range depGroup.Alternatives {
				for _, depID := range b.providerIndex[dep.Name] {
					depPkg := b.idToPkg[depID]
					arch := depPkg.Architecture
					explicitArchMatch := arch != "" && strings.HasSuffix(dep.Name, "("+arch+")")
					if arch != "noarch" && arch != "any" && depPkg.MultiArch != MultiArchForeign && arch != pkg.Architecture && !explicitArchMatch {
						continue
					}
					if SatisfiesDependency(depPkg, dep.Name, dep.Constraint) {
						totalGroupSatisfiers = append(totalGroupSatisfiers, depID)
					}
				}
			}
			if len(totalGroupSatisfiers) == 0 {
				// Ignore pre-existing unsatisfiable deps on already-installed packages that
				// are not requested targets, so unrelated local DB entries do not poison
				// the transaction (and are not falsely marked for removal).
				if b.localPkgIDs[id] && !b.hasAnyTarget(pkg.Name, pkg.Architecture) {
					continue
				}
				// For non-local candidates, forbid selecting this package instead of
				// aborting the whole solve; only report a hard conflict if it is forced true.
				if !b.solver.AddClause([]int{-id}) {
					if b.conflictMsg == "" {
						var missing string
						for i, dep := range depGroup.Alternatives {
							if i > 0 {
								missing += " | "
							}
							missing += dep.Name
							if dep.Constraint != "" {
								missing += " " + dep.Constraint
							}
						}
						b.conflictMsg = fmt.Sprintf("%s(%s) %s 无法安装: 缺少必要依赖 [%s]，且没有可用的替代方案", pkg.Name, pkg.Architecture, pkg.Version, missing)
					}
				}
				b.forcedFalseIDs[id] = true
				for _, dep := range depGroup.Alternatives {
					b.unsatDeps = append(b.unsatDeps, UnsatDependency{
						Package: pkg.Name, Version: pkg.Version,
						DepName: dep.Name, Constraint: dep.Constraint,
					})
				}
				break
			} else {
				suffCopy := make([]int, len(totalGroupSatisfiers))
				copy(suffCopy, totalGroupSatisfiers)
				b.solver.AddClause(append([]int{-id}, suffCopy...))
			}
		}

		for breakName, constraint := range pkg.Breaks {
			for _, bID := range b.providerIndex[breakName] {
				if matchConstraint(b.idToPkg[bID].Version, constraint) {
					b.solver.AddClause([]int{-id, -bID})
				}
			}
		}
	}
}

func (b *CNFBuilder) GetSolver() *CDCLSolver { return b.solver }

func (b *CNFBuilder) computeProtectedClosure() map[int]bool {
	protected := make(map[int]bool)
	for eid := range b.essentialPkgIDs {
		protected[eid] = true
	}

	changed := true
	for changed {
		changed = false
		for id := range protected {
			pkg := b.idToPkg[id]
			for _, depGroup := range pkg.Dependencies {
				for _, dep := range depGroup.Alternatives {
					for _, depID := range b.providerIndex[dep.Name] {
						if !protected[depID] {
							depPkg := b.idToPkg[depID]
							arch := depPkg.Architecture
							if arch == "noarch" || arch == "any" || arch == pkg.Architecture {
								if SatisfiesDependency(depPkg, dep.Name, dep.Constraint) {
									protected[depID] = true
									changed = true
								}
							}
						}
					}
				}
			}
		}
	}

	return protected
}
