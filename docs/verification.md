# S2 本地验证

固定提交和跨仓原件见上级任务书交接表，证据目录保存 S2 命令输出，主机路径已简化。S2 运行手工消费者并复核 S3 的对照结果。空目录生成和缺注册反例由 S3 独立执行和记录。

## 组合与复测

Go 1.27.1 linux/amd64，框架与 examples 模块都声明 Go 1.27.1。依赖仅选公开模块。根模块不使用 replace，手工样例依赖本地临时 go.work，脚本在空目录中 use 框架和 examples，结束后删除。无已发布框架可供 GOWORK=off 下载。上游 S1 G1 r1 采用原路径 goutils v1.3.0，已确认版本可解析，框架未使用该库。KAI 版本线仅按 [C0](baseline.md) 比对，未编译或运行。

共享主机保护条件与启动清理见 [C0](baseline.md)。每一项单独进入独占守护器。分包命令从根执行，受限运行省去 vet 和调试符号，未运行全量、race、跨平台、生产集群或外部故障注入。期望存储错误先于连接返回，错误注册不能启动 Controller，停止时无遗留监听器。B1、B2 的详细断言见 [黑盒测试](../examples/contract/check.go)。

## 失败及边界

- 预构建开始后收到新增资源约束，立即取消本会话的旧任务。默认 GOPATH 的下载与 sumdb 缓存不可写，改用私有目录。早期守护器限额检查发现 swap.max 为 max，已在启动实际命令前拦截。改用 0M 后实读为零。
- 存储首轮等共享锁超时，后续一次链接因内存压力取消。减去调试符号后通过。API、Manager 和样例的早期构建也遇到压力及持续换页，按进程组停止，区分未运行和断言失败。受限链接时保留已编译的包，等压力回落后再运行。
- API 和 Manager 使用可信进程内的特权连接。临时 etcd 只监听回环。未验证多租户隔离、生产鉴权、密钥轮换、共享 etcd、选主切换、watch cache、加密存储和结构化 apply。B3 仅说明对外部集群进行配置和构建的要求。

## 恢复条件

同版重启、同版重建、跨版读回和备份恢复分别判定。首版无历史发布，不能用本次活动为产品降级背书。变更根前缀、相对路径、作用域、编码版本、序列化器、转换函数或加密方式后，需要另做隔离恢复演练。停止新写入者后才可恢复旧入口。未证明可读时保留数据副本和旧配置，勿在原集群内尝试降级。具体候选与通过条件见 [Nora 试点建议](pilot.md)。

### r0 首次实际运行失败

[原始输出](evidence/sample-r0-failed.log)。源代码为 3b24b45118755e4bc892476be4905fef9d5b5cb1 加 go mod tidy。发现、写入、422、409 重试、重启读回和删除均已执行。父进程把自己发送的 SIGINT 导致的 etcd 退出当成异常，测试程序返回 1。另从 API 日志发现未生成 OpenAPI 名称的外部类型缺少 managedFields 的 GVK 映射。

修复将退出判据限定为已成功向该 etcd 发送中断且 WaitStatus 确认为该信号，保留对其他异常和应用非零退出的检查。按 Scheme 的定义名显式关联 GVK，补充创建后 managedFields 非空断言。未更改 C1 的业务填写或调用方接口。

## 手工消费者实测

C4 r1 为 `aeff7082708f053c68b897a39c86c79c2e796479`。r1.1 为 `4da26374cb77337ae3e613df23f42c7eeb8fb7c1`，只修正 manageronly/main.go 的 flag 注册，除 B3 外的程序、应用和测试源码完全相同。S3 对接用 r1.1。模块整理已在独立根模块通过，未带入任何产品 replace。

| 项目 | 断言与实际结果 | 证据 |
|---|---|---|
| C2 | PASS · 非法端点、编码和前缀返回错误，实例分别编码 v1、v2，坏连接健康检查超时，重复 Close 安全 | [存储分包](evidence/storage.log) |
| C3 | PASS · 空组、无效组、重复注册和缺类型均被拒绝。启动时中断健康探测，预先取消也能返回。两次 HTTPS 均在就绪后才接入，带令牌 200，未授权 401。停机后地址可重绑 | [启动分包](evidence/apiserver.log)、[真实运行](evidence/sample-r1.log) |
| C4 | PASS · 重复名和错误 Setup 被拒绝，已取消不执行 Setup，Manager 等待工作单元退出。该分包没有访问集群 | [Manager 分包](evidence/manager.log) |
| B1 | PASS · 仅发现指定的 samples 和 samples/status。非法创建与更新返回 422。创建返回 rv=2，清除伪造状态并保留 managedFields。非法更新后 rv=4 未变。重启 etcd、API、Manager 后原 UID 与 rv=9 未变，spec 和 status 仍为 beta | [构建](evidence/sample-r1-build.log)、[B1/B2](evidence/sample-r1.log) |
| B2 | PASS · alpha 与 beta 分别在 rv=4、6 收敛。对第一次状态写入先提交真实并发注解，控制器收到 409 后重试为 200。三次额外注解触发事件，状态 PUT 序列保持 409,200,200。删除后 1 秒内 10 次 404 | [B1/B2](evidence/sample-r1.log) |
| B3 | PASS · r1 依赖检查通过，运行 -h 发现上游与 main 在默认 FlagSet 重复登记 kubeconfig。r1.1 独立 FlagSet 后，构建、帮助、缺参数非零退出、依赖断言通过。无需私有 API 和存储。外部集群运行未测 | [r1 失败，已去掉本机路径](evidence/manageronly-r1-failed.log)、[r1.1 复测](evidence/manageronly.log) |

[实际模块选择](evidence/deps.log)与[测试程序的 go version -m 节选](evidence/sample-r1-modules.log)一致。Kubernetes api、apimachinery、apiserver、client-go 均为 v0.37.0，controller-runtime v0.25.1，以上声明 Go 1.26.0。etcd client v3.7.1 声明 Go 1.26，etcd 服务端为独立进程 3.6.11。应用与 Manager-only 的 go list -deps 不含三产品、Invar 或 k8s.io/kubernetes。上述 PASS 均为退出 0，注册、断连和参数反例由测试断言验证。

### 命令

按 README 的顺序逐项执行，分包从仓库根、样例编译在包含两模块的临时工作区执行。以下为守护器内实际命令的可移植写法，`$work` 是已创建的绝对路径临时目录，`$root` 是仓库根目录。每条测试和构建在共享主机上须先按运行环境分配资源，不并行。

```bash
export GOFLAGS='-p=1 -gcflags=k8s.io/...=-dwarf=false'
GOWORK=off go test -parallel=1 -count=1 -v -vet=off -ldflags="-s -w" -timeout=120s ./storage
GOWORK=off go test -parallel=1 -count=1 -v -vet=off -ldflags="-s -w" -timeout=120s ./apiserver
GOWORK=off go test -parallel=1 -count=1 -v -vet=off -ldflags="-s -w" -timeout=120s ./manager
bash scripts/check.sh deps
bash scripts/check.sh manager
(cd "$work" && GOWORK=off go work init "$root" "$root/examples")
GOWORK="$work/go.work" go test -c -vet=off -ldflags="-s -w" -o "$work/sample.test" ./examples/sample
"$work/sample.test" -test.count=1 -test.v -test.timeout=120s -test.run '^TestSample$'
```

## C5 本仓依赖方向与变更验证

S2 采用 S3 I1 r1 的规则，Invar 使用 S3 从 v0.1.0 标签 `11d6bd2677c16a53a07ba94bb3a3515ff7b3f53e` 构建的工具。以下命令从框架根执行，`$invar` 是该工具的绝对路径。共享主机上逐条放入独占守护器。使用和 B1 相同的 Go 编译选项，外层持锁，Invar 不重复申请。

```bash
export GOFLAGS='-p=1 -gcflags=k8s.io/...=-dwarf=false -vet=off'
"$invar" -C "$PWD" check --profile fast --scope full
"$invar" -C "$PWD" verify --profile task --base 7874677bf71037e4754ab765bfa03e255c896420
```

- [fast 全仓通过](evidence/invar-fast.log)，3 个单元，0 错误，0 警告。首次检查受[私有缓存符号链接](evidence/invar-fast-incomplete.log)影响。将缓存留在排除的 `_output`，移除链接，解决扫描问题。另用 go list -deps 检查两个消费者。包图检查无法证明 Run 调用时传入了注册参数。
- [task 首次超时](evidence/invar-task-timeout.log)。已触发 PUBLIC-CONSUMER，但链接时内存压力反复升高，超过 3 分钟期限，返回 INCOMPLETE。停止本批残留的 Go 和链接进程。改为先由 Go 判定目标是否需要更新，再直接运行编译出的测试程序。首次尝试复用旧目标时，[受控检查返回 FAIL](evidence/invar-task-deferred.log)，因为 Go 要求重新链接且本次主动禁用了高成本链接。两次均未运行黑盒。
- [task 复测通过](evidence/invar-task.log)，退出 0。与 C1 比对时，PUBLIC-CONSUMER 触发并通过，用时 6149 ms。S2 将 `SAMPLE_TEST_BINARY` 指向 C4 r1 的私有样例程序。仅在 go test -c 期间恢复原 GOPATH、GOCACHE、TMPDIR 路径，额外用本地 -toolexec 限制器拒绝实际编译和链接，保留工具版本查询。Go 按构建标识确认可复用，随后运行真实 TestSample。脚本还要求输出中出现该测试的 PASS，避免测试被跳过时误判。此项验证变更映射及行为，未重建程序。常规复测使用上面两条命令即可，默认随源码编译。

### 与 S3 生成样例对照

只读核对 S3 的 I3 填写差异和 N1 静态检查。生成入口以 Group() 和 SampleController() 作为显式变参，分别从 apiserver.Run、manager.Run 接入，测试直接调用 contract.Check(t, plane.Run)。四个填写位置分别提供期望和观测字段、空值校验、状态更新逻辑和 /registry/s2 前缀。生成样例额外跳过已标删除的对象，未改变本轮对无终结器对象的断言。两处缺注册均被静态检查检出。独立实测结果以 S3 的 I4 记录为准，索引见上级任务书。

S3 I4 r1 的生成工具为 `s3-local`，源码 `03757f625f1389c953a0cca4fa2774c71e7da621`，二进制 SHA-256 为 `0fb2bbfb1277ac1c1dc1d17b2320ae3fe58fc9399f2df1dcfb70e604246ad157`。使用 k8s/apiserver-group、controller 2.1.0 和 component-config、e2e-spec 1.1.0。生成模块 `example.org/generated` 声明 Go 1.27.1，在临时 go.work 中引用 C4 r1.1 与 examples。S3 的 B-ref、B 命令末行均为 PASS。S2 比对两个 graph 与本仓 deps 末 8 行，再从三个输出各取 11 条 B1/B2 记录，去掉测试文件行号和每次分配的 UID 后按顺序相同。每次重启前后分别校验本次的 UID。无需修改框架或重跑。

| S3 原始记录 | B1 读写和重启 | B2 冲突、稳定和删除 |
|---|---|---|
| r1-B/ref.raw，4.10 s | 通过。非法创建和更新 422，重启后 UID 不变，rv=9，期望和状态为 beta | 通过。状态 PUT 为 409,200,200，三次注解后无多写，删除后连续 10 次 404 |
| r1-B/generated.raw，4.44 s | 通过。两次非法写入 422，重启前后 UID 均为 `027fc6b1-e3ae-40fa-922b-98d908b31a3d`，rv=9，期望和状态为 beta | 通过。alpha、beta 分别收敛，状态 PUT 为 409,200,200，三次注解后无多写，删除后连续 10 次 404 |

## C5 恢复演练的实测范围

| 项目 | 本轮结果和证据 |
|---|---|
| 同版重启 | PASS。S2 [B1](evidence/sample-r1.log) 复用临时数据目录，重启 etcd 和应用，UID、版本、spec、status 一致。|
| 同版重建 | PASS，引用 S3 的 B-ref。S2 另起链接时遇持续压力，主动停测。S3 从上述 r1.1 导出框架与参考消费者，独立编译并运行通过，TestSample 用时 4.10 s。S2 只读核对原始记录，8 个模块选择和 11 条 B1、B2 事件均一致，忽略每次随机分配的 UID。S3 目录中重启前后的 UID 均为 `01fa5661-79f6-4cc7-a017-08cea7bd6f52`。仅证明同源码重建后行为可复现。|
| 配置恢复、程序降级 | NOT RUN。未更换实际部署配置，首版无历史程序可切回。|
| 跨版读回 | N/A。首版没有上一版可读取本版写入的数据，升级和回退兼容性均未验证。|
| 备份恢复 | NOT RUN。未导出和恢复 etcd 快照。试点前由产品维护者按 [回退条件](pilot.md) 在隔离环境单独演练。|
