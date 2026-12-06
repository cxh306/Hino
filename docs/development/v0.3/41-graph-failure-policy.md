# Commit 41 - Graph Failure Policy

## 问题背景

当前 Graph Scheduler 采用 Fail-Fast 策略，
任何节点失败都会导致整个 Graph 停止。

但不同节点之间具有不同的依赖关系，
部分节点失败不应该阻止其他任务继续执行。

## 设计目标

实现强弱依赖、局部失败传播、
降级执行及节点异常恢复能力。

## 实现方案

- 定义 FailurePolicy。
- 支持 FailFast 和 Continue 两种策略。
- 定义 DependencyType。
- 支持 Strong 和 Weak 两种依赖。
- 增加 Blocked 和 Degraded 边状态。
- 区分正常跳过与依赖失败跳过。
- 根据边状态决定节点是否执行。
- 支持多层强依赖失败传播。
- 汇总节点错误并保留部分执行结果。
- 实现节点及条件函数的 Panic Recovery。

## 设计取舍

- 默认保留 Fail-Fast 行为。
- 普通边默认采用强依赖。
- 全局失败策略与局部依赖类型分离。
- 弱依赖失败不传递无效输出。
- Continue 模式不忽略节点错误。
- 条件判断错误仍然导致全局终止。
- 保留单写者调度模型。
- 保留原有 Context 取消及 Drain 机制。
- 不支持强制终止 Goroutine。
- 暂不支持弱条件边。

## 验证方式

通过单元测试验证强弱依赖、
多层失败传播、独立节点执行、
降级执行、异常恢复及错误汇总。

## 后续演进

接入 DAG Planner，
将 LLM 生成的任务规划转换为
可编译、可调度的 Graph。