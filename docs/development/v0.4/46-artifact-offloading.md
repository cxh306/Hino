# Commit 46 - Artifact Offloading

## 问题背景与设计

Reduction 只控制模型可见内容，StepRecord 仍保存完整结果，且截断信息无法主动恢复。Artifact Offloading 将超过 `MaxToolResultRunes` 的原始内容保存至磁盘，成功后将 Artifact ID、原始 Rune 数和首尾预览写入 History / StepRecord。保存失败保留尚未外置的原始证据并返回错误。

`harness/artifact.Store` 提供 Save / Read；LocalStore 为每个 Run 创建独立目录，分页使用零起始 Unicode Rune 偏移，单次最多 1000 Runes。`read_artifact` 复用 GenericTool，输出 content / next_offset / eof，根据结果上限预留 JSON 序列化空间并降低页大小，成功页不再外置或截断。

`runArtifacts` 持有 Store、复制后的 Registry 和 Executor；DAG 子任务共享，独立 Run 隔离，不改写全局 Registry。Synthesis / Verification 使用有界证据，不自动重读原文件。默认关闭，`--artifact-root` 非空时要求 `--max-tool-result-runes >= 512`。

## 测试与局限

覆盖 Unicode、并发保存、非法 ID、错误保留、分页完整性、DAG 共享与 Run 隔离。当前本地文件仍需清理，首次工具返回有瞬时内存占用，Rune 扫描非随机访问。目录是可信配置，不等同于完整沙箱。完整回归状态见 V0.4 Evaluation。
