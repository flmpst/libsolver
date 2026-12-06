# libsolver v2

FMPM v2 的纯 Go CDCL SAT 依赖求解器与全新 **C ABI v2（`libsolver.so` + `fmpm_solver.h`）**。

## 相比 v1 的核心重构
- **安全 C ABI（`cgo.Handle` 句柄）**：彻底移除跨 C 边界传递 Go 结构体指针的未定义行为，统一采用 `uint64_t` 不透明句柄 + 存活句柄注册表 + 全导出函数 `recover()` 防护（空句柄/重复释放/越界索引绝不崩溃）。
- **零泄漏内存所有权**：遍历事务项采用带 `struct_size` 校验的版本化结构体 `fmpm_tx_item_t`，所有 `const char*` 均由 `tx` 句柄统一托管并在 `fmpm_tx_free()` 释放，彻底消灭旧版逐字段 `FreeCString` 泄漏。
- **v2 语义完整接入**：
  - 仓库优先级（`repo_priority`，大数优先：`100 > 50 > 10`，高优先级档位压过低优先级更高版本）与来源粘性（`allow_vendor_change`）；
  - `pinned` 版本锁定硬约束 + 人话冲突建议（自动提示 `fmpm unhold <pkg>`）；
  - `protected` 保护包防误删 + `multi_arch: "foreign"` 跨架构依赖满足；
  - `impact`（`none` / `session` / `reboot` / `critical_runtime`）事务最高影响聚合（`fmpm_tx_max_impact`），直接对接 `sysmanager (@sre)`。

## 构建与测试

```bash
# 运行 Go 单元测试（39 个用例）
make test

# 编译 libsolver.so 并运行 C 语言端到端 ABI 测试
make test-c
```
