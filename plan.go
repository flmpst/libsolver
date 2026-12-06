package libsolver

import "sort"

func (b *CNFBuilder) BuildTransactionPlan(localDB []Package, model []int, req Request) []TransactionRecord {
	localMap := make(map[string]Package, len(localDB))
	for _, p := range localDB {
		localMap[EntityKey(p)] = p
	}

	modelSet := make(map[int]bool)
	for _, v := range model {
		modelSet[v] = true
	}

	var targetPkgs []Package
	targetMap := make(map[string]Package)
	activeAsgnMap := make(map[string]bool)

	for _, v := range model {
		pkg := b.idToPkg[v]
		ek := EntityKey(pkg)
		isTarget := b.targetActionMap[ek] != "" || b.targetActionMap[pkg.Name] != ""
		if !isTarget {
			for _, t := range req.Targets {
				tName, tArch := t.Name, ""
				for i, c := range t.Name {
					if c == ':' {
						tName, tArch = t.Name[:i], t.Name[i+1:]
						break
					}
				}
				if (pkg.Name == tName && (tArch == "" || pkg.Architecture == tArch)) || pkg.Provides[tName] != nil {
					isTarget = true
					break
				}
			}
		}
		isLocal := b.localPkgIDs[v]
		isDep := false
		for _, other := range model {
			if other == v {
				continue
			}
			otherPkg := b.idToPkg[other]
			for _, depGroup := range otherPkg.Dependencies {
				for _, dep := range depGroup.Alternatives {
					for _, depID := range b.providerIndex[dep.Name] {
						if depID == v && SatisfiesDependency(pkg, dep.Name, dep.Constraint) {
							arch := pkg.Architecture
							if arch == "noarch" || arch == "any" || pkg.MultiArch == MultiArchForeign || arch == otherPkg.Architecture {
								isDep = true
							}
						}
					}
				}
			}
		}
		if isTarget || isLocal || isDep {
			targetPkgs = append(targetPkgs, pkg)
			targetMap[ek] = pkg
			activeAsgnMap[PkgKey(pkg)] = true
		}
	}

	var plan []TransactionRecord

	// 7a. Reverse topo removal
	var rawRemoves []Package
	for ek, lp := range localMap {
		if _, exists := targetMap[ek]; !exists {
			rawRemoves = append(rawRemoves, lp)
		}
	}

	sortedRemoves := topoSortTransaction(rawRemoves, activeAsgnMap)
	for i, j := 0, len(sortedRemoves)-1; i < j; i, j = i+1, j-1 {
		sortedRemoves[i], sortedRemoves[j] = sortedRemoves[j], sortedRemoves[i]
	}

	for _, lp := range sortedRemoves {
		reason := ReasonConflict
		if b.targetActionMap[EntityKey(lp)] == ActionRemove {
			reason = ReasonUserRequest
		} else {
			for _, tp := range targetPkgs {
				if tp.Name == lp.Name && tp.Architecture == lp.Architecture && tp.Version != lp.Version {
					reason = ReasonReplacement
					break
				}
			}
		}

		plan = append(plan, TransactionRecord{
			Action:       ActionRemove,
			PackageName:  lp.Name,
			Architecture: lp.Architecture,
			OldVersion:   lp.Version,
			Reason:       reason,
			Impact:       lp.Impact,
			Repository:   lp.Repository,
		})
	}

	// 7b. Forward topo install/upgrade
	sorted := topoSortTransaction(targetPkgs, activeAsgnMap)
	for _, tp := range sorted {
		ek := EntityKey(tp)
		lp, exists := localMap[ek]

		if !exists {
			reason := ReasonDependency
			if b.targetActionMap[ek] == ActionInstall {
				reason = ReasonUserRequest
			}
			plan = append(plan, TransactionRecord{
				Action:       ActionInstall,
				PackageName:  tp.Name,
				Architecture: tp.Architecture,
				NewVersion:   tp.Version,
				Reason:       reason,
				Impact:       tp.Impact,
				Repository:   tp.Repository,
			})
			continue
		}

		cmp := CompareEVR(tp.Version, lp.Version)
		if cmp > 0 {
			reason := ReasonReplacement
			if b.targetActionMap[ek] == ActionUpgrade {
				reason = ReasonUserRequest
			}
			plan = append(plan, TransactionRecord{
				Action:       ActionUpgrade,
				PackageName:  tp.Name,
				Architecture: tp.Architecture,
				OldVersion:   lp.Version,
				NewVersion:   tp.Version,
				Reason:       reason,
				Impact:       MaxImpact(lp.Impact, tp.Impact),
				Repository:   tp.Repository,
			})
		} else if cmp < 0 {
			plan = append(plan, TransactionRecord{
				Action:       ActionDowngrade,
				PackageName:  tp.Name,
				Architecture: tp.Architecture,
				OldVersion:   lp.Version,
				NewVersion:   tp.Version,
				Reason:       ReasonUserRequest,
				Impact:       MaxImpact(lp.Impact, tp.Impact),
				Repository:   tp.Repository,
			})
		}
	}

	return plan
}

func topoSortTransaction(pkgs []Package, activeAsgn map[string]bool) []Package {
	inDeg := make([]int, len(pkgs))
	adj := make([][]int, len(pkgs))

	// Fix #5: build index filtered by activeAsgn only
	nameToPkgIndices := make(map[string][]int)
	for i, p := range pkgs {
		k := PkgKey(p)
		if !activeAsgn[k] {
			continue
		}
		nameToPkgIndices[p.Name] = append(nameToPkgIndices[p.Name], i)
		for cap := range p.Provides {
			nameToPkgIndices[cap] = append(nameToPkgIndices[cap], i)
		}
	}

	for i, p := range pkgs {
		k := PkgKey(p)
		if !activeAsgn[k] {
			continue
		}
		for _, depGroup := range p.Dependencies {
			for _, dep := range depGroup.Alternatives {
				for _, j := range nameToPkgIndices[dep.Name] {
					if j == i {
						continue
					}
					depPkg := pkgs[j]
					depUniqueKey := PkgKey(depPkg)
					if activeAsgn[depUniqueKey] && SatisfiesDependency(depPkg, dep.Name, dep.Constraint) {
						adj[j] = append(adj[j], i)
						inDeg[i]++
					}
				}
			}
		}
	}

	queue := make([]int, 0, len(pkgs))
	for i, d := range inDeg {
		if d == 0 {
			queue = append(queue, i)
		}
	}
	sort.Ints(queue)

	result := make([]Package, 0, len(pkgs))
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		result = append(result, pkgs[u])
		nexts := make([]int, 0)
		for _, v := range adj[u] {
			inDeg[v]--
			if inDeg[v] == 0 {
				nexts = append(nexts, v)
			}
		}
		sort.Ints(nexts)
		queue = append(queue, nexts...)
	}

	if len(result) < len(pkgs) {
		for i, p := range pkgs {
			if inDeg[i] > 0 {
				result = append(result, p)
			}
		}
	}
	return result
}
