# 控制面导出规范

[清单](../invar/manifest.yaml) 的四个包可以分别选用。当前只承诺本地源码、单入口单组单版本、集群级资源和标量观察型 Controller。保持模块 `github.com/norastack/controlplane`，不依赖生成工具或应用框架。公开签名和关闭责任见 [contract.md](contract.md)，参考实现位于独立的 `example.com/controlplane` 模块。

| 顺序和 ID | 生成的文件及注册 | 使用方需要给出的事实 |
| --- | --- | --- |
| 1. controlplane/apiserver-group | group.go 的 known-types、resources，按 Kind 生成 types 和 resource 文件 | entry、group、domain、version、kind。先 bootstrap-group，再 add-kind。检查复数、作用域、深拷贝、校验和状态隔离 |
| 2. controlplane/component-config | config.go 的 StorageConfig 和 ManagerOptions | 同一 entry 和 group，确定部署端点、持久前缀及默认配置 |
| 3. controlplane/controller | run.go 的 api-groups、controllers 和每个 Kind 的 controller 文件 | 已有配置与资源类型。填写状态映射、幂等更新、冲突重试和删除处理 |
| 4. controlplane/e2e-spec | registration_test.go 检查变参实参，e2e_test.go 调用独立行为契约 | 必须指定 contractPath。Sample 才用 example.com/controlplane/contract，其他项目自行提供兼容的 Check |

同一入口只装配一套 Run。新增 Kind 时复用组、版本与域名。使用新目录接入另一组。[注册指南](../invar/conventions/playbooks/registration.md) 对应两套 Scheme。服务端注册内部类型，客户端只需外部类型。API 就绪后由 OnReady 调用 manager.Run，错误和取消沿调用链返回，API 负责关闭存储。单独接入已有集群请用 [manageronly](../examples/manageronly/main.go)，不需要私有服务端和存储。

## 本轮验证

- 参考代码 `6e7e0dfd8354f70baeb27e127e332353e98ab01b`。导出与样例 `be8d524bff14f7855631864e9bf78ad374d757c0`。规范摘要 `e381e43505f17551ea402222ab55a20b4f2741a8020efbad5de47241bf51ffcc`。候选引擎 `e0eb332bc9e3484a16db9671be4330ba4d5a8dcc`。从 Invar 根目录按 docs/providers/README.md 的 plane 和 run-plane 分步复测。真实测试用临时 go.work、专用证书、回环端口和一次性 etcd 数据目录。
- [业务补丁](../examples/sample/invar-fill.patch) 只改配置前缀、类型字段、校验、协调逻辑。参考与生成消费者均在 HTTPS 上观察到非法写入 422、真实状态冲突 409 后 200、收敛至 beta、连续三次元数据更新无额外状态写入。同版重启后 UID 不变且资源版本为 9，删除后连续十次 404，停止后可重新绑定端口。
- 独立 Manager 构建通过。缺 kubeconfig 和不存在的路径都失败，依赖图没有私有 apiserver 或 storage。未接外部集群。缺组和缺 Controller 的负例在保留导入和可编译性的情况下由静态测试与真实启动分别识别。修复后复跑 TestSample。组合重放保留填写区，第二种资源只有一份注册。缺失或重复标记、歧义入口、错误组均在落盘前拒绝。
- Go 1.27.1，Kubernetes v0.37.0，controller-runtime v0.25.1，etcd 客户端 v3.7.1。混合消费者同时引入原路径 goutils v1.3.0，保持上述版本。TestSample 的子进程通过同一个应用入口传递上下文和就绪回调，收敛与退出均通过。没有修改框架的 go.mod。

暂不承诺多版本转换、已有集群授权、跨版本读回或备份恢复。后续按 [只读试点清单](pilot.md) 核实实际组、域名、前缀、编码、权限、状态所有权和停机责任。旧 k8s 变体保留供过渡使用。
