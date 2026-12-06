package libsolver

import (
	"encoding/json"
	"fmt"
	"strings"
)

func Resolve(input InputData) OutputData {
	builder := NewCNFBuilder()
	builder.InitPool(input.RemoteRepo, input.LocalDB, input.Request)
	builder.BuildClauses(input.Request, input.LocalDB)

	if builder.conflictMsg != "" {
		report := builder.buildConflictReport()
		return buildError(1002, formatConflictMessage(report), report)
	}

	optimizer := NewOptimizer(builder)
	model, ok := optimizer.Optimize(20)
	if !ok {
		report := builder.buildConflictReport()
		return buildError(1002, formatConflictMessage(report), report)
	}

	plan := builder.BuildTransactionPlan(input.LocalDB, model, input.Request)
	maxImpact := ImpactNone
	for _, rec := range plan {
		maxImpact = MaxImpact(maxImpact, rec.Impact)
	}
	return OutputData{Status: "SUCCESS", ErrorCode: 0, MaxImpact: maxImpact, TransactionPlan: plan}
}

func ResolveJSON(input InputData) string {
	out := Resolve(input)
	b, _ := json.Marshal(out)
	return string(b)
}

func formatConflictMessage(report *ConflictReport) string {
	var parts []string

	if report.EssentialViolation != "" {
		parts = append(parts, fmt.Sprintf("无法移除核心系统包: %s", report.EssentialViolation))
	}

	if len(report.UnsatDependencies) > 0 {
		for _, u := range report.UnsatDependencies {
			constraint := u.Constraint
			if constraint == "" {
				constraint = "(无版本约束)"
			}
			parts = append(parts, fmt.Sprintf("%s 需要 %s %s，但该依赖无法满足",
				u.Package, u.DepName, constraint))
		}
	}

	if len(report.Conflicts) > 0 {
		for _, c := range report.Conflicts {
			parts = append(parts, fmt.Sprintf("%s 与 %s 存在冲突，无法共存",
				c.PackageA, c.PackageB))
		}
	}

	if len(parts) == 0 {
		if report.Message != "" {
			return report.Message
		}
		return "依赖解析失败: 无法找到满足所有约束的解决方案"
	}

	return "依赖冲突:\n  " + strings.Join(parts, "\n  ")
}

func (b *CNFBuilder) buildConflictReport() *ConflictReport {
	report := &ConflictReport{
		Conflicts:         dedupConflictEntries(b.conflictPairs),
		UnsatDependencies: b.unsatDeps,
		Message:           b.conflictMsg,
	}

	if len(report.Conflicts) == 0 {
		report.Conflicts = nil
	}
	if len(report.UnsatDependencies) == 0 {
		report.UnsatDependencies = nil
	}

	for eid := range b.essentialPkgIDs {
		epkg := b.idToPkg[eid]
		if b.targetActionMap[EntityKey(epkg)] == ActionRemove {
			report.EssentialViolation = epkg.Name + "(" + epkg.Version + ")"
			break
		}
	}
	for pid := range b.pinnedPkgIDs {
		pp := b.idToPkg[pid]
		report.Suggestions = append(report.Suggestions,
			fmt.Sprintf("软件包 %s(%s) 已被版本锁定，可先运行 `fmpm unhold %s` 后重试", pp.Name, pp.Version, pp.Name))
	}

	return report
}

func buildError(code int, msg string, report *ConflictReport) OutputData {
	if report == nil {
		report = &ConflictReport{Message: msg}
	} else if report.Message == "" {
		report.Message = msg
	}
	return OutputData{
		Status:         "ERROR",
		ErrorCode:      code,
		ConflictReport: report,
	}
}

func dedupConflictEntries(entries []ConflictEntry) []ConflictEntry {
	seen := make(map[string]bool)
	var result []ConflictEntry
	for _, e := range entries {
		key1 := e.PackageA + "->" + e.PackageB
		key2 := e.PackageB + "->" + e.PackageA
		if seen[key1] || seen[key2] {
			continue
		}
		seen[key1] = true
		result = append(result, e)
	}
	return result
}
