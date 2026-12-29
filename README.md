# controlplane

为本地 Go 控制面提供按需装配的三个包。模块路径为 `github.com/norastack/controlplane`，尚未发布。首轮验证的入口、限制和分工见[注册契约](docs/contract.md)、[基线](docs/baseline.md)及[验收记录](docs/verification.md)。

| 入口 | 接入要求 |
|---|---|
| manager.Run | 连接现有集群，提供客户端 Scheme、ctrl.Options 和具名 Controller |
| storage.Open | 提供 etcd 地址、根前缀、服务端 Scheme 和编解码器，按资源指定位置和版本 |
| apiserver.Run | 传入存储配置和显式 API Group，等待本机 HTTPS 就绪，从 OnReady 使用特权回环连接 |

## 本地复测

在仓库根执行。工具链选用 Go 1.27.1。运行样例需要 PATH 上的 etcd 3.6.11，测试自动选择本地端口，创建并清理临时数据目录。无需现有 kubeconfig，B3 只测单独构建和启动参数。Go 模块缓存需可写。每条命令单独执行。在共享主机上按现行资源约束使用独占守护器。脚本本身不重复获取宿主锁。

```sh
GOWORK=off go test -p=1 -count=1 ./storage
GOWORK=off go test -p=1 -count=1 ./apiserver
GOWORK=off go test -p=1 -count=1 ./manager
bash scripts/check.sh deps
bash scripts/check.sh manager
bash scripts/check.sh sample
```

`examples/` 是独立消费者模块。脚本只在临时目录中创建 go.work，use 两个本地模块。消费者没有临时 replace 或不可下载的框架版本。参考实现见 [sample](examples/sample/sample.go)，黑盒 [contract.Check](examples/contract/check.go) 只要求测试传入 Run，生成项目可直接复用。已有集群只接入 [manageronly](examples/manageronly/main.go)，其观察器需 ConfigMap 的 list/watch 权限。

样例默认在临时目录编译。需要复用编译产物时，可将 `SAMPLE_TEST_BINARY` 设为私有可写目录下的绝对文件路径。脚本每次调用 `go test -c` 检查构建标识，目标过期时重新编译并覆盖。每次检查都执行 TestSample 并新建隔离数据目录。

## 运行边界

- 本轮 API 仅绑定 127.0.0.1 随机端口。Kubernetes GenericAPIServer 启用内存证书与每次新建的 loopback bearer token。凭据仅供可信的本机组件使用。未提供对外监听、业务身份、租户权限、生产证书轮换和托管集群部署。
- 每组一个显式服务版本，业务方定义已注册的内部对象、版本对象、校验和写入准备函数。使用宽松的 OpenAPI 模型支持内部字段管理，未提供完整结构化 OpenAPI、跨版本转换或 apply 兼容保证。
- 存储默认 JSON，键为 `<Prefix>/<group>/<plural>/[namespace/]<name>`。可覆盖相对路径，接旧数据时务必核实每一段。后端使用上游 REST registry.Store，不启用服务端 watch cache，不主动压缩共享 etcd。独立调用方需先检查 Health，按顺序销毁各 REST 存储并关闭 Store。
- Manager 在注册前检查名称，默认不开指标服务。选主与缓存通过 ctrl.Options 传入。上游提前绑定的健康探针和 pprof 监听器在注册失败时无公开关闭入口，首轮拒绝这两个地址。自定义 Setup 只注册由 Manager 管理的运行单元。上游进程内维护 Controller 名称，重启验证使用新进程。
