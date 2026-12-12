# Commit 06：Graph-based ReAct Agent

## 目标与范围

基于课程第 05 节的 Graph、Branch、Local State 和 StateHandler，组合出非流式 ReAct Agent。不重构 Compose，不替换闭包、类型擦除、Context 状态机制或 Functional Option。

## 构建与执行

`NewAgent` 创建 ToolsNode，从其现有 Registry 获取 ToolInfo，通过 WithTools 获取绑定后的模型，注册 Model 与 Tools 节点及前置状态处理器，连接 START → Model、Model → Tools / END、Tools → Model，并 Compile。`Generate` 调用编译后的 Runnable。

每次运行创建独立 reactState。Model PreHandler 追加当前输入（初始消息或工具结果），Tools PreHandler 追加 Assistant ToolCall。Branch 根据 ToolCalls 决定继续还是退出。最终 Assistant 消息直接返回。可选 MessageModifier 在历史消息副本上处理本轮模型输入，不写回历史；Message.Clone 对 Extra 中任意嵌套对象不保证深拷贝。

MaxStep 默认 20，计数的是实际执行节点而非模型轮数。已有 Graph 运行时 Option 约束不变。未实现端到端流式 ReAct。

## ToolsNode 最小改动

增加 Registry 字段和 ToolInfos 方法，复用构造时创建且 Executor 使用的同一个 Registry；不改变工具执行流程、配置、错误反馈或节点适配签名。继续接受 []tool.InvokableTool，不提前引入 StreamableTool、工具中间件、工具别名及动态工具列表等对齐机制。

## 验证

新增多轮工具调用、历史隔离、预算、未知工具错误反馈、MessageModifier、工具绑定、并发运行、非法配置及模型错误测试，以及 ToolInfos 元数据隔离测试。使用现有 MockModel，无须外部模型服务。

```bash
go test ./compose ./flow/agent/react -count=1
go test -race ./compose ./flow/agent/react -count=1
go test ./... -count=1
```

交付基线为根据课程参考实现重建的第 05 节，不是用户本地提交。Go 版本与测试实际结果见交付说明。

实际测试：本环境 Go 1.23.2 不满足 go.mod 的 Go 1.27.4 要求，`GOTOOLCHAIN=local go test ./compose ./flow/agent/react -count=1` 在工具链版本检查阶段退出，未进入编译及测试。源码已通过 gofmt，不能据此认定测试通过。
