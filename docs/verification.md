# S2 本地验证

本页随验证更新。固定提交见上级任务书交接表，证据目录保存命令输出，主机路径已简化。只覆盖手工消费者，生成结果和缺注册反例由 S3 独立记录。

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
