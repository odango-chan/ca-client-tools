# Provider 2.0.0 / Interface Package `/2` 发布就绪资料（供 Tag/Release 授权使用）

> 状态：**IMPLEMENTED CANDIDATE / NOT_RELEASED / RELEASE_NOT_AUTHORIZED**。
> 基线：`ca-client-tools` main `b3314ad`（PR #49 原生 `/2` 输出 + PR #50 真实 pinned-Compiler CI 门禁已合并）。
> 本文是 Tag/Release 授权前的证据与检查清单，不创建 tag/Release，不声明 Provider 2.0.0 验收或 G0-06。
> 关联：Compiler 3.0.0 发布就绪资料；SR-031 发布就绪资料；Issue #45 / #47 / #62。

## 1. 发布范围（Provider 2.0.0）

| 项 | 内容 |
|---|---|
| 语言目标 | `connectionagent.io/v1.6.0`（仅此一项） |
| Interface Package | `connectionagent.io/interface-package/2`（`publisher{id,kind=provider}`，`capability`/`callable`/`schema` exports，`files[]{path}` 无 digest） |
| Provider 运行时绑定 | `provider.yaml`（Host runtime binding：版本/协议/snapshot digest/public→private binding map）+ `runtime-bindings.yaml`（`ca.tool-provider-runtime-bindings/v2`；`$ref` 指向公开 `interface/schemas/*`，无独立 `runtime/` 树） |
| 生成输入 | `contracts/provider-bindings/v3/provider-bindings.yaml`（v2 catalog 因单 Callable/Capability 规则被拒绝生成） |
| 可执行资产 | `ca-client-tools` windows/amd64、linux/amd64、linux/arm64（`CGO_ENABLED=0`，`-trimpath -buildvcs=false`） |
| 归档 | 平台 zip/tar.gz（含二进制 + `interface/` + `provider.yaml` + `runtime-bindings.yaml` + README/CHANGELOG）、OS-neutral `ca-client-tools_interface_<ver>.zip`（仅 `/2` Interface Package）、`SHA256SUMS` |
| **BREAKING** | 移除 `interface-package/v1alpha1` 输出、`tool-catalog.yaml`/`capabilities.json` wire、`TEST_FIXTURE_ONLY` 标记与 `--test-fixture-only`；Compiler 无 v1alpha1 兼容路径 |

## 2. 验证矩阵（当前真实证据）

| 门禁 | 证据 | 状态 |
|---|---|---|
| 全仓 Go 测试 | `GOWORK=off CA_SKILLC2=<skillc2> go test ./... -count=1`（PR #49 时 293 subtests PASS；含 providerfixture） | PASS（本机） |
| 生成与 verify | `ca-client-tools-release generate|verify --catalog contracts/provider-bindings/v3/provider-bindings.yaml --version 2.0.0-rc.1 …` → 7 interface files；`interface/package.json` 无 digest | PASS（本机） |
| 冻结 `/2` schema 一致性 | pinned `contracts/interface-package-2.schema.json` Git blob `f3ae1fd…` == Compiler `contracts/2/interface-package.schema.json`（`0edefe7`/`996b536`/当前 main） | 逐 blob 相同 |
| 真实 Compiler `/2` 链接（CI） | CI 检出 pinned Compiler `996b536`、构建 `skillc2`、`TestCompiler2*` 真实 PASS（linux+windows，日志已确认） | CI PASS |
| 真实 Compiler `/2` 链接（本机） | 同门禁 + 合并后 main `a9d4fde` 复测；v1alpha1 `API_VERSION_MISMATCH` 负例 | PASS |
| Compiler 侧反向消费 | Compiler CI 检出 pinned `ca-client-tools@a9d4fde`，生成 `/2` 包后 `TestRealPublisherInterfacePackage` PASS；跨生产者 loop 亦 PASS | 真实证据 |
| 发布工作流门禁 | `release.yml` 已改为 pinned Compiler 源码构建 + 真实 `/2` 链接门禁（tag 触发；本仓 PR CI 不覆盖该路径，首次 tag 需人工确认日志） | 待发布时验证 |

## 3. 发布前置条件（当前状态）

| # | 条件 | 状态 |
|---|---|---|
| 1 | Provider 2.0.0 版本号/tag/Release 单独授权 | **未授权** |
| 2 | Compiler 3.0.0 release 或明确 pin（发布工作流使用 pin `996b536`，可与 Compiler 发布解耦） | pin 已存在；建议与 Compiler 3.0.0 发布协调 |
| 3 | 下游消费方审计（Host/Plugin/Runtime 对旧 v1alpha1 包/`tool-catalog` 的引用） | 部分：Runtime 仅 v1alpha1 `SkillBuildArtifact`，不消费 Publisher 包；Host/Plugin 侧需逐项确认 |
| 4 | 发布说明标注 BREAKING 与 `/2` 消费要求 | 待写（CHANGELOG 已记录移除） |
| 5 | G0-06 评估口径 | 发布包被 Compiler/下游真实消费+验收前 **仍 MISSING** |
| 6 | Tag/Release 后的回归证据（从 tag 重建并重跑 §2 门禁） | 待授权后执行 |

## 3.1 受保护发布流水线（已加入 fail-closed 授权门禁）与运营配置项

`.github/workflows/release.yml` 增加了授权门禁：

- 触发：`v*` tag push（真实发布）或 `workflow_dispatch`（新增 `dry_run` 默认 true、`confirm_release` 默认 false）；
- dry-run 可指定 `dry_run_ref`（branch/commit，仅 `dry_run=true` 时允许）：检出未发布源码、使用合成版本 `v0.0.0` 构建并跑真实 Compiler `/2` 门禁，绝不发布；`release_tag` 的 tag 校验仅在非 dry-run-ref 路径执行。
- **发布前必须**：仓库变量 `PROVIDER_RELEASE_APPROVED = "true"`（显式发布授权，由总控设置）；dispatch 还必须 `dry_run=false` 且 `confirm_release=true`；
- 未满足授权：tag push 直接 `::error::` 失败；dispatch 默认只构建/校验并上传 workflow artifact，不创建 Release；
- 已入仓的真实编译器 `/2` 门禁与 verify/字节一致性检查在构建阶段继续执行。

**授权时需要设置的运营项（当前未设置）**：

| 项 | 类型 | 设置者 | 作用 |
|---|---|---|---|
| `PROVIDER_RELEASE_APPROVED` | repo variable | 总控 | 显式发布授权；未设置则 tag push 一律拒绝发布 |

## 4. 建议发布步骤骨架（仅在授权后执行）

1. 版本确认：`2.0.0`（tag `v2.0.0`）；
2. 从 tag 重建：`go run ./cmd/ca-client-tools-release generate --catalog contracts/provider-bindings/v3/provider-bindings.yaml --out <stage> --version 2.0.0 --provider-version 2.0.0`；
3. 发布工作流执行（tag 触发），人工确认 pinned Compiler `/2` 门禁日志真实执行；
4. 资产与 SHA256SUMS 核对；`interface/package.json` 无 digest；
5. Release notes：BREAKING 迁移、`/2` 消费要求、Compiler pin、已知限制（G0-06 MISSING、Host 集成 NOT_RUN）；
6. 发布后：从 Release 资产重新生成/消费验证（Compiler `/2` 门禁 + 至少一个下游消费），记录 SHA/run。

## 5. 明确不声称

- 不声称 Provider 2.0.0 已发布/验收或 G0-06 满足；
- 不声称 Host/Plugin/Runtime 端到端已接通；
- 不创建 tag/Release（需单独授权）。
