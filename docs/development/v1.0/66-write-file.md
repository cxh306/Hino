# Commit 66 — WriteFile：新文件创建与不覆盖式原子发布

## 问题背景

ReadFile/SearchCode 定位源码，EditFile 修改已经存在的源码。新增模块、测试文件或配置模板需要新建文件。直接 `os.WriteFile` 会覆盖既有文件；先 Stat 再 Rename 仍有检查到提交之间的竞争窗口；直接 O_EXCL 创建最终文件虽禁止覆盖，却可能暴露尚未写完的文件。目标是：完整内容准备完毕后才发布，并由文件系统保证不替换既有目录项。

## 基准与范围

上一节 Commit 65（原 Tree `09e74d2371bc63c406b22b177092e463ec29bc7a`）的 `TestWorkspaceEditFile/binary` 使用了相同的 old/new 文本，提前命中 ErrEditNoChange。修正 `{"binary", "x", ErrInvalidText}` 为 `{"binary", "y", ErrInvalidText}` 并 amend Commit 65 后，本节实际基准 Tree 为 `2fd65786d8110bbf447a64b876d5fc5765ed3ecf`（本地重建 Commit `ef0c769065c347c89e8b928bd9572c6df6c435e7`，用户 SHA 可以不同）。

本节只创建新文件，父目录必须存在，不自动创建目录。这样不会发生创建了目录但文件创建失败的部分业务副作用。支持空文件、精确 UTF-8 字节内容（含 CRLF）、64 KiB 内容上限、0600 文件权限。拒绝绝对路径、原始 `..` 分量、`.git` 路径、父目录符号链接、任何已存在的目标（含悬空符号链接、目录）。不引入 RunCommand、DAG 或新的 Agent Loop。

## 设计与实现

- `workspace_write_path.go`：共享写路径校验、WriteFile 文本限制。
- `staged_file.go`：从 EditFile 提取同目录临时文件准备：随机名称、O_EXCL、写入并检查短写、设置权限、Sync、Close；调用者在成功后接管清理。窄接口在生产由 `*os.Root` 实现，在独立测试中由可信临时目录上的 os API 适配器实现。
- `workspace_edit.go`：复用临时文件准备逻辑，保留现有内容冲突检查及 Rename 提交语义。
- `workspace_write.go`：复用 Workspace 的根目录约束及写入 Mutex，打开可信父目录的 Root，使用 `Lstat` 快速拒绝既有目标，再用 `publishNewFile` 提交。`Link` 的排他创建语义而非 Lstat 保证不覆盖；不支持硬链接的文件系统直接失败，不降级到 Rename。
- `write_file.go`：复用 GenericTool、SchemaRegistry、CapabilityWrite、Executor 和 ErrToolNotApplied；仅对可以证明目标未创建的固定业务错误声明未提交，其他 I/O 错误仍按既有保守语义处理。
- CLI 在 Workspace 模式中注册 write_file，System Prompt 明确只有用户授权创建时使用，冲突不等于授权改写既有文件。只读模式仍仅暴露 read_file/search_code。

```mermaid
flowchart TD
    A[校验内容及路径] --> B[获取 Workspace 写锁]
    B --> C[打开受限父目录]
    C --> D{目标已存在?}
    D -->|是| E[ErrWriteExists]
    D -->|否| F[创建独占临时文件]
    F --> G[写入完整内容 / Sync / Close]
    G --> H[Link 临时文件到最终名称]
    H -->|成功| I[删除临时名称 / 返回 Created]
    H -->|目标冲突| E
    H -->|其他 I/O 错误| J[保守错误处理]
```

接口：`Workspace.WriteFile(ctx, path, content) (WriteFileOutput, error)`。工具输入 `path`、`content` 均必填（content 可以为空）；输出 `path`、`bytes_written`（字节而非字符）、`created`。原始写入内容不会再次完整进入工具结果；模型按需 ReadFile 验证。写入使用共享 writeMu，不能提供跨 Workspace/进程的 EditFile 一致性，但 Link 在正常支持该语义的本地文件系统上可保证目标名排他创建，即使多个创建者不共享锁。

## 真实测试

环境 Go 1.23.2，项目要求 1.27.4。实际执行：

```bash
GOTOOLCHAIN=local GO111MODULE=off go test -race -v \
  components/tool/builtin/staged_file.go \
  components/tool/builtin/workspace_write_path.go \
  components/tool/builtin/filesystem_errors.go \
  components/tool/builtin/staged_file_test.go
```

6 个顶层测试全部 PASS（其中包含 6 个内容子测试），实际输出 `ok command-line-arguments 1.033s`。实际测试本地文件系统的 Link：16 个并发竞争同一目标，只有一个成功、其余 ErrWriteExists；已有普通文件、目录、悬空符号链接不被覆盖；模拟发布失败和取消时清理临时文件；校验空文件、UTF-8、大小及路径规则，验证 EditFile 共用 staging 保留权限位。Race Detector 通过。注意这组测试使用测试专用 os API 适配器，不验证 os.Root 安全边界。

`go test ./...` 已实际尝试，退出码 1：下载 Go 1.27.4 工具链时 DNS connection refused，未进入编译。Workspace/Executor/CLI mock 模型测试已编写但未执行；请在匹配工具链运行：

```bash
go test ./components/tool/builtin ./components/tool ./internal/cli
go test ./...
go test -race ./...
go vet ./...
go build -o bin/hino ./cmd/hino
```

体验时仅在独立临时工作区使用 auto，避免误改实际仓库：

```bash
workspace=$(mktemp -d)
./bin/hino run --provider ollama --model qwen3:8b \
  --workspace "$workspace" --permission-mode auto --timeout 10m \
  '创建 hello.go，包含 package demo 和一个返回 hello 的函数，重新读取验证。'
cat "$workspace/hello.go"
```

## 设计边界

- 只支持已存在的父目录，不支持 MkdirAll、批量创建、多文件事务。以后如有实际需求再引入显式创建目录工具和对应权限/部分成功语义。
- 文件系统必须支持同目录硬链接与排他目标名语义；不支持时明确失败。临时文件和目标是同一个 inode，删除临时名称不删除目标。文件 Sync 不代表断电后的目录项持久化，未 fsync 父目录。清理错误采用 best effort，异常终止可能残留隐藏临时文件。
- os.Root 不是完整 OS sandbox；根目录及其父目录须可信。符号链接检查无法抵御恶意并发目录替换；不提供共享不可信工作区的强隔离。WriteFile 的不覆盖保证依赖文件系统正常的 Link 语义。
- 权限审批仍由现有模式策略负责；保留完整参数预览长度限制，审批拒绝不应通过切换工具绕过。`auto` 仅建议在测试工作区明确启用。无需修改 Runtime、Runnable、DAG。
- 工具成功表示创建操作完成，不表示代码编译正确或用户目标达成；结果验证留给 Coding Agent Runtime / Evaluation。上节审批拒绝的具体根因未验证，不修改现有权限策略。

## 知识总结

新增文件与编辑文件虽然共享写入准备逻辑，但提交语义不同：EditFile 需要替换已有文件，WriteFile 必须永不覆盖。将完整内容先暂存，再借助文件系统原子发布，比单独使用 Stat 或进程内锁更可靠。

学习感悟：工具的安全性来自明确的状态转换和提交点。避免覆盖必须由文件系统保证，而不是依赖模型承诺；只有出现真实复用需求时才提取公共抽象。
