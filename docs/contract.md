# C1 r1 · 接入契约

供 S3 设计与实现 I3、I4。模块 `github.com/norastack/controlplane`，包分别为 `/storage`、`/apiserver`、`/manager`。目标 Go 1.27.1，Kubernetes 公共模块 v0.37.0，controller-runtime v0.25.1。仅本地使用，独立消费者通过临时 go.work 的 use 接入。无产品、Invar、goutils 运行时要求。goutils v1.3.0 仍用原路径，可供应用自行选择，首轮框架通过 context、标准库错误、Kubernetes REST 与 controller-runtime 完成装配。

## 可达入口

参考消费者在独立模块 `examples/`，包 `example.com/controlplane/sample`。生成项目可自选模块与文件名。顶层 Run 必须从真实命令或 TestSample 可达。下例中的 `Group()`、`Controller()`、`AddToScheme` 属于应用。保留这两处显式变参注册，便于检查缺项。

```go
func Run(ctx context.Context, endpoint string, ready func(*rest.Config)) error {
    scheme := apiserver.NewScheme()
    AddToScheme(scheme)
    scheme.AddKnownTypes(schema.GroupVersion{Group: GV.Group, Version: runtime.APIVersionInternal},
        &Sample{}, &SampleList{})
    clients := runtime.NewScheme()
    AddToScheme(clients)
    return apiserver.Run(ctx, apiserver.Config{
        Storage: storage.Config{
            Endpoints: []string{endpoint}, Prefix: "/registry/s2",
            Scheme: scheme, Codecs: serializer.NewCodecFactory(scheme),
        },
        OnReady: func(ctx context.Context, cfg *rest.Config) error {
            if ready != nil { ready(cfg) }
            return manager.Run(ctx, cfg, ctrl.Options{Scheme: clients}, Controller())
        },
    }, Group())
}

var GV = schema.GroupVersion{Group: "sample.norastack.io", Version: "v1alpha1"}

func AddToScheme(s *runtime.Scheme) {
    s.AddKnownTypes(GV, &Sample{}, &SampleList{})
    metav1.AddToGroupVersion(s, GV)
}

func Group() apiserver.Group {
    return apiserver.Group{Version: GV, Resources: []apiserver.Resource{{
        Kind: "Sample", Plural: "samples", Singular: "sample",
        Prepare: prepare, PrepareStatus: prepareStatus, Validate: validate,
    }}}
}

func Controller() manager.Controller {
    return manager.Controller{Name: "sample", Setup: func(m ctrl.Manager) error {
        return ctrl.NewControllerManagedBy(m).For(&Sample{}).Complete(&Reconciler{Client: m.GetClient()})
    }}
}
```

`rest` 是 k8s.io/client-go/rest，`ctrl` 是 sigs.k8s.io/controller-runtime。其余 Kubernetes 类型来自 k8s.io/apimachinery/pkg。服务端和客户端各建 Scheme，只有服务端额外注册内部版本，首轮内部与外部类型相同。Sample 与 SampleList 实现 runtime.Object，深拷贝元数据和列表。不要用全局 Scheme。

## 公开签名与生命周期

- `storage.Open(storage.Config) (*storage.Store, error)`。必填 Endpoints []string（含协议、主机与端口），Prefix string（绝对路径），Scheme *runtime.Scheme，Codecs serializer.CodecFactory。可选 MediaType string（默认 JSON）和 Overrides map[schema.GroupResource]storage.Override。Override 可设置 Prefix string（相对资源路径）、Endpoints []string 和 Version string（存储外部版本）。Store 实现 generic.RESTOptionsGetter，提供 Health(context.Context) error、Close() error。apiserver.Run 内部负责 Open 与 Close，调用者无需重复创建。
- `apiserver.NewScheme() *runtime.Scheme` 预装发现与选项类型。`apiserver.Run(ctx context.Context, cfg apiserver.Config, groups ...apiserver.Group) error`。必填 Storage storage.Config 与至少一个组。Group 包含 Version schema.GroupVersion、Resources []apiserver.Resource。按显式资源提供 REST 存储。Resource 的 Kind、Plural、Singular 是必填 string，Namespaced bool 默认 false。可选 Prepare 和 PrepareStatus 签名均为 `func(obj, old runtime.Object)`，创建时 old 为 nil。提供 PrepareStatus 才安装 /status。Validate 为 `func(obj runtime.Object) field.ErrorList`，field 来自 util/validation/field。首轮以本机回环随机 HTTPS 端口、临时证书和授权客户端运行。可选 OnReady 为 `func(context.Context, *rest.Config) error`，只在 /readyz 成功后调用一次，阻塞到子组件退出，返回时一并停止 API。未传回调时运行至上下文取消。
- `manager.Run(ctx context.Context, cfg *rest.Config, opts ctrl.Options, controllers ...manager.Controller) error`。需有效连接、非空 Scheme 和至少一个注册。Controller 有 Name string 与 Setup func(ctrl.Manager) error。按传入顺序调用，重复名、空名、空 Setup、注册或启动失败均返回错误。指标默认关闭，选主、缓存、指标地址通过上游 Options 配置。Manager-only 直接调用此入口。
- 所有 Run 都为阻塞调用。正常运行期间取消上下文会停止并释放资源。启动前已取消返回 ctx.Err()。错误沿调用链传出。移除 Group() 会丢失发现、读写与状态子资源，移除 Controller() 将无法协调，二者都应在测试中失败。N1 可只删除变参并保留函数定义。

## 填写区与测试

集群作用域，路径 `/apis/sample.norastack.io/v1alpha1/samples`。spec.value 和 status.observedValue 均为 string。校验空值用 field.Required(field.NewPath("spec", "value"), ...) 返回 422。创建清空 status，主资源更新保留旧 status，状态更新只接受新 status，其余从旧对象恢复并保留请求的 resourceVersion。协调器 Get，忽略 NotFound，已相等则直接返回，否则 Status().Update 并返回错误供队列重试。禁止无条件写或删除后创建。

复用黑盒入口 `func TestSample(t *testing.T) { contract.Check(t, Run) }`，导入 `example.com/controlplane/contract`（examples 模块仅作测试依赖）。go.work use 框架根、examples 和生成模块，各模块无需 replace。安装 etcd 后从消费者运行 `go test -count=1 -v -timeout=120s -run '^TestSample$' ./...`。ready 在 Manager 启动前同步调用，传原始 cfg，供测试获取访问配置和观测冲突。测试负责启动、等待、重启和清理临时 etcd，不要求外部集群。实际实现和测试结果以 C4 指定版本为准。

## 修订

r1 首次确定 storage、apiserver-group、component-config、controller、e2e-spec 的调用与测试入口。未实测阶段以交接表状态为准。
