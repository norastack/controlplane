# C5 · Nora 局部试点建议

以 LiangNing7/nora 3a07335cdbb84088db1addd30ce9c9076b293df0 的 `ai.nora.io/v1alpha1`、`aiworkloads` 和 `aiworkloads/status` 为候选。另一个 Nora 工作树需单独确认。此建议没有修改产品。

1. 先在隔离副本中固定旧入口 `cmd/na-apiserver/main.go` 的 WithEtcdOptions 和 WithRESTStorageProviders，导出只用于演练的配置和备份。用旧客户端录制发现、权限拒绝与允许、列表和 watch、打印表、非法写入、状态、删除和重试。保存实际键、编码、UID、资源版本、终结器和状态变更次数。
2. 首先只换 RESTOptionsGetter。沿用 `internal/apiserver/registry/ai/rest/storage_ai.go` 对 aiworkloads 的 enablement 判断和其调用的 `ai/aiworkload/storage.NewStorage`。旧入口传入 /registry/nora.io，另需核实真实部署值、相对资源前缀、加密与版本。若旧相对前缀为 aiworkloads，必须显式覆盖，不能直接套用框架默认的 ai.nora.io/aiworkloads。只读比对旧对象后才在副本上试写。
3. 接下来评估 API 注册适配。旧 NewREST 依赖自定义 Matcher、GetAttrs、NameTriggerFunc、ResetFieldsStrategy、打印及状态策略。首轮的简化 Resource 不能完整替换，先增加保留原有 REST provider、授权和准入链的适配并复跑客户端行为。禁止用本机回环特权替代产品权限。
4. 最后对照 `cmd/na-controller-manager/app/controllermanager.go` 中 NewControllerDescriptors 和同目录 `core.go` 中 newAIWorkloadControllerDescriptor、addAIWorkloadController。保留原 enabled 判断、别名、选主、权限与队列。暂停旧写入者后再启动新注册，监控收敛、重试、冗余写入及删除后重建。

任一阶段出现旧客户端不可读、权限差异、持续写入或删除异常就停止新写入者。按阶段保留旧构造、旧配置和开关，确保没有两个 Controller 同时写。仅在旧版本已验证可读新数据时切回旧入口。路径、加密、序列化、存储版本或转换有变化时，先在隔离环境恢复备份并核对回放及增量写入。首版没有可供降级的历史框架，不能据同版重启推断数据兼容。试点需另行评审。
