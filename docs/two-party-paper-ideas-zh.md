# OpenPCC 融合 2PC 的论文创新点草案

日期：2026-06-27

## 一句话定位

把 OpenPCC 从“单个远程证明计算节点上的隐私推理”推进为“由两个远程证明节点共同执行的、可审计 2PC 推理系统”。论文不应声称发明了全新的 Transformer 2PC 基础协议，而应主打 **attestation-bound 2PC inference system**：每个 2PC session 都能绑定节点身份、证明结果、模型标签、协议端点和实验指标。

## 和已有工作的关系

近期相关系统已经把 Transformer 2PC/MPC 算子优化推进得很远：

1. Nimbus 面向 Transformer 两方安全推理，重点优化 linear layer 和 GELU/Softmax 近似，并报告 BERT end-to-end 加速。
   参考：https://proceedings.neurips.cc/paper_files/paper/2024/file/264a9b3ce46abdf572dcfe0401141989-Paper-Conference.pdf

2. BumbleBee 是两方 private transformer inference 系统，一方持有 private input，另一方持有 model，重点降低通信成本。
   参考：https://www.ndss-symposium.org/ndss-paper/bumblebee-secure-two-party-inference-framework-for-large-transformers/

3. SIGMA 使用 Function Secret Sharing 做 secure GPT inference，强调通过 preprocessing 降低在线开销。
   参考：https://petsymposium.org/popets/2024/popets-2024-0107.php

4. PUMA 面向大模型 MPC 推理，报告 LLaMA-7B 单 token 级别实验，但其系统角色包含三个 non-colluding computing parties，不是严格的 OpenPCC 双节点路线。
   参考：https://arxiv.org/abs/2307.12533

因此，OpenPCC 的论文切入点更适合是系统融合和可信部署，而不是单独声称某个 Softmax 或 MatMul 协议超过这些工作。

## 适合主打的创新点

### 1. Attestation-bound 2PC session

现有 2PC 推理论文通常默认两方身份、软件栈和通信端点已经可信或由实验环境固定。OpenPCC 可以把 session 建立过程做成可验证对象：

1. Router 返回两个 matching compute manifests。
2. Coordinator 对两个 manifest 分别做 remote attestation。
3. Attestation result 绑定 node id、tags、HPKE public key、model identity 和 `_2pc` endpoint。
4. Coordinator 只有在两个证明结果都通过后才创建 session。
5. Session transcript 记录 session id、节点 manifest hash、operation、tensor shape、协议版本和 metrics hash。

可写贡献：

```text
We introduce attestation-bound 2PC sessions, a deployment mechanism that cryptographically binds each MPC participant, software evidence, model tag, protocol endpoint, and session transcript before private inference begins.
```

当前代码进展：

1. 已有 `cmd/two-party-coordinator` 查询两个 manifest 并做 remote attestation。
2. 已有节点侧 `_2pc` session API，先支持 `identity` 标量 share。
3. 已有第一版 `_2pc` endpoint 绑定：节点以 `twopc-endpoint=<url>` tag 注册，manifest 恢复出 `TwoPartyEndpoint`，coordinator 优先使用 manifest-bound endpoint，remote attestation result 的 signed tags 也包含该 endpoint。
4. 已有阶段 2 share computation runtime：`public_linear` 在两个节点上分别执行 secret-shared vector 乘 public weight matrix，coordinator 重构并校验 plaintext baseline。
5. 已有 fixed-point encode/decode、debug truncation、overflow/random public matmul tests 和 fixed-point error reporting。
6. 后续要把 `_2pc` endpoint 从 tag 承载升级为 proto manifest 专用字段，让结构更干净。

### 2. 从单节点 TEE 推理到双节点 share-state 推理的渐进式架构

OpenPCC 原有优势是 OHTTP + Router + attested compute node。2PC 融合后可以形成三层隐私边界：

1. OHTTP 降低请求关联性。
2. Remote attestation 确认节点运行的软件和密钥材料。
3. 2PC secret sharing 防止单个 compute node 看到完整 prompt、hidden state、KV cache、logits 或输出中间态。

可写贡献：

```text
We show how an OpenAI-compatible confidential inference stack can be upgraded from single-node TEE protection to two-node secret-shared execution without replacing the routing, attestation, and client API layers.
```

这个创新点偏系统工程，但很贴合 OpenPCC。

### 3. Public-weight, input/state-private 的可落地威胁模型

第一篇论文不要试图一次保护模型权重、输入、状态和输出。建议 v1 明确：

1. 模型权重 public。
2. 用户输入、hidden state、KV cache、logits 中间态 secret-shared。
3. 两个节点 semi-honest 且不串通。
4. Coordinator 只在最终输出阶段重构必要结果。
5. 远程证明负责确认节点运行的是认可协议实现。

可写贡献：

```text
We define and implement a public-weight, input/state-private threat model for attested two-party LLM inference, separating deployable confidentiality guarantees from stronger but currently impractical malicious/private-model goals.
```

这能让实验路线更可执行，也能避免论文被审稿人抓“安全目标过宽但实现不足”。

### 4. Attested preprocessing for multiplication triples

当阶段进入 secret-secret multiplication 后，Beaver triples 的生成和分发会变成系统瓶颈。OpenPCC 可以探索：

1. Coordinator 生成 debug triples，用于早期正确性验证。
2. 两个 attested nodes 使用经过证明的 preprocessing worker 生成 triples。
3. Triple metadata 进入 session transcript。
4. 记录 online/offline 分离的 latency 和通信量。

可写贡献：

```text
We separate attested preprocessing from online inference and expose triple provenance in the session transcript, making MPC preprocessing auditable in a confidential-computing deployment.
```

注意：这条要等 multiplication runtime 做出来以后再作为主贡献；现在只能写成路线或 future work。

### 5. 可复现实验闭环，而不是只给协议公式

OpenPCC 可以把实验做成工程上可复现的端到端链路：

1. 两个节点启动、注册、证明。
2. Coordinator 建立 `_2pc` session。
3. share arithmetic / public matmul / toy MLP / toy attention 分阶段跑通。
4. 每阶段都有 plaintext baseline。
5. 输出 correctness error、latency、通信量、attestation overhead、session setup overhead。

可写贡献：

```text
We provide an executable end-to-end evaluation harness that decomposes confidential LLM inference overhead into attestation setup, session establishment, arithmetic runtime, and transformer-layer protocol costs.
```

这对系统论文很有价值，因为很多 MPC paper 只关注协议 microbenchmark，而 OpenPCC 可以展示部署闭环。

## 建议论文主线

推荐标题方向：

```text
Attestation-Bound Two-Party Inference for OpenAI-Compatible Confidential LLM Services
```

推荐摘要主张：

1. 单节点 TEE 推理仍要求单个 compute node 看到完整明文。
2. 纯 MPC Transformer 系统很强，但通常没有解决云上节点发现、远程证明、模型/端点绑定和 OpenAI-compatible 部署问题。
3. OpenPCC-2PC 把 attestation-bound session 和 secret-shared tensor runtime 接到现有隐私推理控制面。
4. 系统以 public-weight, input/state-private 为第一版威胁模型。
5. 实验展示从 identity share、public matmul、MLP block 到 toy attention 的端到端正确性和 overhead 分解。

## 最小可投稿版本

第一版可投稿系统原型至少应完成：

1. 两个真实或本地可替代的 attested compute nodes。
2. `_2pc` session API：create/input-share/run/output-share。
3. Attestation result 和 `_2pc` endpoint 的绑定。
4. `Z/2^64Z` 或可配置 ring 上的 share add/sub/public scalar/public matmul。
5. 一个 public-weight linear layer demo。
6. 一个 toy MLP block demo，允许标注 debug multiplication。
7. benchmark report：setup latency、per-operation latency、communication bytes、accuracy/error。

## 近期实现优先级

1. 补齐节点侧 `_2pc` session API。已完成第一版 `identity` handler。
2. 把 `_2pc` endpoint 加入 node manifest 或 signed attestation result。已完成第一版 tag-based binding。
3. 新增 `internal/twopc` 或 `twopc` 包，实现 ring share arithmetic。已完成第一版 `twopc` 包，包含 add/sub/public scalar/public matmul。
4. coordinator 支持 `identity` 之外的 `public_linear` operation。已完成。
5. 写 plaintext baseline 和 correctness tests。已完成 public matmul baseline、handler-level public_linear、random share-linearity、overflow、fixed-point roundtrip 和 debug truncation 测试。
