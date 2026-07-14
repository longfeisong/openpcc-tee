# OpenPCC 阶段 10：8B Readiness 与最小验收

阶段 10 的最终目标是：两个通过 remote attestation 的 OpenPCC compute nodes 共同参与 8B-class 模型的一次 token generation，单个节点不持有完整 hidden state / KV cache / logits 中间态，coordinator 只在最终阶段重构必要输出。

当前实现不应声称已经完成真实 8B 推理。阶段 10 第一版要先把 8B 运行所需的资源、协议缺口和验收门槛量化，避免盲目把阶段 8 的 tiny profile 放大。

## 最小验收目标

第一个有效的 8B 验收目标非常低：

```text
两个真实 attested nodes 共同生成 1 个 token，哪怕很慢。
```

这个目标必须同时满足：

1. coordinator attestation 开启，且两个 node manifest 绑定了真实 `_2pc` endpoint。
2. 使用 8B-class public weights，或使用等价的 streaming/sharded public-weight loader。
3. prompt embedding、hidden state、attention score/value path、KV cache 和 logits 中间态继续以 share 表示。
4. 每层 benchmark report 记录 matmul、softmax、norm、MLP、opened masks、public linear sessions、KV cache shape 和耗时。
5. 输出 token 与 plaintext 或可信 baseline 对比。
6. 所有仍存在的 debug helper 必须在报告中显式列出，不能写成 secure path。

## 当前主要 blocker

阶段 8 已经完成 small-model benchmark 框架，但 8B 前仍有以下缺口：

1. `debugTruncateOutputShares` 仍是 coordinator-side reconstruct/truncate/reshare。
2. attention softmax 仍是 coordinator-side plaintext softmax。
3. RMSNorm inverse sqrt 仍是 coordinator-side reconstruct helper。
4. activation 仍是 debug cubic activation，不是 GeLU/SiLU secure approximation。
5. 8B 权重还没有导出为 `small-model-config` 或 streaming equivalent。
6. 当前矩阵乘展开为大量 Beaver scalar multiplication，通信量会随 `layers * context * hidden` 快速增长。
7. 真实 attested node 必须同步支持后续新增 `_2pc` handler，不能用 fake mem-compute 代替。

## 可运行 readiness 报告

默认 8B-class 估算：

```bash
python3 scripts/two-party-8b-readiness.py
```

假设 128 context、8-bit public weights、1Gbps 网络，报告会输出：

1. public weight memory per node。
2. secret-shared KV cache 元素和内存。
3. 单 token attention Beaver multiplication 粗估。
4. opened mask 数量和仅 opened masks 的网络下限。
5. 当前尚未满足的 readiness blocker。

如果某些协议组件已经完成，可以显式标记：

```bash
python3 scripts/two-party-8b-readiness.py \
  --real-attestation \
  --secure-truncation \
  --secure-softmax \
  --secure-norm
```

如果已经从阶段 8 或真实节点 benchmark 得到单层耗时，可以估算一 token 延迟：

```bash
python3 scripts/two-party-8b-readiness.py \
  --measured-layer-ms 5000 \
  --bandwidth-mbps 10000
```

## 推荐落地顺序

1. 完成阶段 9 的 P0 secure truncation，消除最广泛的 debug helper。
2. 为阶段 8 small-model config 增加真实模型权重导出器，先接 tiny/0.5B，再接 1B。
3. 引入 phase-10 profile：`layers`、`hidden`、`heads`、`vocab`、`context`、`quant_bits`、`kv_cache_policy`。
4. 把阶段 8 的 per-layer report 升级为可落盘 JSON，便于做 8B 延迟和通信趋势分析。
5. 在真实 attested nodes 上跑 8B shape dry-run：加载权重和构建 session，但不声称完成 generation。
6. 跑第一个 one-token 8B run，并保留完整 report。

## 报告口径

可以写：

> 阶段 10 已建立 8B readiness 估算和最小验收框架，能够量化 8B one-token run 的权重内存、KV cache、Beaver multiplication、opened masks 和网络下限，并明确当前阻塞项。

不要写：

> 已完成 8B 安全两方推理。

除非已经在两个真实 attested nodes 上完成 8B-class one-token generation，并保存 benchmark report。
