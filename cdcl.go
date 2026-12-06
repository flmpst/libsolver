package libsolver

import "container/heap"

const (
	UndefVal = 0
	TrueVal  = 1
	FalseVal = 2
)

type Clause struct {
	Lits    []int
	Learned bool
	Rank    int
}

type Watcher struct {
	ClIdx int
	Blit  int
}

type CDCLSolver struct {
	clauses         []Clause
	watchers        map[int][]Watcher
	level           []int
	trail           []int
	qhead           int
	assigns         []int
	reasons         []int
	polarity        []bool
	act             []float64
	heap            *VarHeap
	localIDs        map[int]bool
	decLevel        int
	maxLearnts      int
	learntFact      float64
	nConflicts      int
	lastCheckedClause int
}

func NewCDCLSolver(nVars int) *CDCLSolver {
	s := &CDCLSolver{
		watchers:   make(map[int][]Watcher),
		maxLearnts: 2000,
		learntFact: 1.1,
	}
	s.init(nVars)
	return s
}

func (s *CDCLSolver) init(n int) {
	s.level = make([]int, n+1)
	s.trail = make([]int, 0, n*4)
	s.assigns = make([]int, n+1)
	s.reasons = make([]int, n+1)
	s.polarity = make([]bool, n+1)
	s.act = make([]float64, n+1)
	s.heap = &VarHeap{vs: make([]int, 0, n), solver: s}
	for v := 1; v <= n; v++ {
		s.polarity[v] = true
		heap.Push(s.heap, v)
	}
}

func (s *CDCLSolver) NVars() int         { return len(s.assigns) - 1 }
func (s *CDCLSolver) DecisionLevel() int { return s.decLevel }
func (s *CDCLSolver) RootLevel() bool    { return s.decLevel == 0 }

func (s *CDCLSolver) LitValue(lit int) int {
	v := absLit(lit)
	if v >= len(s.assigns) {
		return UndefVal
	}
	a := s.assigns[v]
	if a == UndefVal {
		return UndefVal
	}
	if lit > 0 {
		return a
	}
	if a == TrueVal {
		return FalseVal
	}
	return TrueVal
}

func (s *CDCLSolver) Level(v int) int  { return s.level[absLit(v)] }
func (s *CDCLSolver) Reason(v int) int { return s.reasons[absLit(v)] }

func negLit(lit int) int {
	if lit > 0 {
		return -lit
	}
	if lit < 0 {
		return -lit
	}
	return 0
}

func (s *CDCLSolver) AddClause(lits []int) bool {
	if len(lits) == 0 {
		return false
	}
	if len(lits) == 1 {
		if !s.EnsureAssign(lits[0], 0, -1) {
			return false
		}
		s.clauses = append(s.clauses, Clause{Lits: []int{lits[0]}})
		return true
	}
	idx := len(s.clauses)
	s.clauses = append(s.clauses, Clause{Lits: make([]int, len(lits))})
	copy(s.clauses[idx].Lits, lits)
	s.watchers[-lits[0]] = append(s.watchers[-lits[0]], Watcher{ClIdx: idx, Blit: lits[1]})
	s.watchers[-lits[1]] = append(s.watchers[-lits[1]], Watcher{ClIdx: idx, Blit: lits[0]})
	return true
}

func (s *CDCLSolver) CheckNewClauses() bool {
	for ci := s.lastCheckedClause; ci < len(s.clauses); ci++ {
		clause := &s.clauses[ci]
		allFalse := true
		for _, lit := range clause.Lits {
			v := absLit(lit)
			if v >= len(s.assigns) || s.assigns[v] == UndefVal {
				allFalse = false
				break
			}
			if (lit > 0 && s.assigns[v] == TrueVal) || (lit < 0 && s.assigns[v] == FalseVal) {
				allFalse = false
				break
			}
		}
		if allFalse {
			s.lastCheckedClause = ci + 1
			return false
		}
	}
	s.lastCheckedClause = len(s.clauses)
	return true
}

func (s *CDCLSolver) SetWeight(v int, w float64) {
	if v > 0 && v < len(s.act) {
		s.act[v] = w
		s.heap.Fix(v)
	}
}

func (s *CDCLSolver) SetLocalIDs(ids map[int]bool) {
	s.localIDs = ids
}

func (s *CDCLSolver) EnsureAssign(lit, lev, reason int) bool {
	if lit == 0 {
		return true
	}
	v := absLit(lit)
	sign := TrueVal
	if lit < 0 {
		sign = FalseVal
	}
	if v >= len(s.assigns) {
		return false
	}
	if s.assigns[v] != UndefVal {
		return s.assigns[v] == sign
	}
	s.assigns[v] = sign
	s.level[v] = lev
	s.reasons[v] = reason
	s.trail = append(s.trail, lit)
	return true
}

func (s *CDCLSolver) Propagate() int {
	conflict := -1
	for s.qhead < len(s.trail) && conflict == -1 {
		p := s.trail[s.qhead]
		s.qhead++
		s.act[absLit(p)] += 1.0

		ws := s.watchers[p]
		j := 0
		for i := 0; i < len(ws); i++ {
			w := ws[i]
			cls := &s.clauses[w.ClIdx]

			if len(cls.Lits) == 1 {
				if s.LitValue(cls.Lits[0]) == FalseVal {
					conflict = w.ClIdx
					for i++; i < len(ws); i++ {
						ws[j] = ws[i]
						j++
					}
					break
				}
				ws[j] = w
				j++
				continue
			}

			if cls.Lits[0] != -p {
				cls.Lits[0], cls.Lits[1] = cls.Lits[1], cls.Lits[0]
			}

			other := cls.Lits[1]

			if s.LitValue(other) == TrueVal {
				ws[j] = w
				j++
				continue
			}

			found := false
			for k := 2; k < len(cls.Lits); k++ {
				if s.LitValue(cls.Lits[k]) != FalseVal {
					cls.Lits[0], cls.Lits[k] = cls.Lits[k], cls.Lits[0]
					s.watchers[-cls.Lits[0]] = append(s.watchers[-cls.Lits[0]], Watcher{ClIdx: w.ClIdx, Blit: cls.Lits[1]})
					found = true
					break
				}
			}
			if found {
				continue
			}

			ws[j] = w
			j++

			if s.LitValue(other) == FalseVal {
				conflict = w.ClIdx
				for i++; i < len(ws); i++ {
					ws[j] = ws[i]
					j++
				}
				break
			}
			if !s.EnsureAssign(other, s.level[absLit(p)], w.ClIdx) {
				conflict = w.ClIdx
				for i++; i < len(ws); i++ {
					ws[j] = ws[i]
					j++
				}
				break
			}
		}
		s.watchers[p] = ws[:j]
	}
	return conflict
}

func (s *CDCLSolver) BumpVar(v int) {
	if v > 0 && v < len(s.act) {
		s.act[v] += 1.0
		s.heap.Bump(v)
	}
}

func (s *CDCLSolver) Decay() {
	for i := range s.act {
		s.act[i] *= 1.0 / 1.05
	}
	s.heap.Decay()
}

func (s *CDCLSolver) Analyze(conflictClIdx int, learner *Clause, learntLits *[]int) (assertV int, btLevel int) {
	*learntLits = (*learntLits)[:0]
	seen := make(map[int]bool)
	p := 0
	nAtLevel := 0
	btLevel = 0

	conflictCls := &s.clauses[conflictClIdx]
	for _, lit := range conflictCls.Lits {
		v := absLit(lit)
		if seen[v] {
			continue
		}
		seen[v] = true
		s.BumpVar(v)
		if s.Level(v) == s.DecisionLevel() {
			nAtLevel++
		} else if s.Level(v) > 0 {
			*learntLits = append(*learntLits, negLit(lit))
			if s.Level(v) > btLevel {
				btLevel = s.Level(v)
			}
		}
	}

	trailIdx := len(s.trail) - 1
	for nAtLevel > 1 {
		for trailIdx >= 0 {
			lit := s.trail[trailIdx]
			trailIdx--
			if seen[absLit(lit)] && s.Level(absLit(lit)) == s.DecisionLevel() {
				p = lit
				break
			}
		}

		reasonClIdx := s.Reason(p)
		if reasonClIdx < 0 || reasonClIdx >= len(s.clauses) {
			break
		}
		reasonCls := &s.clauses[reasonClIdx]
		if reasonCls.Learned {
			s.BumpVar(absLit(reasonCls.Rank))
		}

		for _, lit := range reasonCls.Lits {
			v := absLit(lit)
			if seen[v] {
				continue
			}
			seen[v] = true
			s.BumpVar(v)
			if s.Level(v) == s.DecisionLevel() {
				nAtLevel++
			} else if s.Level(v) > 0 {
				*learntLits = append(*learntLits, negLit(lit))
				if s.Level(v) > btLevel {
					btLevel = s.Level(v)
				}
			}
		}
		nAtLevel--
	}

	for i := len(s.trail) - 1; i >= 0; i-- {
		lit := s.trail[i]
		if seen[absLit(lit)] && s.Level(absLit(lit)) == s.DecisionLevel() {
			p = lit
			break
		}
	}

	*learntLits = append(*learntLits, negLit(p))
	if nAtLevel > 1 {
		learner.Rank = absLit(p)
	} else {
		learner.Rank = 0
	}
	return p, btLevel
}

func (s *CDCLSolver) Backtrack(toLevel int) {
	if s.decLevel <= toLevel {
		return
	}
	newTrail := s.trail[:0]
	for _, lit := range s.trail {
		v := absLit(lit)
		if s.level[v] <= toLevel {
			newTrail = append(newTrail, lit)
		} else {
			s.assigns[v] = UndefVal
			s.reasons[v] = -1
		}
	}
	s.trail = newTrail
	s.qhead = len(s.trail)
	s.decLevel = toLevel
}

func (s *CDCLSolver) Solve(maxConflicts int) ([]int, bool) {
	conflicts := 0
	for conflicts < maxConflicts {
		conflictCl := s.Propagate()
		if conflictCl != -1 {
			conflicts++
			s.nConflicts++
			if s.RootLevel() {
				return nil, false
			}
			var learner Clause
			lits := make([]int, 0, 16)
			_, btLevel := s.Analyze(conflictCl, &learner, &lits)
			s.Backtrack(btLevel)

			nLearnt := 0
			for _, c := range s.clauses {
				if c.Learned {
					nLearnt++
				}
			}
			if nLearnt >= s.maxLearnts {
				s.maxLearnts = int(float64(s.maxLearnts) * s.learntFact)
			}
			if learner.Rank != 0 {
				s.AddClause(lits)
				s.clauses[len(s.clauses)-1].Learned = true
				s.clauses[len(s.clauses)-1].Rank = learner.Rank
				s.BumpVar(learner.Rank)
			}
		} else {
			v := s.pickBranchLit()
			if v == 0 {
				if s.CheckNewClauses() {
					return s.extractModel(), true
				}
				if s.decLevel == 0 {
					return nil, false
				}
				s.Backtrack(s.decLevel - 1)
				continue
			}
			s.decLevel++
			s.EnsureAssign(v, s.decLevel, -1)
		}
		s.Decay()
	}
	return nil, false
}

func (s *CDCLSolver) pickBranchLit() int {
	for s.heap.Len() > 0 {
		v := heap.Pop(s.heap).(int)
		if s.assigns[v] == UndefVal {
			if s.localIDs != nil && s.localIDs[v] {
				return v
			}
			if s.polarity[v] {
				return v
			}
			return -v
		}
	}
	return 0
}

func (s *CDCLSolver) extractModel() []int {
	model := make([]int, 0, s.NVars())
	for v := 1; v <= s.NVars(); v++ {
		if s.assigns[v] == TrueVal {
			model = append(model, v)
		}
	}
	return model
}

func (s *CDCLSolver) allSatisfied() bool {
	for _, clause := range s.clauses {
		sat := false
		for _, lit := range clause.Lits {
			v := absLit(lit)
			if v < len(s.assigns) && s.assigns[v] != UndefVal {
				if (lit > 0 && s.assigns[v] == TrueVal) || (lit < 0 && s.assigns[v] == FalseVal) {
					sat = true
					break
				}
			}
		}
		if !sat {
			return false
		}
	}
	return true
}

func absLit(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

type VarHeap struct {
	vs     []int
	solver *CDCLSolver
}

func (h *VarHeap) Len() int           { return len(h.vs) }
func (h *VarHeap) Less(i, j int) bool { return h.solver.act[h.vs[i]] > h.solver.act[h.vs[j]] }
func (h *VarHeap) Swap(i, j int)      { h.vs[i], h.vs[j] = h.vs[j], h.vs[i] }
func (h *VarHeap) Push(x interface{}) { h.vs = append(h.vs, x.(int)) }
func (h *VarHeap) Pop() interface{} {
	n := len(h.vs)
	x := h.vs[n-1]
	h.vs = h.vs[:n-1]
	return x
}
func (h *VarHeap) Bump(v int) {
	for i, x := range h.vs {
		if x == v {
			heap.Fix(h, i)
			return
		}
	}
}
func (h *VarHeap) Decay() {}
func (h *VarHeap) Fix(v int) {
	for i, x := range h.vs {
		if x == v {
			heap.Fix(h, i)
			return
		}
	}
}
