package libsolver

type Optimizer struct {
	builder *CNFBuilder
}

func NewOptimizer(builder *CNFBuilder) *Optimizer {
	return &Optimizer{builder: builder}
}

func (o *Optimizer) applyWeights(solver *CDCLSolver) {
	for v := 1; v <= o.builder.nextID-1; v++ {
		pkg := o.builder.idToPkg[v]
		ek := EntityKey(pkg)
		action := o.builder.targetActionMap[ek]

		var w float64

		if o.builder.essentialPkgIDs[v] && action != ActionRemove {
			w += 1000.0
		}

		if o.builder.localPkgIDs[v] {
			if action == ActionRemove {
				w -= 100.0
			} else if action == "" {
				w += 5000.0
			}
		}

		if action == ActionInstall {
			w += 200.0
		} else if action == ActionUpgrade {
			if o.builder.localPkgIDs[v] {
				w += 300.0
			} else {
				w += 100.0
			}
		} else if action == ActionDowngrade {
			w -= 50.0
		}

		if !o.builder.localPkgIDs[v] {
			w -= 10.0
		}

		for _, otherID := range o.builder.providerIndex[pkg.Name] {
			if otherID == v {
				continue
			}
			other := o.builder.idToPkg[otherID]
			if other.Architecture != pkg.Architecture {
				continue
			}
			p1, p2 := EffectivePriority(pkg), EffectivePriority(other)
			if p1 > p2 {
				w += 500.0
			} else if p1 < p2 {
				w -= 500.0
			} else if CompareEVR(pkg.Version, other.Version) > 0 {
				w += 20.0
			} else if CompareEVR(pkg.Version, other.Version) < 0 {
				w -= 20.0
			}
		}

		solver.SetWeight(v, w)
	}
}

func (o *Optimizer) Optimize(maxIter int) ([]int, bool) {
	model, ok := o.builder.solver.Solve(5000)
	if !ok {
		return nil, false
	}

	bestScore := o.scoreSolution(model)
	bestModel := make([]int, len(model))
	copy(bestModel, model)

	for i := 0; i < maxIter; i++ {
		freshSolver := NewCDCLSolver(o.builder.nextID)
		freshSolver.SetLocalIDs(o.builder.localPkgIDs)
		for _, clause := range o.builder.solver.clauses {
			litsCopy := make([]int, len(clause.Lits))
			copy(litsCopy, clause.Lits)
			freshSolver.AddClause(litsCopy)
		}
		blockClause := make([]int, 0, len(model))
		for _, v := range model {
			blockClause = append(blockClause, -v)
		}
		freshSolver.AddClause(blockClause)

		o.applyWeights(freshSolver)
		model, ok = freshSolver.Solve(5000)
		if !ok {
			break
		}

		score := o.scoreSolution(model)
		if score > bestScore {
			bestScore = score
			bestModel = make([]int, len(model))
			copy(bestModel, model)
		} else if score == bestScore {
			break
		}
	}

	return bestModel, true
}

func (o *Optimizer) scoreSolution(model []int) float64 {
	var score float64
	newInstalls := 0

	modelSet := make(map[int]bool)
	for _, v := range model {
		modelSet[v] = true
	}

	for _, v := range model {
		pkg := o.builder.idToPkg[v]
		ek := EntityKey(pkg)

		if o.builder.localPkgIDs[v] {
			if o.builder.targetActionMap[ek] != ActionRemove {
				score += 100.0
			}
		} else {
			newInstalls++
		}

		if o.builder.essentialPkgIDs[v] {
			score += 100.0
		}

		if !o.builder.localPkgIDs[v] {
			score -= 1.0
		}

		for _, otherID := range o.builder.providerIndex[pkg.Name] {
			if otherID == v {
				continue
			}
			other := o.builder.idToPkg[otherID]
			if other.Architecture != pkg.Architecture {
				continue
			}
			p1, p2 := EffectivePriority(pkg), EffectivePriority(other)
			if p1 > p2 {
				score += 500.0
			} else if p1 < p2 {
				score -= 500.0
			} else if CompareEVR(pkg.Version, other.Version) > 0 {
				score += 10.0
			} else if CompareEVR(pkg.Version, other.Version) < 0 {
				score -= 10.0
			}
		}
	}

	score -= float64(newInstalls) * 50.0

	return score
}
