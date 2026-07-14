# OpenPCC 阶段 9：协议升级选择

阶段 9 的目标不是立刻把所有 debug helper 一次性替换掉，而是在阶段 8 已经能跑 small-model benchmark 之后，选定后续协议升级顺序，并把每一步绑定到明确的验证门槛。

## 当前结论

OpenPCC v1 仍坚持两节点、remote-attested、public-weight、input/state-private 的路线。因此阶段 9 的默认选择是：

1. 先替换 fixed-point debug truncation。
2. 再替换 coordinator-side debug softmax。
3. 然后优化 linear / secret matmul 的调度和通信。
4. 最后替换 RMSNorm inverse sqrt 和 activation debug helper。

这个顺序的原因是：truncation 当前出现在 public linear、attention、MLP、LM head 等路径中，是最普遍的 coordinator-side 明文辅助；如果不先解决它，softmax、activation 或 norm 的安全替换也会被后续 fixed-point product truncate 重新拉回 debug 边界。

## 候选协议定位

| 候选 | 适合点 | OpenPCC 使用方式 | 注意事项 |
| --- | --- | --- | --- |
| Nimbus | 严格 two-party transformer、linear layer、Softmax/GELU 多项式近似 | 作为默认 two-party 协议升级参考，优先借鉴 linear-layer scheduling 和低阶近似路线 | 需要适配 OpenPCC 当前 public-weight v1 威胁模型 |
| BumbleBee | 大 transformer two-party private inference、通信友好 matmul/activation | 作为阶段 10 的 LLaMA-class latency 和通信基线 | 它的 private-model 设置强于 OpenPCC v1，落地时可先做 public-weight 子集 |
| SIGMA | FSS、preprocessing、GPU 加速下的 Softmax/GELU/SiLU | 当允许 preprocessing/GPU 时，用作替换 Softmax/activation 的研究路线 | 复杂度较高，不宜作为第一步 real-node handler |
| PUMA / SecretFlow-SPU | LLaMA-scale 近似质量、Embedding、LayerNorm、Softmax | 作为 8B 质量和近似策略参考，也可用于判断是否接受 backend pivot | 可能偏离严格两节点 OpenPCC 架构 |

## 默认升级序列

### P0：Secure Truncation

当前问题：`debugTruncateOutputShares` 会由 coordinator 重构 fixed-point product，再算术右移和重新 share。这对阶段 8 的 benchmark 有帮助，但不是安全协议。

目标实现：

1. 增加 share-preserving truncation protocol interface。
2. 增加真实节点 `_2pc` truncation handler。
3. 把 public linear、attention、MLP、LM head 的 debug truncate 调用切到新接口。
4. 保留 debug path 作为显式开发模式，但报告中必须标红。

验收门槛：

1. `public_linear` fixed-point demo 不再需要 coordinator 重构中间 product。
2. `debug_attention` 的 Q/K/V projection 和 PV output truncate 不再走 debug helper。
3. randomized signed fixed-point truncation 测试覆盖正数、负数、overflow wraparound。
4. real attested nodes 支持新 `_2pc` handler；不能用 fake mem-compute 代替。

### P1：Secure Softmax Approximation

当前问题：attention score 仍由 coordinator 重构后执行 plaintext softmax。

目标实现：

1. 增加 `softmax_protocol` abstraction。
2. 第一版采用 Nimbus-style low-degree polynomial / piecewise approximation。
3. 如果接受 preprocessing 和 GPU，再评估 SIGMA FSS path。

验收门槛：

1. `debug_attention` 不再重构 score matrix。
2. attention output 与 plaintext baseline 的误差在配置阈值内。
3. benchmark report 输出 softmax 的通信量、耗时和近似误差。

### P2：Matmul / Communication Scheduling

当前问题：阶段 5-8 将矩阵乘展开成大量 Beaver scalar multiplication，能跑通但通信轮次和 opened mask 数会迅速变大。

目标实现：

1. 对 Beaver openings 做 per-layer batching。
2. 对 public projection / MLP 的 `public_linear_matrix` 做 session 合并。
3. 评估 Nimbus outer-product insight 和 BumbleBee 通信友好 matmul 设计。

验收门槛：

1. 在相同输入和权重下，输出 logits 不变。
2. 每层 opened mask 数或 round-trip 数下降。
3. benchmark report 能定位 matmul、softmax、norm、网络中最大的瓶颈。

### P3：RMSNorm 和 Activation

当前问题：RMSNorm inverse sqrt 和 cubic activation 仍是 coordinator-side reconstruct/reshare。

目标实现：

1. 为 RMSNorm 增加 share-preserving inverse-sqrt approximation interface。
2. 将 debug cubic activation 替换为 polynomial / FSS-backed GeLU/SiLU path。
3. 将近似误差纳入 phase-10 token quality report。

验收门槛：

1. transformer block 中 hidden state 不再因 norm/activation 被 coordinator 重构。
2. small-model 单 token 与 plaintext baseline greedy token 一致。
3. 多层误差不随层数失控。

## 可运行报告入口

生成默认 strict-2PC 协议计划：

```bash
python3 scripts/two-party-protocol-plan.py
```

按瓶颈生成计划：

```bash
python3 scripts/two-party-protocol-plan.py --bottleneck softmax
python3 scripts/two-party-protocol-plan.py --bottleneck matmul
```

如果阶段目标改为 TEE-first 或科研展示：

```bash
python3 scripts/two-party-protocol-plan.py --threat-model tee-first
python3 scripts/two-party-protocol-plan.py --threat-model research-demo
```

## 参考依据

1. Nimbus: Secure and Efficient Two-Party Inference for Transformers, NeurIPS 2024.
2. BumbleBee: Secure Two-party Inference Framework for Large Transformers, NDSS.
3. SIGMA: Secure GPT Inference with Function Secret Sharing, PoPETs 2024.
4. PUMA: Secure Inference of LLaMA-7B in Five Minutes, arXiv / SecretFlow-SPU.
