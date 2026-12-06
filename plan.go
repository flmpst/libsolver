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

	// BFS reachability starting strictly from user-requested targets and already-installed local entities.
	// Prevents disconnected remote dependency cycles (e.g. dbus <-> systemd-libs) from leaking into unrelated installs.
	reachable := make(map[int]bool)
	var queue []int
	for _, v := range model {
		pkg := b.idToPkg[v]
		ek := EntityKey(pkg)
		isSeed := b.localPkgIDs[v] || b.targetActionMap[ek] != "" || b.targetActionMap[pkg.Name] != ""
		if !isSeed {
			if _, hadLocal := localMap[ek]; hadLocal {
				isSeed = true
			}
		}
		if !isSeed {
			for _, t := range req.Targets {
				if t.Action == ActionRemove {
					continue
				}
				tName, tArch := t.Name, ""
				for i, c := range t.Name {
					if c == ':' {
						tName, tArch = t.Name[:i], t.Name[i+1:]
						break
					}
				}
				if (pkg.Name == tName && (tArch == "" || pkg.Architecture == tArch)) || pkg.Provides[tName] != nil {
					isSeed = true
					break
				}
			}
		}
		if isSeed {
			reachable[v] = true
			queue = append(queue, v)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		curPkg := b.idToPkg[cur]
		for _, depGroup := range curPkg.Dependencies {
			for _, dep := range depGroup.Alternatives {
				for _, depID := range b.providerIndex[dep.Name] {
					if !modelSet[depID] || reachable[depID] {
						continue
					}
					depPkg := b.idToPkg[depID]
					arch := depPkg.Architecture
					if (arch == "noarch" || arch == "any" || depPkg.MultiArch == MultiArchForeign || arch == curPkg.Architecture) &&
						SatisfiesDependency(depPkg, dep.Name, dep.Constraint) {
						reachable[depID] = true
						queue = append(queue, depID)
					}
				}
			}
		}
	}
	for _, v := range model {
		if !reachable[v] {
			continue
		}
		pkg := b.idToPkg[v]
		ek := EntityKey(pkg)
		targetPkgs = append(targetPkgs, pkg)
		targetMap[ek] = pkg
		activeAsgnMap[PkgKey(pkg)] = true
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
	visited := make([]bool, len(pkgs))
	for len(result) < len(pkgs) {
		if len(queue) == 0 {
			// Break a local dependency cycle (e.g. dbus <-> systemd-libs) by picking the unvisited node
			// with minimum remaining in-degree, then resume Kahn's topological sort for all downstream layers.
			best := -1
			for i := range pkgs {
				if visited[i] {
					continue
				}
				if best == -1 || inDeg[i] < inDeg[best] || (inDeg[i] == inDeg[best] && pkgs[i].Name < pkgs[best].Name) {
					best = i
				}
			}
			if best == -1 {
				break
			}
			queue = append(queue, best)
		}
		u := queue[0]
		queue = queue[1:]
		if visited[u] {
			continue
		}
		visited[u] = true
		result = append(result, pkgs[u])
		nexts := make([]int, 0)
		for _, v := range adj[u] {
			inDeg[v]--
			if inDeg[v] <= 0 && !visited[v] {
				nexts = append(nexts, v)
			}
		}
		sort.Ints(nexts)
		queue = append(queue, nexts...)
	}
	return result
}
