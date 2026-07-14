# OpenPCC 两方 LLM 推理路线图

本文档描述从当前“两节点共同存储 secret share”推进到“两节点共同完成 LLM 推理”的分阶段路线。核心原则是每一步都要有可运行产物，先把 OpenPCC 自己的两节点 secret-shared 计算闭环跑通，再逐步吸收 Nimbus、BumbleBee、SIGMA、PUMA 等系统里的优化协议。

## 当前位置

目前已经完成的是：

1. 两个节点可以分别持有 additive secret share。
2. 外部 coordinator 或 demo 脚本可以收集两个 share 并重构原始值。
3. OpenPCC 已经具备多节点发现、tag 路由、remote attestation 相关基础设施。

但这还不是两方 LLM 推理。原因是：把 prompt、token 或数值拆成 share 以后，普通模型服务无法直接对单个 share 做有效推理。真正的两方推理需要在 secret-shared tensor 上实现 transformer 算子。

## 总目标

最终目标是：

1. 两个通过 attestation 的 compute nodes 共同参与推理。
2. 单个节点看不到完整 prompt、hidden state、KV cache、logits 或 response。
3. coordinator 只在最终阶段重构必要输出。
4. 推理过程从单节点 proxy 模式升级为专门的 two-party protocol。

这条路线不是直接从 toy secret sharing 跳到 8B 模型，而是先完成 secret-shared computation，再逐层扩展到 transformer block、token generation、小模型，最后再挑战 8B。

## v1 威胁模型

第一版建议采用较保守、可落地的威胁模型：

1. 两个 compute nodes 都必须通过 remote attestation。
2. 两个节点假设 semi-honest，不主动偏离协议，并且不串通。
3. 模型权重先视为 public，两个节点都加载同一份模型。
4. 用户输入、hidden state、KV cache、logits 和输出中间态用 additive secret sharing。
5. coordinator 可以在最终阶段重构输出。
6. 暂时不保护模型权重。
7. 暂时不做 malicious security。
8. 暂时不追求生产可用性能。

这个边界能把问题从“完整私有模型 2PC”降维成“public-weight、input/state-private 的两方计算”。它更贴合当前 OpenPCC + ConfidentCompute 架构，也更适合作为第一版可执行目标。

## 非目标

第一阶段不要承诺以下能力：

1. 直接支持 8B 生产性能。
2. 单个节点恶意篡改协议仍能被完整防护。
3. 模型权重对两个 compute nodes 都保密。
4. 完整复现任意一篇最新论文的所有优化。
5. 在没有 MPC transformer 算子之前称为“两方 LLM 推理”。

## 阶段 1：Two-Party Coordinator

目标是把当前脚本式 demo 升级成正式 session 协议。

建议新增入口：

```text
cmd/two-party-coordinator
```

coordinator 职责：

1. 查询 router 的 `/compute-manifests`。
2. 按 tag 选择两个候选节点。
3. 对两个节点分别执行 remote attestation。
4. 建立两个独立加密通道。
5. 创建 `session_id`。
6. 将 input share A 发送给 node A，将 input share B 发送给 node B。
7. 触发两节点执行同一 session 的计算。
8. 收集 output share。
9. 重构并打印最终结果。

节点侧建议新增实验接口：

```text
POST /_2pc/sessions
POST /_2pc/sessions/{id}/input-share
POST /_2pc/sessions/{id}/run
GET  /_2pc/sessions/{id}/output-share
```

第一版计算内容可以非常简单，例如标量加法、向量加法或已有 secret sharing demo 的结构化版本。

验收标准：

1. coordinator 能确认至少两个通过 attestation 的节点。
2. 每个节点只收到自己的 share。
3. 两个节点分别输出 result share。
4. coordinator 重构结果等于 plaintext baseline。
5. 日志能清楚展示 session 生命周期。

当前阶段 1 的本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh coordinator 12345 phase1-demo
```

该命令默认会准备两个真实 ConfidentCompute 节点：启动 OpenPCC 本地控制面但跳过 fake `mem-compute`，启动两个真实 `router_com + compute_boot` 节点，等待 router 能查询到两个 matching manifests，并通过 remote attestation。随后它会调用 `cmd/two-party-coordinator` 创建 `_2pc` session，并完成 `identity` 标量 share 计算。`identity` 只是第一版占位计算，目的是固化 create/input/run/output 的 session 协议；后续 public matmul、MLP 和 attention 会复用这条协议骨架。

如果确认要复用已有服务，可以显式关闭 clean start：

```bash
OPENPCC_SKIP_TWO_NODE_PREPARE=1 ./scripts/demo-two-real-secret-sharing.sh coordinator 12345 phase1-demo
```

停止真实两节点 demo：

```bash
./scripts/demo-two-real-secret-sharing.sh stop
```

当前实现已经通过 manifest tag 暴露第一版 `_2pc` endpoint：节点注册时加入 `twopc-endpoint=<url>`，router 查询 manifest 时恢复为 `TwoPartyEndpoint`，coordinator 优先使用 manifest-bound endpoint。`-node-a-url` / `-node-b-url` 只作为旧节点的 fallback。

后续仍建议把 two-party endpoint 升级为 proto manifest 的专用字段，避免长期依赖 tag 承载结构化元数据；但当前 tag 方案已经能让 endpoint 进入 manifest hash 和 remote attestation result 的 signed tags。

阶段 1 之后，coordinator 还支持第一版 share computation demo：

```bash
./scripts/demo-two-real-secret-sharing.sh public-linear phase2-linear-demo
```

该命令使用默认向量 `[17,19]` 和 public weights `[[2,3,5],[7,11,13]]`，把输入向量 secret-share 给两个节点，两个节点分别在 `Z/2^64Z` 上运行 `public_linear`，coordinator 重构输出并和 plaintext public matmul baseline 对齐。可以通过环境变量覆盖输入：

```bash
OPENPCC_TWO_PARTY_VECTOR=1,2,3 \
OPENPCC_TWO_PARTY_WEIGHTS='[[1,0],[0,1],[1,1]]' \
./scripts/demo-two-real-secret-sharing.sh public-linear custom-linear
```

fixed-point public linear 也可以通过同一入口验证。该模式会把输入和 public weights 按 `2^scale_bits` 编码，节点计算后由 coordinator 执行明确标注为不安全的 debug truncation，并输出 decoded result、plaintext baseline 和 max abs error：

```bash
OPENPCC_FIXED_SCALE_BITS=8 \
OPENPCC_TWO_PARTY_VECTOR='1.5,-2' \
OPENPCC_TWO_PARTY_WEIGHTS='[[0.5,1],[-1,2]]' \
./scripts/demo-two-real-secret-sharing.sh public-linear fixed-linear
```

## 阶段 2：Secret-Shared Arithmetic Runtime

目标是实现最小可用的 MPC 数值层。

建议先使用整数环，而不是浮点：

```text
Ring: Z / 2^64 Z
Share: x = x0 + x1 mod 2^64
Fixed point: int64 with scale, e.g. 2^16 or 2^20
```

先实现这些基础算子：

1. `share_add`：本地加法。
2. `share_sub`：本地减法。
3. `public_scalar_mul`：secret share 乘 public scalar。
4. `public_matmul`：secret-shared input 乘 public weight。
5. `reconstruct`：两个 share 相加得到 plaintext。
6. `encode_fixed` / `decode_fixed`：明文与 fixed-point 表示转换。
7. `truncate`：先做 debug 版本，后续替换为安全 truncation。

此阶段的关键不是最优安全协议，而是让“share 上的 tensor 计算”真正跑起来。

当前已实现第一版：

1. `twopc` 包提供 `Z/2^64Z` 上的 `share_add`、`share_sub`、`public_scalar_mul`、`public_matmul` 和 plaintext baseline。
2. 节点侧 `_2pc` session 支持 `public_linear`，在 secret-shared vector 上乘 public weight matrix。
3. `cmd/two-party-coordinator -operation public_linear` 能把 vector 拆成两个 ring shares，调用两个 attested endpoints，重构输出并校验 baseline。
4. `twopc` 包提供 `encode_fixed` / `decode_fixed`，使用 int64 two's-complement fixed-point 表示。
5. `twopc.DebugTruncate*` 提供第一版 debug truncation：它会重构明文并算术右移，只用于阶段 2/3 的数学和 pipeline 验证，不能视为安全协议。
6. 测试覆盖 ring overflow、随机 public matmul share-linearity、fixed-point roundtrip、debug truncation 和 handler-level `public_linear`。

验收标准：

1. 随机向量和矩阵测试能对齐 plaintext baseline。已覆盖。
2. fixed-point 误差可测量。已覆盖，coordinator fixed-point demo 输出 `max abs error`。
3. overflow 行为有测试覆盖。已覆盖 `Z/2^64Z` wraparound。
4. 每个算子都有单元测试。已覆盖阶段 2 核心算子。
5. coordinator 可以调用节点完成一个 public-weight linear layer。已完成。

## 阶段 3：Public-Weight MLP Block

目标是第一次完成类似神经网络的 secret-shared 计算。

建议结构：

```text
x_share
  -> Linear public W1
  -> activation approximation
  -> Linear public W2
  -> residual add
  -> output_share
```

第一版 activation 可以先采用低阶多项式近似：

```text
gelu(x) ~= a*x + b*x^3
silu(x) ~= polynomial approximation
```

注意：只要出现 `x^2` 或 `x^3`，就需要 secret-secret multiplication。可以分两步推进：

1. 先用 debug reconstruct 版本验证数学和工程 pipeline。
2. 再实现 Beaver triple 或其他安全乘法协议替换 debug 路径。

验收标准：

1. 两个节点共同完成一个 MLP block。
2. 单个节点看不到完整 activation。
3. 输出与 plaintext MLP baseline 误差可控。
4. 代码中明确区分 debug helper 和 secure path。

当前已实现阶段 3 第一版 debug MLP block：

1. `twopc` 包提供 `DebugCubicActivationPlain` 和 `DebugPublicWeightMLPFloatPlain`，激活函数使用 `f(x)=0.5*x+0.125*x^3` 的低阶多项式近似。
2. `cmd/two-party-coordinator -operation debug_mlp` 复用两个 attested 节点上的 `public_linear` session：先跑 `xW1`，coordinator 明确执行不安全的 debug truncate / reconstruct / activation / reshare，再跑 `activationW2`，最后执行 residual add 并对齐 plaintext baseline。
3. 节点侧仍只执行 share 上的 public linear；单个节点不会收到完整 hidden activation。当前不安全边界集中在 coordinator-side debug helper，后续阶段 4 用 Beaver triple 或其他 secret multiplication 协议替换。
4. 测试覆盖 debug cubic activation、plaintext MLP baseline、fixed-point MLP pipeline 误差和 shape 校验。

本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh debug-mlp phase3-mlp-demo
```

可以通过环境变量覆盖输入和权重：

```bash
OPENPCC_FIXED_SCALE_BITS=10 \
OPENPCC_TWO_PARTY_VECTOR='0.5,-1' \
OPENPCC_TWO_PARTY_MLP_W1='[[1,-0.5],[0.25,0.75]]' \
OPENPCC_TWO_PARTY_MLP_W2='[[0.5,-1],[1.5,0.25]]' \
./scripts/demo-two-real-secret-sharing.sh debug-mlp custom-mlp
```

`debug_mlp` coordinator 会输出 decoded result、plaintext baseline、max abs error，并默认要求 `max abs error <= 0.0625`。可以通过以下方式调整阶段 3 demo 的误差验收阈值：

```bash
OPENPCC_TWO_PARTY_MAX_ABS_ERROR=0.01 \
./scripts/demo-two-real-secret-sharing.sh debug-mlp tighter-mlp
```

## 阶段 4：Secret Multiplication

目标是支持真正的 secret-secret multiplication：

```text
z = x * y
```

经典路径是 Beaver triple：

```text
a, b, c = a*b
x = x0 + x1
y = y0 + y1
```

在线阶段通过 triple 辅助计算乘法，避免直接公开 `x` 或 `y`。

建议分层实现：

1. v1：由 coordinator 生成 Beaver triples，用于验证在线协议。
2. v2：节点预处理生成 triples。
3. v3：替换为更高性能或更强安全性的协议。

验收标准：

1. 不重构 `x` 和 `y` 的情况下完成 multiplication。
2. 支持批量向量乘法。
3. 支持后续 attention 所需的矩阵乘核心。
4. 有 plaintext baseline 对照测试。

当前已实现阶段 4 第一版 Beaver multiplication：

1. `twopc` 包提供 Beaver triple 在线乘法核心：节点先本地计算 masked opening shares `d_i=x_i-a_i`、`e_i=y_i-b_i`，coordinator 只重构公开的 `d/e`，节点再用本地 triple share 输出 `z_i`。协议不会在在线阶段重构 `x` 或 `y`。
2. `twopc.BeaverMulVectorShare` 支持批量向量逐元素 secret-secret multiplication。
3. `twopc.BeaverMatMulShare` 提供后续 attention 的矩阵乘标量核心：`QK^T` 和 `PV` 可展开成一批 Beaver scalar multiplications 后按输出位置求和。
4. 节点侧 `_2pc` session 新增 `beaver_mul` operation，使用两轮 run：第一轮返回 `mask_d_share` / `mask_e_share`，coordinator 重构公开 masked values 后写回 `opened_d` / `opened_e`，第二轮返回 product share。
5. `cmd/two-party-coordinator -operation beaver_mul` 会生成 v1 coordinator-side Beaver triples，把左右输入向量分别 secret-share 给两个 attested endpoints，完成在线乘法，重构结果并对齐 plaintext baseline。
6. 测试覆盖 Beaver scalar、随机向量、矩阵乘核心、bad shape 校验和 handler-level `beaver_mul` 两轮 session flow。

本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh beaver-mul phase4-beaver-demo
```

可以通过环境变量覆盖左右输入向量：

```bash
OPENPCC_TWO_PARTY_LEFT='2,4,6' \
OPENPCC_TWO_PARTY_RIGHT='3,5,7' \
./scripts/demo-two-real-secret-sharing.sh beaver-mul custom-beaver
```

当前 triple 来源是 coordinator-generated v1 preprocessing，用于验证在线协议和工程闭环；它还不是节点侧预处理，也不是 malicious-secure triple generation。后续阶段可以把 triple 生成移动到 attested preprocessing session，并把 triple provenance 记录进 session transcript。

## 阶段 5：Toy Attention

目标是进入 transformer 核心。

先实现 single-head、短序列、小 hidden size 的 attention：

```text
Q = XWq
K = XWk
V = XWv
S = QK^T / sqrt(d)
P = softmax(S)
O = PV
```

其中 `Wq`、`Wk`、`Wv` 先作为 public weight。

主要难点：

1. `QK^T` 涉及 secret-secret multiplication。
2. `PV` 涉及 secret-secret multiplication。
3. Softmax 成本高，需要近似或专门协议。
4. causal mask、scale、fixed-point truncation 都要处理。

第一版可以允许两条路径并存：

1. `debug_softmax`：重构 score 后做明文 softmax，只验证 pipeline。
2. `secure_softmax_approx`：后续替换为多项式、lookup、FSS 或论文协议。

验收标准：

1. `seq_len=4`、`hidden=16` 级别的 toy attention 能跑通。
2. 输出与 plaintext attention 接近。
3. 所有中间 tensor 默认以 share 表示。
4. debug 路径有显式开关，不能伪装成 secure path。

当前已实现阶段 5 第一版 debug toy attention：

1. `twopc` 包提供 `DebugSoftmaxFloatPlain` 和 `DebugToyAttentionFloatPlain`，作为 single-head attention 的 plaintext baseline。
2. `cmd/two-party-coordinator -operation debug_attention` 默认构造 `seq_len=4`、`hidden=16`、`head_dim=16`、`value_dim=16` 的 toy 输入和 public `Wq/Wk/Wv`。
3. Q/K/V projection 优先复用节点侧 `public_linear_matrix` session；每个 projection 用一个矩阵 session 批量处理整段序列，随后通过明确标注为不安全的 debug truncation / reshare 回到 fixed-point share。如果节点仍是旧版 `_2pc` handler、不支持 `public_linear_matrix`，coordinator 会自动 fallback 到逐行 `public_linear` 兼容路径。
4. `QK^T` 和 `PV` 复用阶段 4 的 `beaver_mul` 两轮 session：coordinator 把矩阵乘展开成一批 Beaver scalar multiplications，只重构公开 masked `d/e`，再按输出位置聚合 product shares。
5. Softmax 当前是 `debug_softmax` 路径：coordinator 重构 score、除以 `sqrt(d)`、明文 softmax、fixed-point encode 后重新 secret-share。该路径只用于 pipeline 验证，不能视为 secure softmax。
6. coordinator 输出 decoded result、plaintext attention baseline、Beaver scalar multiplication 数量和 max abs error，并默认要求误差不超过 `OPENPCC_TWO_PARTY_MAX_ABS_ERROR`。
7. 测试覆盖 debug softmax、plaintext toy attention baseline、默认 `4x16` 输入解析、自定义 shape 和 bad shape 校验。

本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh debug-attention phase5-attention-demo
```

可以通过环境变量覆盖输入和权重：

```bash
OPENPCC_FIXED_SCALE_BITS=12 \
OPENPCC_TWO_PARTY_ATTENTION_X='[[0.25,-0.5],[0.75,0.125]]' \
OPENPCC_TWO_PARTY_ATTENTION_WQ='[[1,0],[0,1]]' \
OPENPCC_TWO_PARTY_ATTENTION_WK='[[1,0],[0,1]]' \
OPENPCC_TWO_PARTY_ATTENTION_WV='[[0.5],[1.5]]' \
./scripts/demo-two-real-secret-sharing.sh debug-attention custom-attention
```

当前阶段 5 的安全边界仍然是：secret matmul 走 Beaver 在线协议；fixed-point truncation 和 softmax 是 coordinator-side debug helper。后续阶段应优先把 softmax approximation 和 secure truncation 替换成真正的 share-preserving 协议。

## 阶段 6：Tiny Transformer Block

目标是把 attention、MLP、residual、norm 串起来。

建议结构：

```text
x
  -> norm
  -> attention
  -> residual
  -> norm
  -> MLP
  -> residual
```

LayerNorm/RMSNorm 是难点，因为涉及 mean、variance、inverse square root。建议第一版优先做 RMSNorm，并允许近似或 debug helper：

1. RMSNorm 优先于 LayerNorm。
2. inverse sqrt 先使用 debug helper 或低阶近似。
3. hidden size 先保持很小。
4. 层数先从 1 层开始。

验收标准：

1. 一个完整 transformer block 能在两节点上共同完成。
2. 输出与 plaintext baseline 可比较。
3. 误差不会在单层内失控。
4. 计算耗时和通信量能被记录。

当前已实现阶段 6 第一版 debug tiny transformer block：

1. `twopc` 包提供 `DebugRMSNormFloatPlain` 和 `DebugTinyTransformerBlockFloatPlain`，作为 plaintext RMSNorm 和单层 transformer block baseline。
2. `cmd/two-party-coordinator -operation debug_transformer` 默认构造 `seq_len=4`、`hidden=16`、`mlp_hidden=32` 的 tiny block。
3. block pipeline 为 `RMSNorm -> attention -> residual -> RMSNorm -> MLP -> residual`。attention 继续复用阶段 5 的 public `Wq/Wk/Wv` projection、Beaver `QK^T/PV` secret matmul 和 debug softmax；MLP 继续复用 public linear 和 debug cubic activation。
4. RMSNorm 当前是 coordinator-side debug helper：coordinator 重构当前 hidden state、计算 inverse sqrt、重新 secret-share。它只用于阶段 6 pipeline 验证，不能视为 secure RMSNorm。
5. coordinator 输出 decoded result、plaintext transformer block baseline、max abs error、Beaver scalar multiplication 数量、opened mask 数量、public linear session 数量，以及 norm/attention/MLP/total timing。
6. 当前安全边界仍然是：Beaver secret matmul 是两轮在线协议；RMSNorm、softmax、activation 和 fixed-point truncation 是明确标注的不安全 debug helper。后续阶段应优先替换 RMSNorm inverse sqrt、softmax 和 truncation。

本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh debug-transformer phase6-transformer-demo
```

可以通过环境变量覆盖输入、attention 权重、MLP 权重和 RMSNorm weight：

```bash
OPENPCC_FIXED_SCALE_BITS=12 \
OPENPCC_TWO_PARTY_TRANSFORMER_X='[[0.25,-0.5],[0.75,0.125]]' \
OPENPCC_TWO_PARTY_TRANSFORMER_WQ='[[1,0],[0,1]]' \
OPENPCC_TWO_PARTY_TRANSFORMER_WK='[[1,0],[0,1]]' \
OPENPCC_TWO_PARTY_TRANSFORMER_WV='[[0.5,0],[0,1.5]]' \
OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1='[[0.5,-1],[1.5,0.25]]' \
OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W2='[[0.5,-0.25],[0.75,0.5]]' \
OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT='1,0.5' \
OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT='[0.75,1.25]' \
./scripts/demo-two-real-secret-sharing.sh debug-transformer custom-transformer
```

## 阶段 7：Tiny Token Generation

目标是第一次完成 token generation loop。

建议第一版流程：

1. tokenizer 在 coordinator 或 client 明文执行。
2. embedding weight public。
3. hidden state 进入两节点后 secret-shared。
4. transformer block 在 share 上计算。
5. logits 最后在 coordinator 重构。
6. greedy argmax 先在 coordinator 执行。

这不是最终最强隐私边界，但可以打通端到端推理主循环。

验收标准：

1. 输入短 prompt。
2. 两节点共同算出 logits。
3. coordinator 选出下一个 token。
4. 能连续生成 2 到 8 个 token。
5. 能与 plaintext tiny model 输出做对比。

当前已实现阶段 7 第一版 debug tiny token generation：

1. `twopc` 包提供 `DebugTokenEmbeddingFloatPlain`、`DebugTinyTokenLogitsFloatPlain` 和 `DebugTinyTokenGenerateFloatPlain`，作为 public embedding + tiny transformer block + public LM head + greedy argmax 的 plaintext baseline。
2. `cmd/two-party-coordinator -operation debug_token_gen` 默认使用 plaintext coordinator-side whitespace tokenizer、tiny vocab `["<bos>","red","blue","green","bright","."]`、public embedding、阶段 6 的单层 transformer block 和 public LM head。
3. 每个 generation step 会把当前 token 序列查表成 public embedding hidden state，再 secret-share 给两个通过 remote attestation 的节点；block 内继续复用阶段 6 的 RMSNorm、attention、MLP pipeline。
4. logits 由最后一个位置的 hidden share 通过节点侧 `public_linear` LM head 共同算出，coordinator 执行 debug truncation、重构 logits，并用 greedy argmax 选出下一个 token。
5. 当前默认生成 4 个 token，可通过 `OPENPCC_TWO_PARTY_GENERATE_TOKENS` 或 `-generate-tokens` 设置为 2 到 8；coordinator 会逐步对比 plaintext tiny model 的 generated tokens 和 logits max abs error。
6. coordinator 输出 prompt tokens、generated tokens、plaintext generated tokens、每步 logits、Beaver multiplication 数量、opened mask 数量、public linear session 数量和 timing。

本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh debug-token-gen phase7-token-demo
```

可以通过环境变量覆盖 prompt、vocab、生成长度、embedding、LM head 和 transformer block 权重：

```bash
OPENPCC_TWO_PARTY_TOKEN_PROMPT='red blue' \
OPENPCC_TWO_PARTY_GENERATE_TOKENS=6 \
OPENPCC_TWO_PARTY_TOKEN_VOCAB='<bos>,red,blue,green,bright,.' \
./scripts/demo-two-real-secret-sharing.sh debug-token-gen custom-token-demo
```

当前阶段 7 的安全边界仍然是：tokenizer、logits reconstruct 和 greedy argmax 在 coordinator 明文执行；embedding 和 LM head 是 public weights；transformer 内的 Beaver secret matmul 仍是两轮在线协议；RMSNorm、softmax、activation 和 fixed-point truncation 仍是明确标注的不安全 debug helper。该阶段目标是打通端到端 generation loop，不声称已经实现 secure tokenizer、secure argmax、secure softmax 或 KV cache。

## 阶段 8：小模型接入

此阶段才接真实模型结构，但不要直接上 8B。

建议顺序：

1. tiny transformer。
2. 0.5B / 0.6B 模型。
3. 1B 模型。

此阶段重点不是速度，而是验证：

1. 权重加载。
2. tensor shape。
3. KV cache 结构。
4. fixed-point 量化。
5. 每层通信量。
6. 每 token 延迟。
7. 多层误差累积。
8. 输出质量变化。

验收标准：

1. 单 token generation 正确跑完。
2. 每层耗时和通信量有 metrics。
3. 能定位主要瓶颈是 matmul、softmax、norm 还是网络。
4. 可以生成一份 benchmark report。

当前已实现阶段 8 第一版 debug small-model benchmark：

1. `cmd/two-party-coordinator -operation debug_small_model` 支持单 token generation benchmark。默认 profile 为 `tiny-2layer`，使用 public embedding、两层 transformer block、public LM head 和 coordinator-side greedy argmax。
2. coordinator 可以从 `-small-model-config` / `OPENPCC_TWO_PARTY_SMALL_MODEL_CONFIG` 加载 JSON 权重，覆盖默认 deterministic profile。配置包含 `vocab`、`prompt`、`embedding`、`lm_head` 和多层 `layers[{wq,wk,wv,mlp_w1,mlp_w2,rms1_weight,rms2_weight}]`。
3. 每层继续复用阶段 6 的两节点 block pipeline：public projection/MLP 走节点侧 `public_linear_matrix`，`QK^T` / `PV` 走阶段 4 Beaver 在线协议，RMSNorm、softmax、activation 和 truncation 仍是明确标注的不安全 debug helper。
4. benchmark report 会输出每层 `norm1/attention/norm2/mlp/total` 耗时、Beaver scalar multiplication 数、opened mask 数、public linear session 数、估算在线通信字节数，以及每层 KV cache 的 K/V shape 元素数。
5. coordinator 会把两节点重构 logits 与 plaintext multi-layer baseline 对齐，并要求 greedy 选出的单个 token 一致，`max logit abs error <= OPENPCC_TWO_PARTY_MAX_ABS_ERROR`。
   阶段 8 脚本入口的默认误差阈值是 `2.0`，因为多层 fixed-point/debug helper 会累计比单层 toy block 更大的误差；如需更严格验收，可以显式设置 `OPENPCC_TWO_PARTY_MAX_ABS_ERROR`。

本地运行入口：

```bash
./scripts/demo-two-real-secret-sharing.sh debug-small-model phase8-small-model-demo
```

默认生成两层小模型 profile。可以调整层数：

```bash
OPENPCC_TWO_PARTY_SMALL_MODEL_LAYERS=3 \
./scripts/demo-two-real-secret-sharing.sh debug-small-model phase8-three-layer-demo
```

也可以加载外部小模型权重 JSON：

```bash
OPENPCC_TWO_PARTY_SMALL_MODEL_CONFIG=/path/to/small-model.json \
./scripts/demo-two-real-secret-sharing.sh debug-small-model external-small-model-demo
```

当前阶段 8 还不是 0.5B/1B 的高性能接入。它完成的是“小模型结构接入面”：权重文件加载、multi-layer shape 校验、KV cache 结构报告、逐层 metrics、单 token benchmark 和 plaintext baseline 对齐。下一步可以把 `small-model-config` 生成器接到真实小模型导出流程，并开始记录真实权重规模下的 matmul、softmax、norm 和网络瓶颈。

## 阶段 9：协议升级选择

只有在 toy runtime 跑通后，才应该认真选择论文协议进行替换或复现。

建议判断：

1. 如果坚持严格 two-party，优先研究 Nimbus、BumbleBee、SIGMA。
2. 如果接受三方或专门 MPC backend，重点研究 PUMA / SecretFlow-SPU。
3. 如果 TEE 已满足产品威胁模型，可以减少 MPC 复杂度，把重点放在 attestation、审计、节点隔离和密钥流转。
4. 如果目标是科研展示，则选择一个明确瓶颈，例如 secure softmax、secure matmul 或 fixed-point truncation，复现关键算子。

论文和系统的参考价值：

1. Nimbus：two-party transformer，重点优化 linear layer 和非线性。
2. BumbleBee：large transformer two-party inference，有 proof-of-concept implementation。
3. SIGMA：FSS 路线，重点处理 Softmax、GeLU、SiLU。
4. PUMA：大模型端到端经验，覆盖 LLaMA-7B 级别，但不一定直接贴合严格双节点架构。

当前已实现阶段 9 第一版协议升级选择产物：

1. 新增 `docs/two-party-phase9-protocol-upgrade-plan-zh.md`，明确 OpenPCC v1 在 strict two-party + real attestation 约束下的协议升级顺序。
2. 默认选择顺序为：secure truncation -> secure softmax approximation -> matmul / communication scheduling -> RMSNorm 和 activation replacement。
3. 新增 `scripts/two-party-protocol-plan.py`，可以按 threat model 和瓶颈生成 markdown / JSON 协议升级报告。
4. 报告中显式区分 Nimbus、BumbleBee、SIGMA、PUMA 的适用边界，避免把 backend pivot、FSS preprocessing 或 TEE-first 路线混成同一个承诺。
5. 阶段 9 当前结论是：不绕过 real attestation，不切 fake mem-compute；下一步优先实现 share-preserving secure truncation handler，因为它是阶段 8 pipeline 中最广泛的 coordinator-side debug helper。

本地运行入口：

```bash
python3 scripts/two-party-protocol-plan.py
python3 scripts/two-party-protocol-plan.py --bottleneck softmax
python3 scripts/two-party-protocol-plan.py --threat-model research-demo --format json
./scripts/demo-two-real-secret-sharing.sh phase9-plan --bottleneck truncation
```

## 阶段 10：8B

只有前面阶段跑通后，再挑战 8B。

8B 阶段真正要解决的问题：

1. 每 token 通信量。
2. KV cache secret sharing。
3. GPU 加速。
4. fixed-point 精度。
5. softmax 近似质量。
6. secure truncation 成本。
7. 多层误差累积。
8. batch size 和通信调度。
9. 权重加载和内存。
10. 两节点网络带宽。
11. 是否允许 preprocessing。

第一个 8B 验收目标应该很低：

```text
两个节点共同生成 1 个 token，哪怕很慢。
```

后续再升级为：

1. 连续生成 8 个 token。
2. 输出质量可接受。
3. latency 可测量、可优化。
4. 关键瓶颈有明确替换计划。

当前已实现阶段 10 第一版 8B readiness / 最小验收框架：

1. 新增 `docs/two-party-phase10-8b-readiness-zh.md`，明确 8B 的第一个验收目标只是“两个真实 attested nodes 共同生成 1 个 token，哪怕很慢”。
2. 新增 `scripts/two-party-8b-readiness.py`，可估算 8B-class one-token run 的 public weight memory、secret-shared KV cache、attention Beaver multiplication 数、opened mask 数和网络下限。
3. readiness report 会列出当前 blocker：secure truncation、secure softmax、secure RMSNorm/LayerNorm、真实 attestation、节点内存等。
4. 阶段 10 当前不声称已经完成真实 8B 推理；它完成的是 8B run 的资源估算、验收口径和 blocker 量化框架。
5. 只有在两个真实 attested nodes 上完成 8B-class one-token generation，并保存 benchmark report 后，才能把阶段 10 写成“真实 8B 已跑通”。

本地运行入口：

```bash
python3 scripts/two-party-8b-readiness.py
python3 scripts/two-party-8b-readiness.py --context 128 --bandwidth-mbps 10000
python3 scripts/two-party-8b-readiness.py --real-attestation --secure-truncation --format json
./scripts/demo-two-real-secret-sharing.sh phase10-readiness --context 128 --bandwidth-mbps 10000
```

## 推荐近期任务

建议当前立即执行的任务是：

1. 固化 `docs/two-party-threat-model.md`，明确 v1 保护和不保护什么。
2. 新增 `cmd/two-party-coordinator`。
3. 新增节点侧 `_2pc` session API。
4. 实现 share 上的 `public_matmul`。
5. 实现一个 secret-shared public-weight MLP block demo。

完成这五项后，项目状态就可以从“两节点共同存储”升级为“两节点共同计算”。

## 参考资料

1. Nimbus: Secure and Efficient Two-Party Inference for Transformers  
   https://proceedings.neurips.cc/paper_files/paper/2024/hash/264a9b3ce46abdf572dcfe0401141989-Abstract-Conference.html

2. BumbleBee: Secure Two-party Inference Framework for Large Transformers  
   https://www.ndss-symposium.org/ndss-paper/bumblebee-secure-two-party-inference-framework-for-large-transformers/

3. SIGMA: Secure GPT Inference with Function Secret Sharing  
   https://petsymposium.org/popets/2024/popets-2024-0107.php

4. PUMA: Secure Inference of LLaMA-7B in Five Minutes  
   https://arxiv.org/abs/2307.12533

5. OpenBumbleBee proof-of-concept implementation  
   https://github.com/AntCPLab/OpenBumbleBee

6. PUMA benchmark repository  
   https://github.com/AntCPLab/puma_benchmarks
