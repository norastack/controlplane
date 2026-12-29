# C0 · 只读比对与抽取范围

按 Git 提交内容比对，未在产品中构建、切换分支或取工作区差异作为输入。GitHub 可见组织列表仅有 Invar、noraflow，仓库查询 404。本地新仓无前序版本和测试失败。以下均为 LiangNing7 名下产品。

| 参考提交、分支与初态 | Go 声明 / k8s.io 公共模块 / controller-runtime / goutils / etcd client | API 注册、前缀与控制器差异 |
|---|---|---|
| Nora 3a07335cdbb84088db1addd30ce9c9076b293df0 feat/lh-mobile-card-adaptation，有修改 | 1.27.1 / 0.37.0 / 0.25.1 / 1.3.0 / 3.7.1 | na-apiserver 注册 ai、agent、knowledge，/registry/nora.io。额外注册 AIWorkload |
| KAI e5662c7984b9b625bd47e5606e7195254dd8a8ef main，干净 | 1.26.3 / 0.36.1 / 0.24.1 / 1.1.5 / 3.6.8 | kai-apiserver 注册 base、harness、session、task，main 传 /registry/liangning7.cn，options 另有 /registry/kai.io，迁移前需读实际参数与键。描述符表仅两个共用项 |
| Nexorax cb1d214cd7c0d93eb88d3a3eb5349c190308c150 feature/gpu-v07-capability，有未追踪文件 | 1.27.1 / 0.37.0 / 0.25.1 / 1.2.0 / 3.7.1 | nx-apiserver 注册 ai、gpu、infrastructure，/registry/nexorax.io。额外注册 AIWorkload、Cluster、GpuInventory |

另一个 norastack/nora 工作树为 refactor/nora-platform-runtime-routing，3b359fa27d8d88f08161f7a74b8dc98779b0f03f，有修改，未混入上述比较。三仓根 LICENSE 均为 MIT，原作者 LiangNing7(凉柠)，Nora 与其余两仓署名邮箱不同。保留产品原文件和声明，框架按公开接口独立实现，未搬运产品源码。

## 共性与差异

在各仓以 git ls-tree -r HEAD pkg/apiserver/storage 和 git show HEAD:路径 复查。四个文件的 blob 在三仓逐一相同。

| 相对 pkg/apiserver/storage 的路径、blob | 直接依赖、状态和处理 |
|---|---|
| storage.go a8eea7588d7d54f1fab1c17e6f71f2d8c727a921 | generic、server、server/storage。原 GroupName 与 NewRESTStorage 传递 APIGroupInfo。首轮按传入的 Group 与资源策略构造 REST |
| default_storage_factory_builder.go 28f42cb810a933af5e0f4c01e9fc8aeed67484fe | runtime/schema、server/options、resourceconfig、storagebackend、legacyscheme 全局 Scheme/Codecs。旧全局映射 endpoints → services/endpoints、services → services/specs，events 的 watch cache 默认值 0。改为实例 Scheme、编码和显式覆盖 |
| options/etcd_client.go 8b36d5c8f24adabd7299c401c0e1611537baa2d2 | etcd client、namespace、TLS transport、gRPC 拦截、pflag、全局 viper、wait、klog、value、atomic。旧健康检查后台用 Background 与 MemberList。改为有界探测，生命周期由实例持有 |
| options/etcd_storage.go 1b004dd02973967daaf65500f0f8de087c3aaf2d | pflag、全局 viper、generic/registry、server/storage、healthz。旧默认 JSON、watch cache、GC，字符串覆盖。改为类型化配置与上游 RESTOptions，首轮直读存储 |

cmd/*-apiserver/main.go 传 WithEtcdOptions 与 WithRESTStorageProviders，app/server.go 直接用 genericoptions.NewEtcdOptions。不能从同名 options 文件推断它就是运行路径。cmd/*-controller-manager/app/controllermanager.go 使用 ctrl.NewManager 和 NewControllerDescriptors，三仓都有垃圾收集和命名空间清理。保留具名注册、启动、错误传播。资源权限、准入策略、队列、监听集合、选主参数和 DNS 留给应用。

三仓 go.mod 各有 32、31、32 条 replace，含 Kubernetes 分期模块、k8s.io/kubernetes 零版本映射至 v1.37.0 或 v1.36.1、OpenTelemetry 固定版本。未见本地路径替换。库消费者不会继承这些规则。首轮直接解析公开模块，避免把 Kubernetes 主仓的分期依赖传递给消费者。

按 git grep 'k8s.io/kubernetes/pkg/' HEAD -- '*.go' 分类，三仓均有 api/legacyscheme、apis/{core,coordination,flowcontrol} 及 install/validation、controller/garbagecollector、controlplane/controller/crdregistration、registry/{core,coordination,flowcontrol}、routes、util/flag。Nora 和 Nexorax 另有 printers，KAI 和 Nexorax 有 core/v1，Nexorax 另有 apps/v1、core/helper、kubelet 设备检查点。首轮仅用 apimachinery 的 Scheme 和 field、apiserver 的 generic 和 storagebackend、controller-runtime 的 Manager。内置资源、聚合、GC、设备细节和专用打印不移植。

## 环境

实际工具链 Go 1.27.1 linux/amd64，目标 apiserver 和 controller-runtime 均声明 Go 1.26.0。etcd 3.6.11 ec166e2，Go 1.25.9。全局 Invar 自报 v0.1.0 4ebd314，C5 改用 S3 按标签构建的稳定工具，详见[验证记录](verification.md)。未依赖 kube-apiserver 或 envtest 二进制。默认 GOPATH 下缓存及 sumdb 无写权限，切到会话私有 GOPATH、GOCACHE 和 TMPDIR，保留校验。goutils v1.3.0 可按原路径解析到 d43ea4f1e973cfd5f402807130ab230274acfaf4，未引入运行时依赖。

## 复测与诊断

- Linux 下先以 `go version`、`etcd --version` 检查 PATH。使用独立临时目录。以 `scripts/check.sh sample` 复测进程、证书与行为，详见 examples/contract。etcd 使用随机客户端和 peer 回环端口，清除继承的 ETCD_*，健康探测每 100 ms 重试，单请求 1 秒，25 秒未就绪即打印进程日志。
- API 使用 net.Listen 绑定 127.0.0.1:0，client-go 生成一次性自签证书，TLS 信任和回环令牌在进程内生成。框架先检查存储，随后限时 15 秒等 /readyz。测试用私有目录中的 0600 文件把授权配置交给同一测试的父进程，日志不输出凭据。进程退出先发中断，8 秒超时只清理测试自己的子进程。检查 API 地址能重新绑定，重启时复用同一 etcd 数据目录，结束由 testing 清理。
- 共享主机在每一批前检查 MemAvailable、vmstat 1 6 后五行和内存 PSI。可用不足 3 GiB、有持续换页或压力过大时延后。采用 go-test-guarded 或 go-tool-guarded 的默认共享锁，独占模式，30 秒等待，Go 并行度 1，GOMAXPROCS=2、GOMEMLIMIT=512MiB。实读 scope 的 memory.high、memory.max、memory.swap.max 分别为 805306368、1073741824、0。守护器的零交换参数需写 0M。运行中监测换页、内存和 PSI，停止仅限当前测试进程组。无全局环境或工具修改。
