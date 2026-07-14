# OpenPCC 下午演示速查

## 30 秒定位

OpenPCC 是一个可审计的隐私 AI 推理框架。客户端按 OpenAI API 形态发请求，但请求会经过本地 OpenPCC 控制面、OHTTP 网关、路由器和经过证明的计算节点；目标是让用户提示词、输出和日志不直接暴露给基础设施服务方。

本仓库适合现场演示三件事：

1. 本地内存版 OpenPCC 服务栈可以跑通一次聊天推理请求。
2. 客户端会按节点 tag 发现计算节点，并走 OHTTP/路由/证明相关路径。
3. 两节点方向已有脚本和边界定义，但“真正两方 LLM 推理”仍是后续 MPC 协议层工作。

## 现场演示优先级

### 统一清场

不同 demo 脚本会启动不同组合的 OpenPCC 控制面、真实 `router_com` 和 `compute_boot`。开始新任务前建议先看状态并清场：

```bash
./scripts/cleanup-openpcc-demo.sh status
./scripts/cleanup-openpcc-demo.sh all
```

默认清场会停止 OpenPCC 本地控制面和 demo compute 节点，但不会停止 `llama-server` / Qwen。需要完整重启模型服务时再显式设置：

```bash
OPENPCC_CLEANUP_QWEN=1 ./scripts/cleanup-openpcc-demo.sh all
```

### A. 稳妥主线：本地隐私推理闭环

先确认 Go 可用：

```bash
go version
```

如果宿主机没有 Go，需要先配置 Go 工具链。当前 `go.mod` 写的是 `go 1.25.4`，更新版本的 Go 通常也可以编译本模块。

启动本地控制面：

```bash
./scripts/start-mem-services.sh stop
./scripts/start-mem-services.sh start
./scripts/start-mem-services.sh status
```

默认端口：

```text
3000 mem-auth
3100 ohttp-relay
3200 mem-gateway
3300 mem-attestation
3500 mem-bank
3501 mem-credithole
3600 mem-router
```

启动真实两节点并验证：

```bash
export CONFIDENTCOMPUTE_HOME=$HOME/confidentcompute
./scripts/demo-two-attested-nodes.sh prepare
./scripts/demo-two-attested-nodes.sh verify
```

发起一次测试请求：

```bash
go run ./cmd/test-client "用三句话解释 OpenPCC 的隐私推理链路"
```

可看的日志：

```bash
tail -80 /tmp/openpcc-auth.log
tail -80 /tmp/openpcc-gateway.log
tail -80 /tmp/openpcc-router.log
tail -80 /tmp/openpcc-attestation.log
tail -80 /tmp/openpcc-two-attested/router_com.party-a.log
tail -80 /tmp/openpcc-two-attested/router_com.party-b.log
```

### B. 进展展示：两个真实节点的秘密分享 demo

这个 demo 先证明“数值 secret 被拆成两个 share，分别存到两个真实 attested ConfidentCompute 节点，再重构”。它不是两方 LLM 推理。

```bash
./scripts/demo-two-real-secret-sharing.sh stop
./scripts/demo-two-real-secret-sharing.sh demo 12345 afternoon-demo
```

讲解时建议用这句话：

```text
这里演示的是两个真实 attested 节点上的 secret sharing 最小可执行骨架；LLM 的两方推理需要在 transformer 算子层实现 MPC，目前没有把它包装成已完成能力。
```

如果要展示“share 上的真实计算”而不只是存储，可以跑 public linear demo：

```bash
./scripts/demo-two-real-secret-sharing.sh public-linear afternoon-linear
```

它会把默认向量 `[17,19]` 拆成两个 `Z/2^64Z` share，两个节点分别计算同一个 public weight matrix，coordinator 重构结果并对齐 plaintext baseline。这仍然不是 LLM 推理，但已经从“共同存储 share”推进到“共同执行 public-weight 线性层”。

### C. 真实节点路线：两个 attested ConfidentCompute 节点

这个路径依赖另一个仓库、模型服务和可能的 sudo 权限，适合作为提前录屏或本机已准备好时的增强演示。

```bash
export CONFIDENTCOMPUTE_HOME=$HOME/confidentcompute
./scripts/demo-two-attested-nodes.sh prepare
./scripts/demo-two-attested-nodes.sh verify
./scripts/demo-two-attested-nodes.sh logs
```

它要证明的是：两个真实 ConfidentCompute 节点都能生成证据、注册到 OpenPCC Router，并通过远程证明筛选。

## 建议汇报结构

1. 痛点：普通 AI 推理链路里，服务端可能看到 prompt、response、日志和请求关联信息。
2. 目标：把“能用 AI”和“服务方可见用户数据”解耦。
3. 架构：Client -> OHTTP Relay -> Gateway -> Router -> Attested Compute Node。
4. 关键机制：
   - OHTTP 负责降低请求关联性。
   - 远程证明负责确认计算节点运行的是被认可的软件和环境。
   - 透明度/身份策略负责把软件产物、签名和可验证身份连起来。
   - tag 路由负责按模型或能力选择节点。
5. 现场 demo：启动本地栈，发一个 OpenAI API 形态的请求，展示客户端和各服务日志。
6. 当前边界：两节点路线使用 companion `confidentcompute` 仓库中的真实 SEV-SNP/TPM 节点；两方 LLM 推理还缺 MPC transformer 协议层。
7. 下一步：双节点 attestation harness、两方 coordinator、加密通道、share 协议、MPC 算子实现。

## 现场兜底

如果本机没有 Go 或网络/模型服务临时不稳：

1. 先展示 README 的本地启动命令和脚本结构。
2. 展示 `cmd/test-client/main.go` 中的请求构造、tag、OHTTP/Router 切换和 attestation 配置。
3. 展示 `docs/two-party-inference.md`，强调边界清楚。
4. 展示 `scripts/demo-two-real-secret-sharing.sh` 输出样例或代码，作为真实两节点编排雏形。

当前这台环境里，宿主机 shell 未找到 `go`。下午正式演示前请先在演示环境跑：

```bash
go version
./scripts/start-mem-services.sh status
```
