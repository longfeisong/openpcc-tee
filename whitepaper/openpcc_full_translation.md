# OpenPCC 中文全文翻译与快速阅读指南

> 来源文件：`D:/重大研/汇报/openpcc.pdf`  
> 说明：本文按 PDF 可提取文本翻译；图中的复杂结构图以图题和正文解释为主，未额外 OCR 图内小字。技术名词如 OpenPCC、ComputeNode、AuthBank、BlindBank、OHTTP、HPKE、TPM、TEE、REK、DEK 等保留英文原名，并在上下文中解释。

# 云端私有与安全推理标准

作者：OpenPCC，Confident Security 技术团队  
时间：2025 年 11 月  
项目地址：https://github.com/openpcc/openpcc

本文介绍 OpenPCC：一个面向客户端提供“可证明机密”的云计算服务的安全与隐私标准。OpenPCC 为多模态 AI 模型和其他推理引擎而设计，描述了一套在私有数据或其他敏感数据上执行推理的系统，使输入和输出对所有参与方都保持完全隐藏。该标准还规定了一套匿名化方案，用于保护客户隐私，防止 API 调用时间、支付侧信道、元数据分析等侧信道泄露。本文档配套提供了一个使用 Go 编写、采用 Apache 2.0 许可证的完整开源实现。

特别感谢贡献者 André Arko、Valeriy Burlaka、George J. Danforth、Elizabeth Eady、Mark Ferlatte、Adam Fletcher、Steve Greene、Vadim Gribanov、Nick Halt、Ben Johnson、Alexi Kostibas、Cory LaNou、MacRae Linton、T. Lisanti、Robin Message、Jonathan Mortensen、Kenneth Salt、Willem Schots 和 Mateusz Walkiewicz。

## 1. 云端推理的“不安全性”

随着 AI 变得更强大、更容易获得，数据隐私与数据保护的风险比以往更高。例如，某个员工为了利用 AI 阅读并理解 PDF，很容易把机密文件上传到 LLM 中，从而误泄露个人身份信息（PII）或商业秘密。更糟糕的是，这些私有数据可能会被存储下来，用于训练和改进未来模型，进而侵蚀企业在数据方面的竞争优势。

数据隐私风险并不是新问题，但 AI 的能力和普及程度显著放大了这些风险。这些风险已经不再是假设：

- 2025 年的一项调查发现，在企业环境中，上传到生成式 AI 工具的文件有 40% 包含 PII 或 PCI 数据，45% 的员工正在使用生成式 AI 工具。
- Anthropic 最近开始默认把所有用户提交的数据纳入训练。在当前主要 AI 服务商中，用户通常需要主动选择退出数据训练，而不是采用对用户更友好的主动选择加入。
- Meta、Grok、Anthropic 和 OpenAI 都曾发生泄露事件，导致数十万条高度机密的聊天记录暴露到公共互联网，并随后被搜索引擎索引。
- 在一个高度受关注的案例中，OpenAI 被法官依法要求保留“已删除”和“临时”的提示词与响应。这违反了用户预期，也说明服务器确实有能力保留私有提示数据。该场景中面临风险的不只是用户，也包括因诉讼程序而被牵连的运营方 OpenAI。

当前 AI 环境中存在这些风险，是因为私有提示词和响应通常与用户标识放在一起，而这些标识可以关联到姓名、邮箱地址和其他个人信息。在任何用户提示和用户身份可访问的系统里，都存在记录并保留这些信息的动机，并最终可能受到法律强制要求。即使 AI 提供商声称保存数据只是为了分析、客户支持、调试或训练，真正能保证提示词和个人数据现在及未来都不泄露的唯一方式，是从一开始就让任何人都无法访问它们。如果用户提示和身份被存储，内部人员、其他用户，甚至国家级攻击者都可能通过安全漏洞获取它们。

### 信任问题

在数据隐私问题之下，还有一个更根本的挑战：如何在以下各方之间建立信任。

- 数据所有者（用户）：不想分享私有或专有数据，但自己通常无法运行最好的专有模型，也没有预算购买昂贵 AI 硬件。
- 模型所有者：不想泄露专有模型权重，可能希望使用额外的专有数据进行训练，并且必须确保模型被安全使用。
- 软件运营者：可能把模型权重与运行在云硬件上的推理引擎集成起来，但本质上只是承担所有风险的中间方。
- 硬件提供商：出租计算资源，负责维护最新硬件，并控制对硬件的物理访问。

各方对彼此的信任程度不同，其中任何一方被攻破都会影响所有人。需要注意的是，各方激励并不一致，但数据泄露的后果会由所有人承担。

AI 数据隐私的常见方案通常只是把信任从一方转移到另一方。但到目前为止，这些方法一直不够充分。合同承诺可能被打破；脱敏和混淆并不完整，容易泄露；自托管或本地部署由于 AI 硬件和供电成本高昂而难以承受；即便如此，专有模型往往仍不可访问。真正能同时解决这些挑战的方法，是完全匿名化与完全加密的结合。要保证用户提示和响应不能被传唤、窃取、用于训练或泄露，就不能存储它们。要保证用户及其数据不能被识别或定向攻击，用户必须保持匿名。

图 1：传统推理提供商  
图 2：OpenPCC 推理提供商

## 2. OpenPCC 标准

OpenPCC 是一个在提供云端推理的同时，保护用户数据免受平台参与者、中间方和外部攻击者影响的标准。简单说，除了客户端和该客户端选择的推理引擎，没有任何一方能解密计算请求及其响应。计算请求是核心 API 操作：客户端把加密后的推理提示发送到托管在 ComputeNode 实例上的目标推理引擎。推理提示包含客户端提交给推理引擎的明文或明文编码数据，推理引擎把该提示转换成明文或明文编码的推理结果。

在 OpenPCC 标准中，用户数据包括用户与 OpenPCC 组件共享的所有私有或敏感数据。在每种情况下，只有唯一的接收组件可以解密提交的密文。其他组件不能访问用户身份、用户请求，或二者都不能访问。该限制适用于推理提示、推理结果、所选推理引擎，以及 API 调用时间或频率等侧信道。ComputeNode 实例是处理计算请求的最终端点，也是唯一解密推理提示并使用客户端选择的推理引擎进行求值的组件。

OpenPCC 受 Apple PCC 架构启发，并对其进行了扩展和改进。它加入匿名化用量跟踪机制，同时保护客户免受 API 时间、支付侧信道和数据元数据分析等侧信道泄露，从而实现可证明、可验证的私有推理。该设计保证推理所使用的私有数据不可访问，即使面对内部威胁也如此。

OpenPCC 通过满足 PCC 参考架构的严格要求、链接到安全硬件元素，并在协议栈每一层保护用户隐私，超越了当前最先进方案。当前方案可以加密提示、结果和其他工作负载，但在面对侧信道分析或平台中单个系统参与方被攻破时，无法防止用户身份被去匿名化。其他推理环境通过多层虚拟化隔离工作负载，但未锚定安全硬件元素或证明流程，因此只能提供 OpenPCC 所提供保证的一部分。

### 既有工作

相较 Edgeless、Tinfoil、Project Oak 和 RA-TLS 实现等现有项目，OpenPCC 有几个关键差异。这些差异来自 4 个实际需求：

1. 保护最终用户隐私的匿名化是首要目标。
2. 企业级规模和性能是优先事项。
3. 与现有技术栈最大程度互操作，是采用该标准的关键。
4. 如果解密时的证据与收集时的证据不匹配，提示词解密必须失败。这是对 TOCTOU 安全缺陷解决方案的一种推广。这里考虑证据收集时间、证据验证时间（TOC）、请求加密时间，以及解密后执行工作负载的时间（TOU）。

OpenPCC 通过以下方式满足这些需求：

- 使用 OHTTP 和盲签名。
- 将提示词 HPKE 加密绑定到 TPM 中的私钥，并通过策略在任何被证明值发生变化时拒绝访问。
- 客户端异步验证证据，并为多个计算节点加密请求，以支持即时路由和可用性决策。
- 只有推理节点是机密的并经过远程证明；栈中其他部分不需要证明，例如路由层，因此可以使用实现方已经熟悉的高规模、高性能软件和服务，如 Cloudflare、HTTP、负载均衡和数据库等。

以下章节给出完整规范与标准。

### 2.1 系统目标

OpenPCC 兼容系统旨在实现一组彼此关联的目标。整体来看，这些目标为寻求云端计算的客户端提供完整隐私与安全。

- 对个人用户数据进行无状态计算：除推理引擎本身外，所有平台参与者都必须无法访问用户数据。
- 可执行保证：用户必须能够分析并验证 OpenPCC 的安全和隐私保证。
- 无特权运行时访问：不能存在 ssh、串口控制台等特权访问工具，使任何人绕过隐私保证。
- 不可定向攻击：攻击者不能针对特定 OpenPCC 用户，也不能去匿名化用户流量。
- 可验证透明性：用户和安全研究人员应能验证 OpenPCC 声称的保证。

#### 2.1.1 对个人用户数据的无状态计算

OpenPCC 实现必须在推理请求完成后阻止任何用户数据持久化。所有 Compute Request 内容，包括提示和结果，都由 ComputeNode 实例上运行在隔离沙箱环境中的单个短生命周期进程解密。推理引擎通过 Linux 内核安全模块（如 SELinux）与系统服务和宿主系统进程隔离，并且只能在由可信平台模块（TPM）加密的临时磁盘上执行文件系统操作。这保证推理引擎内容在不同启动周期之间不可访问。网络请求被限制在 OpenPCC 路由推理请求所需的端口和地址范围内；诊断或远程调试服务不会暴露任何用户数据。推理引擎运行在安全沙箱中，被封装在带有 TPM 2.0 的可信执行环境（TEE）内，并使用经过加固的计算镜像。任何推理请求被路由到该镜像之前，镜像都必须被证明和验证。

#### 2.1.2 可执行保证

OpenPCC 用户必须能够执行系统提供的安全和隐私约束。OpenPCC ComputeNode 的硬件安全元素必须签署一个证明包，并将该证明包提供给客户端。该证明包包括用于验证计算实例硬件、固件和软件配置的证据工件，其中包括证明正在使用的推理模型与用户请求的模型一致，并且用户发送给推理模型的内容除推理引擎本身外任何参与方都无法访问。

在发出计算请求之前，客户端会验证每个 ComputeNode 提供的证明包。随后客户端可以通过拒绝不满足其标准的 ComputeNode 实例，来执行自己的安全和隐私约束。

#### 2.1.3 无特权运行时访问

系统必须能够通过密码学方式验证没有第三方可以访问敏感用户数据。这些数据包括提示、模型输出，以及推理引擎内部的任何中间数据。该约束决定了 OpenPCC 的证明流程、计算镜像加固方式和端到端协议设计。实现方可以提供一套客户端工具，让用户在给定信任锚的情况下验证这一断言。

OpenPCC 把协议套件中的每个参与方都视为不可信，包括但不限于实现方以及任何第三方云或托管提供商。系统中每个组件都必须能够容忍其依赖组件被攻破。每个组件都应遵循最小权限原则，只能访问完成其单一功能所严格需要的信息和操作。实现方必须尽最大努力裁剪计算实例本身的所有外部接口，例如不允许 SSH 或远程 shell 访问，并且这些措施必须能在 OpenPCC 透明日志中公开可用的计算镜像中验证。通过证明包和透明日志记录，客户端必须能够验证目标 ComputeNode 实例运行时没有特权运行时访问，从而使这也成为可执行保证。

#### 2.1.4 不可定向攻击

不可定向攻击意味着攻击者不能选择性地针对某个用户或某类用户，包括但不限于把用户路由到已被攻破的 ComputeNode。满足不可定向攻击要求会让攻击 OpenPCC 更困难，因为该设计消除了单点故障，并迫使攻击者即使只想针对一个用户，也必须攻破整个系统。

匿名 Credit 系统允许用户按用量付费，同时把真实身份与提现得到的 Credit 及后续发出的推理请求分离。OpenPCC 使用带公共元数据的 RSA 盲签名（RSAPBSSA）标准化这一流程。

为增强用户隐私，OpenPCC 运营方可以提供多租户环境，其中单个物理节点可以服务来自多个用户、跨多个模型的请求。为保证安全，系统会把每个请求放在独立安全沙箱中运行，从而隔离不同租户。此外，系统通过 Oblivious HTTP（OHTTP）中继把调用路由到推理引擎。这保证网络请求在到达推理引擎及返回的路径上同时匿名化并端到端加密。

这些保护结合起来，保证攻击者无法针对任何特定 OpenPCC 用户来破坏其提示和请求隐私。

#### 2.1.5 可验证透明性

ComputeNode 证明流程必须允许客户端验证：系统安全隔离了分配给它的计算环境，并把该环境绑定到安全硬件信任根、信任链和执行环境（TEE + TPM）。有了这种验证，客户端可以相信操作系统镜像、固件和用户态应用保持不可变，并且与公开可审计的容器镜像一致；这些镜像会列在公共透明日志中。

### 2.2 架构概览

在上述目标基础上，可以开始审视 OpenPCC 标准的具体组件。OpenPCC 使用许多 IETF 标准和出版物，包括 HTTP（RFC 2616）、Oblivious HTTP（RFC 9458）、远程证明流程架构 RATS（RFC 9334）等。文中会尽量引用这些标准，实现方应当熟悉它们。

从最高层看，一个 OpenPCC 请求同时保证安全和匿名：客户端直接为一组适当的目标 ComputeNode 加密请求。然后客户端把加密请求发送经过匿名化代理，该代理去除可识别请求元数据；再经过记账代理，该代理确认请求包含未花费的匿名计算 Credit；最后经过服务代理，该代理随机把请求路由到健康的推理引擎。只有在硬件安全元素保证虚拟机不含远程访问或请求日志软件时，推理引擎才能解密请求。经硬件证明的推理引擎随后直接用请求客户端的公钥加密响应，并通过同一代理链返回响应。

OpenPCC 兼容系统会产生完全匿名的推理请求。即使系统中的某个组件被攻破，也没有人能读取请求或把请求关联到特定用户。每个代理组件只读取完成自身任务所需的特定数据，并对自身隐藏所有其他请求数据。ComputeNode 组件只有在可信元素协助下才解密客户端请求，而可信元素保证每个运行中的机器镜像都可以通过公共追加式透明日志审计。

在深入讨论完全私有网络、完全匿名记账、已证明且已验证的安全计算之前，先简要看各组件。

#### 2.2.1 Client

Client 是嵌入用户侧软件的 SDK，包含编码和发送必要 HTTP 请求到 OpenPCC 系统其他组件所需的代码。客户端可以用任何语言编写，并运行在任何架构上。示例客户端包括 Go、Python、JavaScript 和 TypeScript。

#### 2.2.2 AuthBank

AuthBank 服务负责用户身份、认证，以及把用户资金安全支付到预付余额中，客户端稍后可用该余额授权计算请求。AuthBank 服务器把外部资金转换成客户端的 OpenPCC Credit。如果客户端有未使用的 Credit，可以把 OpenPCC Credit 退回 AuthBank，后者再把未用 Credit 转换成后续可用余额。

图 3：OpenPCC 组件架构

AuthBank 是 OpenPCC 系统中唯一把用户身份与其请求联系起来的组件，因为账户和支付都强关联到具体用户身份。因此，客户端与 AuthBank 之间的通信通常只使用标准 HTTP TLS 加密，而不会额外进行匿名化保护。

除了处理用户认证和支付外，AuthBank 还提供 OpenPCC Gateway 的公钥，使客户端能够加密请求，从而让 Relay 运营者无法读取请求内容。

#### 2.2.3 Relay

Relay 是由第三方管理的 HTTP 代理服务器。通过把所有到 Gateway 的流量经由 Relay 路由，OpenPCC 保证 Gateway 永远看不到可识别用户身份的请求元数据。由于 Relay 没有解密其代理请求内容所需的密钥，Relay 运营者也无法查看请求内容。

#### 2.2.4 Gateway

Gateway 是托管服务组件，接收被代理的 OHTTP 请求并移除最外层加密。随后 Gateway 把内部请求转发给目标 OpenPCC 服务，即 BlindBank 或 Router。内部请求还带有另一层加密。

#### 2.2.5 BlindBank

BlindBank 服务管理与临时盲账户绑定、但与真实用户身份断开的 OpenPCC Credit。BlindBank 根据客户端请求分配临时账户、存入 Credit、提取 Credit。按照设计，BlindBank 服务器不保存任何真实用户身份信息。为保护用户身份，发往 BlindBank 服务器的所有流量都经由 Relay，由 Relay 去除请求中的身份信息。

客户端只基于一个很长、不可猜测的账户令牌，在匿名银行中兑换和提取 Credit。BlindBank 位于从知道用户身份的认证服务器提现 Credit 与同计算服务器通信之间。BlindBank 以带公共元数据的 RSA 盲签名（RSAPBSSA）形式向客户端签发 Credit。

#### 2.2.6 Router

Router 服务分发用户推理请求，并消耗 Credit。Router 消耗执行计算所需的 Credit 部分，并向用户返回退款 Credit 包，里面包含用户发送给 Router 的 Credit 包中未使用的剩余部分。ComputeNode 可以包含预期退款 Credit 数额，用来验证 Router 是否签发了正确退款金额。Router 服务器不保存真实用户身份信息，因此向 Router 发出的所有请求都使用 OHTTP。

#### 2.2.7 ComputeNode

ComputeNode 与 Router 通信，为用户提供推理请求服务。ComputeNode 服务是推理请求的最终端点。每个 ComputeNode 的 TPM 会证明该节点上可用的推理引擎和模型。通过在容量允许范围内托管多个推理引擎和模型，ComputeNode 可以进一步保护单个 Compute Request 的匿名性。

### 2.3 完全私有网络

为保护用户隐私，OpenPCC 使用一种密码学方案，既端到端加密用户数据，又隐藏用户与 API 请求之间的关系。协议不仅必须保护与推理引擎交换的提示和响应，还必须保护可能泄露同样敏感信息的侧信道。

OpenPCC 隐私模型防止以下信息泄露：

- 任何推理请求或响应的内容。
- 用户身份与特定推理引擎之间的连接。
- 每个用户的推理请求数量或其他系统使用量。

系统通过组合方法提供保护：匿名授权推理请求，在网络请求中不附带任何用户元数据，并在客户端与服务请求并返回响应的推理引擎之间维持端到端加密。

#### 2.3.1 通过平台 Credit 进行匿名授权

OpenPCC 在路由匿名化之上使用盲签名方案，将 Credit 与真实用户身份断开。用户把这些 Credit 作为安全的不记名令牌来购买计算资源，系统对剩余余额签发退款。这种方法把 Credit 管理转移给用户，并允许用户精细控制何时以及如何花费 Credit；用户还可以在支付之间加入随机延迟，进一步混淆交易。

#### 2.3.2 通过 Oblivious HTTP 实现私有网络请求

OpenPCC 使用 RFC 9458 描述的 Oblivious HTTP，对客户端与除 AuthBank 外的 OpenPCC 服务之间的所有网络流量进行匿名化。OHTTP 防止 OSI 第 1 至第 4 层元数据暴露 API 调用与真实用户身份之间的关联。

OHTTP 需要两个端点：一是 Relay，它像标准 HTTP 代理一样转发加密请求并移除所有可识别请求元数据；二是 Gateway，它接收 Relay 转发的请求并解密其真实内容。为生成匿名请求，客户端使用 Gateway 的公钥加密请求，然后把请求发送给 Relay。Relay 再把请求转发给 Gateway。Relay 由第三方管理，从而把对此组件的信任从 OpenPCC 实现方那里移开，避免实现方成为匿名化方案中的单点故障。

当消息离开 OHTTP Gateway 并到达目标 OpenPCC 服务时，该服务无法把载荷与真实用户身份关联。

图 4：Oblivious HTTP 请求与响应

第三方 OHTTP Relay 提供商在商业上没有动力与 OpenPCC（或任何使用其 OHTTP Relay 的平台）的实现方或开发者串通去匿名化流量。因此，要去匿名化 OHTTP 流量，实际需要同时攻破接收方托管服务和第三方 OHTTP Relay 基础设施。OpenPCC 初始发布时可用的 OHTTP Relay 提供商包括 Fastly、Cloudflare 和 Oblivious.network。

#### 2.3.3 端到端加密

为了保持完整机密性，Gateway 和 Router 组件不能解密或查看推理请求本身。为满足这一要求，客户端和计算节点会创建另一层加密：通过 HPKE 派生会话密钥。客户端使用 TPM 中某个密钥的公有部分，即 Request Encryption Key（REK），以及客户端密钥的私有部分派生会话密钥。计算实例使用 TPM 中的 Attestation Key（AK）证明 REK。AK 和 REK 都包含在计算实例提供给用户的证明包中。使用 REK 和派生会话密钥保证没有中间方能够解密最内层内容，只有用户客户端和计算实例可以解密推理请求或响应内容。

推理请求被编码为 BHTTP，并使用每请求随机生成的 Data Encryption Key（DEK）加密。这种加密使用与 HPKE 兼容的独立 AEAD 实例。随后客户端使用 HPKE 和同一 AEAD 算法的新实例，为每个候选节点的公共 REK 加密 DEK，从而为每个候选 ComputeNode 生成一个封装密钥。客户端保留这些 HPKE 上下文，之后用它们解密响应。

Router 把这些封装密钥连同加密后的用户请求转发给它选择用于处理请求的候选 ComputeNode。ComputeNode 收到 Router 发来的加密请求后，使用其 TPM 中的私有 REK，通过 HPKE 解密 DEK。随后 ComputeNode 使用 DEK 解密用户请求，解码并验证该请求，然后分发给推理引擎。

推理引擎使用 BHTTP 编码响应，并用从 HPKE 上下文派生出的密钥加密。ComputeNode 在返回给客户端的响应中，把自身身份加入响应元数据。客户端收到响应后，定位用于加密 DEK 的 HPKE 上下文，并把它与响应元数据中的身份匹配。然后客户端从该 HPKE 上下文派生响应加密密钥，用该密钥解密并解码响应，再呈现给用户。

### 2.4 匿名记账

OpenPCC 系统使用按用量付费模型向用户收费。它通过内部货币系统实现这一模型：用户购买令牌并把它们存入匿名银行账户。为了购买推理请求，用户从银行提取 Credit，并把这些 Credit 花在推理上。如果用户有未使用 Credit，系统会退款，用户也可以把这些 Credit 兑换回现实世界资金。

#### 2.4.1 银行流程

Credit 是 OpenPCC 平台内货币。每个 Credit 包含两部分：私有组件和公共元数据。公共元数据编码 Credit 的价值，私有组件包含 nonce 和量化时间戳。nonce 保证每个 Credit 唯一，时间戳限制 Credit 生命周期。OpenPCC 维护一个已使用 nonce 的集中记录，用于跟踪用户何时兑换 Credit。有限生命周期避免系统无限期保存所有 nonce。每个 Credit 以浮点数表示其价值，范围为 0 到 33,285,996,544（31 × 2^30），并且可以在不超过 6.25% 相对误差的情况下表示该范围内任意数。

在标准盲签名过程中，签名者不知道自己签署的内容。为解决这一限制，OpenPCC 使用带公共元数据的 RSA 盲签名（RSAPBSSA）方案，使签名者可以在签名中公开编码某些数据。

在该签名过程中，用户先把 Credit 盲化，再发送给相关服务器签名。服务器返回已盲化且已签名的 Credit 后，用户再去盲化。去盲化后的 Credit 包含一个可由货币公钥验证的签名，但没人能把该已签名 Credit 与服务器签署过的原始盲化 Credit 关联起来。公共元数据扩展（RSAPBSSA）允许 Credit 包含与之关联的未盲化价值。

完整银行流程的时序图说明了该过程。QT 表示量化时间，即四舍五入到最近小时的时间戳，用于降低客户端被识别风险；nonce 是客户端生成的一次性随机值。

#### 2.4.2 花费与退款流程

花费 Credit 时，用户先选择一次计算的最大花费，并提供相应价值的 Credit。系统执行推理时，把可用 Credit 上限限制为用户提供的价值，并把未使用余额以 Credit 形式退还给用户。返回的 Credit 会经过量化，以减少退款暴露的信息。用户对返回的 Credit 去盲化，并在 BlindBank 中把它兑换成盲 Credit 后再存入。

退款金额会使客户端暴露于时间攻击。因此，在去盲化 Credit 后，客户端应先延迟一段时间再把退款存入账户。OpenPCC 在客户端工具中包含支持该行为的机制。

图 5：完整银行流程

#### 2.4.3 隐私考虑

OpenPCC 的首要目标是提供可证明的机密计算。这也必然扩展到货币系统。OpenPCC 使用匿名化货币模型，并让 OHTTP 介入所有路径，以保证用户隐私。OpenPCC 货币系统防止攻击者（包括内部威胁）通过关联以下信息来去匿名化交易：

1. 某笔交易与用户账户。
2. 某个用户与某个推理引擎。
3. 某个用户与某个提示。
4. 某个用户与某个已分配计算资源。

为满足这些约束，先看一个朴素银行系统中的潜在侧信道。

提现资金：当用户向 AuthBank 服务发出提现请求时，系统不需要对 AuthBank 服务器隐藏用户身份，因为 AuthBank 必须知道用户身份才能发放请求的资金。但是，当 AuthBank 服务提现并向用户返回 Credit 时，它必须匿名化已签发的 Credit 包，使其作为已分配 Credit 的匿名不记名令牌。OpenPCC 使用 RSA 盲签名实现这一点。

存入 Credit：当用户把 Credit 存入内部银行服务时，BlindBank 服务不能把匿名银行账户与真实用户身份关联起来。为此，客户端使用 OHTTP 去除发往 BlindBank 请求中的所有可识别元数据。此外，系统给每个匿名银行账户分配随机假名标识，用户可以生成临时银行账户来隔离不同交易。

提取 Credit：当用户从内部银行服务提取 Credit 时，系统把该交易与用户存放资金的临时账户假名绑定，并通过 OHTTP 执行该交易。BlindBank 服务使用 RSA 盲签名向用户签发 Credit 包，使 Credit 包与账户假名脱钩。

请求推理：当用户发出推理请求时，会通过 OHTTP 把提取出的 Credit 包和推理请求参数（请求的推理引擎、提示等）发送给 Router 服务。Router 把请求分发给所选推理引擎，并收集结果及使用的计算资源量。随后系统从提交的 Credit 包中扣除计算成本，应用随机舍入，并把结果和退款返回给用户。

弱侧信道：该匿名化方案缓解侧信道泄露，理想情况下可以容忍除一个组件外所有组件被攻破。实践中，如果客户端不注意 API 调用时间和 Credit 分配，某些组件成对被攻破时可能暴露特定信息。若客户端钱包行为良好，并且 OpenPCC 网络流量足够，这些弱点不应发生。

- AuthBank 与 BlindBank 同时被观察时，有两个潜在侧信道：
  - 时间：关联从 AuthBank 提现资金到存入 BlindBank 的时间，可以把真实用户身份连接到账户假名。
  - 资金：关联从 AuthBank 提现和存入 BlindBank 的精确资金量，也可能揭示连接。
- BlindBank 与 Router 同时被观察时，也有两个潜在侧信道：
  - 时间：关联从 BlindBank 提取 Credit 到向 Router 提交推理请求的时间，可以把计算请求连接到银行假名。
  - Credit：关联从 BlindBank 提取并提交给 Router 的精确 Credit 数量，也可能揭示连接。

Credit 的量化方案降低了跨参与方关联的风险，因为 Credit 花费落在更小的取值分布中。此外，这些侧信道泄露需要同时攻破两个或更多 OpenPCC 服务才能把操作与用户身份关联起来，因此显著降低了用户去匿名化风险。

客户端钱包：客户端钱包直接持有 Credit，并维护对 BlindBank 中假名账户的引用。钱包通过引入延迟并利用 BlindBank 的匿名保护，最小化时间与关联攻击；钱包通过 OHTTP 访问 BlindBank。如有需要，客户端可以使用本地管理的钱包来存储 Credit 并保持匿名。

钱包流程如下：

1. 客户端从 AuthBank 服务器取回足够 Credit，以覆盖预期数量 N 个默认大小请求。
2. 客户端等待一个随机时间段，以隐藏该认证 Credit 的来源。
3. 客户端把认证 Credit 存入新的 BlindBank 账户。
4. 客户端从该 BlindBank 账户中提取 N 个默认大小 Credit，等待随机时间后，使它们可供使用。

客户端在 BlindBank 兑换退款 Credit，然后等待随机时间，再把它们存入新的盲账户。客户端管理假名账户用于：

1. 当某账户持有的 Credit 超过设定上限时，把多余 Credit 返回 AuthBank。
2. 把 Credit 不足的账户合并到一个新的账户中。

为降低关联性，客户端向每个假名账户存入一个或多个 Credit，然后提取一个或多个 Credit，直到该账户为空；之后该账户不得复用。

### 2.5 已证明的安全计算

在 OpenPCC 中，每个安全 ComputeNode 都把推理引擎封装在经过加固的虚拟机内，该虚拟机位于绑定到 TPM 的可信执行环境（TEE）中。OpenPCC 明确信任通过 TPM、SecureBoot 或 TEE 接收的秘密或工件，并且这些工件只有在系统通过各自信任链验证后，才形成 OpenPCC 的可信计算基（TCB）。

本文深入描述一种 OpenPCC ComputeNode 实现，名为 Confident-Compute。该镜像实现了作者认为 OpenPCC 兼容 ComputeNode 所需的所有加固步骤，并应用额外加固步骤来执行纵深防御原则。

需要注意的是，按照设计，任何 OpenPCC 标准实现方都可以创建自己的 ComputeNode，只要遵循本文定义的协议即可。它可以提供不同工作负载或不同安全保证。本文后续讨论 ComputeNode 时，会尽量区分 Confident-Compute 实现与普通 OpenPCC 兼容 ComputeNode 的期望。

Confident-Compute 使用经过大量修改的 Linux 基础镜像，通过安全加固使文件系统关键部分不可变，并保护敏感用户数据。镜像构建后，系统会把加固后的 Confident-Compute 镜像签名和安全元数据上传到公共透明日志，以便用户检查并验证每个镜像的完整性和内容。所有 ComputeNode 实例都必须包含以下加固元素：

- 可信执行环境（TEE）：Intel TDX 和 AMD SEV-SNP 的 Confident-Compute 实例都使用硬件安全模块来加密内存、防御硬件侧信道，并为硬件证明提供信任锚。
- 可信平台模块（TPM）2.0：所有 Confident-Compute 实例都有一个关联的临时虚拟 TPM，用于持有 OpenPCC 使用的密钥材料、签署证明包以证明端点安全、验证 SecureBoot 流程正确性，并提供硬件真随机数生成器（TRNG）。
- 不可变文件系统：Confident-Compute 包含不可变的 bootloader 和根文件系统，系统会在运行时证明它们。这使客户端可以通过证明流程验证 ComputeNode 实例内容，并把验证链连接到 OpenPCC 透明日志中的镜像清单条目。

图 6：OpenPCC 可信计算基组件

#### 2.5.1 可信执行环境

Confident-Compute 实例依赖 TEE 与 TPM 2.0 组合。TEE 为 RAM 中的数据提供透明加密，增加硬件安全功能，并包含一种允许客户端验证 TEE 安全性的证明机制。在 AMD 机器上，实例使用 Secure Encrypted Virtualization-Secure Nested Paging（SEV-SNP）。在 Intel 机器上，实例使用 Trust Domain Extensions（TDX）。

#### 2.5.2 多租户隔离

Confident-Compute 建议推理引擎采用多租户模式。这意味着单个推理引擎可以运行在单个加固后的 Confident-Compute 实例上，并托管任意数量的客户端推理查询。该设置带来若干潜在隐私和安全问题，Confident-Compute 通过特定设计考量来解决。

Confident-Compute 和 OpenPCC 支持多种推理引擎，同时明确隔离每个引擎，并尽量减少每个引擎可执行的操作。Confident-Compute 大量使用 Linux 内核安全模块，如 SELinux、dm-verity 和 dm-crypt，来隔离进程级操作。OpenPCC 客户端证明工具允许用户验证所有这些加固步骤。

#### 2.5.3 一般安全考虑

以多租户方式运行会扩大推理引擎攻击面，因为某个用户造成的攻破可能影响同一推理引擎的其他用户。为此，作者投入大量精力加固 Confident-Compute 实例，限制任何 OpenPCC 组件或第三方推理引擎关键漏洞的“爆炸半径”。Confident-Compute 为每个计算 worker 实例提供文件系统沙箱、进程级文件系统访问控制、不可变根文件系统以及严格网络控制。所有这些约束都会被证明，用户可通过透明日志中公开的计算镜像验证。

#### 2.5.4 加固步骤

Confident-Compute 实施纵深防御方法，通过分层安全控制限制任何单个组件被攻破的影响。每个实例的安全建立在硬件安全模块和密码学信任链之上，确保系统数据和用户数据的安全与机密性。

Confident-Compute 对 Ubuntu 22.04 基础镜像进行大量修改：加入相关 Linux 内核安全模块，对根文件系统和 bootloader 文件系统做完整性保护，精简用户态工具以减少攻击面，应用网络防火墙控制，并把所有修改绑定到 TPM 的平台配置寄存器（PCR）。把所有修改扩展到 TPM 的 PCR 后，客户端就能以链接到 TPM 信任根的方式，通过密码学验证每项系统修改。

修改从 bootloader 阶段开始。dm-verity 内核模块保护 UEFI 和 GRUB bootloader 的完整性。dm-verity 还把 bootloader 分区 Merkle 树的根哈希追加到 PCR 8，并显示在 Linux 内核命令行中。UEFI bootloader 介导 SecureBoot 流程，系统把 SecureBoot 状态扩展到 PCR 7。

随后，构建过程修改默认内核配置。构建修改 initramfs 镜像，即引导切换到根文件系统的早期内核，使其包含自定义模块，用于下载并完整性检查为 ComputeNode 实例选择的推理模型，并把模型摘要扩展到 PCR 12。构建还把一个临时、加密的临时文件系统绑定到 TPM，用作 /var 分区，保存推理引擎运行时缓存。系统通过终止 TPM 持有的 LUKS key slot，阻止不同启动周期之间访问该分区。

图 7：可信执行环境

镜像切换到根文件系统和主内核镜像后，SELinux 隔离 OpenPCC 系统服务，ufw 建立并执行网络防火墙控制。二者共同防止 OpenPCC 服务和推理引擎执行系统运行不明确需要的网络操作。

整体来看，TEE（TDX、SEV-SNP）和 NVIDIA GPU 的安全硬件元素把证明链补全到 TPM，将所有操作系统修改绑定到证明包。任何请求该 ComputeNode 实例推理的客户端都可验证该证明包。图中矩形表示逻辑组件分组，按权限从高到低排列。红线表示证明链中的链接，绿线表示一个组件直接保护另一个组件完整性。

SecureBoot：每个云提供商的 SecureBoot 流程保护 Confident-Compute 镜像的启动链，包括 UEFI bootloader、GRUB bootloader 和 Linux 内核。系统在启动过程中记录 SecureBoot 测量值，并把它们扩展到分配的 TPM 平台配置寄存器（PCR）；启动后会对这些 PCR 进行证明。bootloader 测量值还会使用各云提供商的 Measured Boot 变体进行完整性保护，用于评估 PCR bank 内容是否偏离。bootloader 镜像本身也通过 dm-verity Linux 内核安全模块进行完整性保护和证明。

dm-verity：dm-verity 通过为块设备计算 Merkle 树（单向函数树）来提供块设备完整性检查，并在运行时使用该数据结构检查被访问数据。如果系统发现只读扇区不符合 dm-verity Merkle 树中存储的哈希，dm-verity 会把该块标记为损坏，并可选择在损坏时 panic 或重启。

Confident-Compute 使用 dm-verity 使 UEFI bootloader、GRUB bootloader、根文件系统和 OpenPCC 工具分区（/opt）只读且不可变。构建过程中，系统修改基础镜像分区布局，加入 dm-verity 元分区以保存每个不可变分区的 Merkle 树，并把每棵 Merkle 树的根摘要追加到内核命令行。例外是 GRUB bootloader 分区，构建过程会把 Merkle 根摘要写到分区布局本身，因为 GRUB bootloader 分区持有内核命令行。

启动时，系统把这些摘要扩展到 UEFI 事件日志，由 TPM 消费并扩展到 TPM PCR。UEFI 事件日志与 PCR 哈希链构成最终证明包中的证明工件，使客户端能够验证不可变分区内容与透明日志匹配。

dm-crypt + dm-integrity：dm-crypt 是作用于块设备的磁盘加密内核模块。Confident-Compute 使用 LUKS 把运行时沙箱的读写分区 /home 和 /var 绑定到 dm-crypt。

dm-integrity 是 dm-crypt 的扩展，会给每个 dm-crypt 块添加 HMAC，使数据可以被检查是否损坏，而不是在损坏时把垃圾数据返回给调用者。

dm-crypt 与 dm-integrity 允许 Confident-Compute 安全提供文件系统的读写部分，用于保存推理缓存和临时文件。启动过程把这些特殊分区绑定到分配的 TPM 并重新加密，因此当镜像关闭、TPM 被释放并终止后，包括 Confident Security 团队在内的任何人都完全无法访问它们。由于它们会被重新加密，其初始内容会被忽略，不构成攻击向量。

SELinux：SELinux 用于对镜像进行细粒度访问控制，只允许 /opt 分区中的二进制文件（即 OpenPCC 工具）执行被许可操作。背景上，SELinux 是一种加固内核子系统，在计算环境中执行强制访问控制（MAC）。典型 Linux 操作系统使用自主访问控制（DAC）保护文件和进程。在 DAC 下，文件访问由所有者和权限位控制（owner:group:all 的读、写、执行权限），这些权限可以在 ls -l 输出中看到。这种安全模型可以被任何拥有常见 cap_override_dac 能力的 root 进程绕过。因此，一个被攻破的 root 进程可以自由转向检查整个系统，包括检查推理引擎的进程空间映射、附加调试器、监听通信 socket 或创建 core dump，从而危及安全环境。

相比之下，在 MAC 下，SELinux 在内核层执行基于策略的限制。未被已加载策略明确允许的系统调用会被阻止。根据策略模式，被拒绝的操作要么只记录而不强制执行（permissive mode），要么立即返回“permission denied”（enforcing mode）。

图 8：SELinux 系统调用过滤

OpenPCC 选择 SELinux，而不是 AppArmor、KVM、Docker 容器化等其他加固或隔离方式，是因为 SELinux 提供整体系统级加固，不给高级进程留下免疫例外。AppArmor 不是系统范围限制，而是按二进制文件限制。在 KVM/Docker 环境下，越来越难保证宿主系统不能检查计算引擎内部。

Confident-Compute 使用 SELinux 保证进程隔离，并限制加载的推理引擎能力，确保推理引擎用户只能访问选定可执行文件。Confident-Compute 中允许的权限基于审计流程确定：先在审计模式运行镜像，收集产生的 SELinux 记录，转换为允许列表，再生成适当策略并纳入计算镜像，使策略不可变。该策略阻止管理员/root 特权用户访问计算引擎，并保护计算资产免受内部高权限威胁。

作者向 SELinux Project 参考策略添加了额外 SELinux 类型，以进一步加固 Confident-Compute 工具，应对后文“安全考虑”中讨论的威胁。新类型包括 confident_config_t、confident_exec_t 和 confident_internal_exec_t。启动期间，init 进程域转换到 confident_exec_t，从而配置程序选项、模型和云元数据信息。随后该进程转换到 confident_internal_exec_t，用于工作负载、TPM 功能和 TLS 终止。这种额外缓冲的域专用策略只允许运行推理程序所明确需要的内容，同时确保 init 进程必须经过 confident_exec_t。如果 init_t 特权进程被攻破，进入 confident_internal_exec_t 域的攻击面也被限制在转换程序上。

图 9 展示了 SELinux 域转换路径：从 init systemctl 服务初始化到 tpm compute_boot 二进制执行。该域转换工作流也会复用于 router_com 进程。

SELinux 策略授予的具体计算加固包括：

- 端口绑定限制：防止非特权进程绑定到推理引擎 socket。
- 目录访问控制：防止特权 shell 访问 /opt/ OpenPCC 工具目录。
- Ptrace 与信号保护：阻止进程间 tracing 和交互。
- 云配置沙箱：阻止脚本通过 /etc/shadow 或 authorized_keys 修改账户。

操作系统修改：Confident-Compute ComputeNode 操作系统镜像是 Ubuntu 22.04 LTS 的大幅修改版本，具有不可变根文件系统、限制性防火墙规则、强 SELinux 保护，以及临时密码学和无状态计算技术，用于保证用户数据隐私。选择 Ubuntu 22.04 作为基础镜像，是因为它对 NVIDIA 驱动有一流支持。Confident-Compute 打包并启用多个安全控制，同时禁用主线 Linux 内核和 Ubuntu LTS 中非必要包。具体包括：

- 最小化系统镜像，以缩小 SBOM，并裁剪不必要二进制、服务和配置。
- 使用 dm-verity、dm-crypt、dm-integrity 加固内核和文件系统。
- 实现只读、不可变根分区（/），保证系统二进制、服务和配置不可变。
- 实现只读、不可变启动分区（/boot 和 /boot/efi），保证 GRUB 与 UEFI bootloader 不可变。
- 实现只读、不可变 OpenPCC 工具分区（/opt），保证 OpenPCC 二进制不可变。
- 实现读写、临时的 /home 和 /var 分区，并使用绑定到 TPM 的 key slot 加密；确保临时文件和模型缓存一旦 TPM 被垃圾回收就不可访问。
- 实现只读、临时的模型 ramdisk；在保持性能的同时保证模型权重被加密（通过 TEE 保护）。
- 修改 Linux 内核命令行，包括 dm-verity 根哈希、版本信息和加固参数；内核命令行参数被扩展到 TPM PCR 8，使用户可以对照 Sigstore 透明日志验证内容。
- 使用 ufw 实现默认拒绝防火墙规则，只允许 OpenPCC 必需的、受限 CIDR 范围内的网络操作。
- 移除云提供商的远程串口控制台访问。
- 禁用 ssh。
- 禁用 Linux 内核救援 shell。
- 应用 lockdown、landlock 和 Yama 内核安全模块。

所有文件系统内容都可以通过检查 Sigstore 透明日志中的 OS 镜像进行外部审计。

文件系统修改：Confident-Compute 镜像对基础文件系统应用了多项加固。首先，根文件系统、UEFI bootloader 分区和 GRUB bootloader 分区使用 dm-verity 保持不可变并受完整性保护。dm-verity 根哈希被扩展到 TPM PCR 5 和 PCR 8，并链接回 OpenPCC 透明日志供客户端验证。此外，推理模型在早期启动阶段（initramfs）下载到 RAM disk，模型摘要被扩展到 PCR 12，并链接回透明日志以供验证。注意，ramdisk 在 TEE 内被加密。

透明日志中记录的 dm-verity 保护分区允许 ComputeNode 对文件系统这些部分的不可变内容进行证明。公开可用的计算镜像连同相应 dm-verity 根哈希被记录到透明日志，使任何人都能独立审计文件系统内容的正确性和计算镜像自身完整性。当验证 ComputeNode 的证明结果时，客户端检查两点：其一，证明包是否完整并链接到 TEE 与 TPM 中硬件信任根；其二，通过验证证明包证据与透明日志记录等价，检查证明包内容完整性。这样可以保证：证明结果由有效计算实例生成，并链接到带可信证书的安全硬件 enclave；安全 enclave 内容等价于 OpenPCC 系统最新发布版本，并链接到 OpenPCC 透明日志公钥。

换句话说，如果攻击者想破坏 OpenPCC ComputeNode 的不可变内容，即基础系统镜像和 OpenPCC 系统服务，就必须要么破坏 OpenPCC 透明日志公钥基础设施，追加无效文件系统摘要并篡改部署到 ComputeNode 的基础镜像；要么破坏 Linux 内核安全模块（dm-verity、SELinux），在不偏离透明日志内容的情况下破坏不可变文件系统。前者可通过严格密钥管理和过期机制缓解，后者可通过监控 CVE、定期重新部署 Confident-Compute 与 OpenPCC 相关基础设施，并在部署前离线完成所有补丁来缓解。

Confident-Compute 还使用两个通过 dm-crypt 绑定到 TPM 的密钥加密的临时分区（/home 和 /var）。这些分区保存推理引擎和系统服务生成的缓存及其他临时文件。当计算实例首次启动时，这些分区会使用临时 TPM 重新加密和重新换密钥。这保证机器重启后，由于 TPM 在实例关闭时终止，这些分区不可访问。

图 10：文件系统布局与透明日志绑定

OS 启动序列：当计算实例首次启动时，会在 initramfs 中执行一系列早期启动例程：

- 使用内核命令行提供的根哈希以及分区表提供的哈希挂载不可变文件系统。
- 重新加密 /home 和 /var 分区，并把它们绑定到临时 TPM。
- 下载推理模型权重，并把它们扩展到 TPM 的 PCR 12 以供证明。

图 11：启动与证明相关流程

证明和验证镜像：加固后的 Confident-Compute 镜像在 OpenPCC 证明过程中非常重要。当客户端验证 ComputeNode 提供的证明包时，镜像清单会被纳入验证流程。该清单包括镜像摘要、内核命令行参数和镜像的 GUID 分区表。这些字段验证：

1. 文件系统不可变分区，使客户端能够把文件系统内容验证为 Merkle 根哈希。
2. 镜像构建过程中使用的加固配置参数。
3. 镜像构建每个阶段使用的 git commit 哈希。

综合这些字段以及 TPM 和 TEE 证据包，客户端可以确信 ComputeNode 正在运行真实的 Confident-Compute 镜像，并且该镜像在部署流程任何阶段都未被篡改。

调试 Confident-Compute 镜像：加固步骤本身以及其设计目的，都会导致生产环境中的远程监控和调试受到严格限制。用于调试非生产镜像的构建参数也包含在追加到透明日志的 Confident-Compute 镜像清单中，因此用户可以验证这些镜像未在生产中使用。

软件工具：Confident-Compute 镜像以 source-available 方式提供，单个计算镜像版本会发布到受管 OpenPCC 透明日志，用于证明与验证例程。

自定义 Packer 工作流为各硬件提供商（GCP、Azure、裸金属）构建镜像，然后把所有镜像发布到镜像仓库和透明日志。任何人都可以下载镜像并检查构建流程源代码，以验证其加固修改的正确性。

#### 2.5.5 证明与验证

完整 OpenPCC 证明流程允许客户端验证：第一，计算环境被安全隔离；第二，这些环境被绑定到安全硬件和执行环境（TEE + TPM），并具有可验证信任链；第三，从固件到用户态应用的操作系统镜像不可变，并且与 OpenPCC 透明日志中公开可审计签名和安全元数据对应的镜像等价。OpenPCC 服务必须在路由客户端 Compute Request 之前向每个客户端提供证明结果，使客户端能够验证链接到相应信任根的声明。

证明系统使用“passport”模型，即 Attester 预先验证一个证明包，然后把它提供给用户验证。选择该模型是为了让客户端可以在给定使用窗口内一次性验证证明包。有效加固 ComputeNode 实例的要求保证 ComputeNode 实例在生成证明结果之后不能偏离证明结果内容。为防止旧的或已失效证明包被复用，OpenPCC Client 和 ComputeNode 利用 TPM 机制，包括 TPM Policy session，安全地让 passport 过期。

信任根：OpenPCC 证明结果中的声明会链接回特定信任根。这些链使安全硬件元素和透明日志内容能够与对应被证明证据进行密码学绑定。当客户端验证某个证据时，会验证声明正确性，并验证其与给定信任根的密码学绑定。验证一个证明声明到信任根所需的所有信息，都必须包含在透明日志、客户端验证例程或证明结果本身中。

图 12：用于计算证明的安全硬件元素。圆角矩形表示信任域，包括 TPM、TEE 和第三方信任来源。红色虚线表示某个工件由其依赖组件证明。黑色虚线表示安全硬件元素连接。绿色实线表示在一种证明证据类型中的组合关系。

机密计算：无论基础设施提供商是谁，计算环境都必须分配 TPM 2.0、TEE，以及处于 Confidential Computing 模式的 NVIDIA GPU。OpenPCC 支持任何能够签发证明结果的 TEE；当前实现支持 Intel TDX 和 AMD SEV-SNP。当计算引擎实例化且虚拟机启动时，ComputeNode 实例会收集签名后的证明报告，证明 TPM、TEE 和 GPU 共址，并由 TPM 签署所有证明报告。

操作系统镜像包括 UEFI bootloader、GRUB 启动分区和根文件系统的不可变文件系统。dm-verity Linux 内核模块保护这些不可变文件系统分区，使 OpenPCC 能够在 Linux 内核命令行中加入文件系统摘要，并利用每个不可变分区的 Merkle 树在运行时检测损坏。内核命令行中的摘要会扩展到 TPM 的 PCR；PCR 是追加式记录，并包含在每个私有计算环境的最终证明包中。

透明日志：OpenPCC 透明日志包含验证完整证据包所需的全部工件，使客户端可以验证证明结果。OpenPCC 客户端必须具有证明验证例程，用于验证所呈现的证据包，包括与透明日志对照检查。

证据类型：OpenPCC 规范定义了若干标准证据类型，由以下一个或多个密钥签名：

- Attestation Key（AK）：TPM 用来证明驻留在 TPM 内密钥的非对称签名密钥。
- Endorsement Key（EK）：用于背书 AK 的非对称签名密钥。
- Data Encryption Key（DEK）：用于加密推理提示和输出的对称密钥。
- Request Encryption Key（REK）：驻留在每个 ComputeNode TPM 上，用于加密每个推理请求所用 DEK 的密钥。

要产生有效结果，任何证明都必须包含以下证据包。

表 1：有效证明结果所需的最小证据

| 证明对象 | 包名 | 说明 |
|---|---|---|
| REK 在 TPM 中存在 | CerifyRekCreation | 证明 ComputeNode 实例启动并初始化 TPM 时生成的 REK 绑定到该计算实例的 TPM，并由驻留在 TPM 上的 AK 签名。 |
| 任意 TPM 公钥存在 | TpmtPublic | 证明给定 TPM 上存在某个任意 TPM 公钥。OpenPCC 要求使用该证据类型来证明密钥仅存在于 TPM 上。 |
| TPM 上 AK 对 REK 的背书 | AkTpmtPublic | 用于裸金属 VM，此时云提供的 AK 不可用。允许客户端验证在 SVSM 实现中生成的 AK 背书层级。 |
| Google Cloud 上 TPM 的 AK 证书 | GceAkCertificate + GceAkIntermediateCertificate | 证明 Google Cloud 实例上 TPM 中的 AK，并与中间证书一起证明完整 AK 证书链直到 TPM 信任根。 |
| Azure 上 TPM 的 AK 证书 | AzureAkCertificate | 用于 Azure 云配置，证明 Azure 实例上 TPM 中的 AK，并用于证明 AK 证书链。 |
| TEE 存在（AMD） | SevSnpReport + SevSnpExtendedReport | 用于 AMD SEV-SNP。包含客户端 nonce，由硬件信任根签名，并通过查询 AMD 信任机构验证。ExtendedReport 对裸金属实例包含两个字段，需检查它由 SVSM 生成并等于 ReportData 字段。 |
| TEE 存在（Intel） | TdxReport + TdxCollateral | 用于 Intel 环境，Intel TDX 对 TEE 进行证明；结合 TdxCollateral，可证明完整 TDX 环境直到 CPU 信任根。 |
| 安全 GPU 存在 | NvidiaEta + NvidiaCCIntermediateCertificate | NVIDIA Confidential Computing 环境使用 NV Remote Attestation Service，并与 NVIDIA 中间证书一起证明完整 NVIDIA 证书链。 |
| TPM PCR quote，由 TPM 的 AK 签名 | TpmQuote | 来自 TPM PCR bank 的 quote，由相关 AK 签名。这些值会与 ImageSigstoreBundle 内容交叉引用，以断言 PCR bank 正确性和计算镜像启动流程完整性。 |
| UEFI 事件日志，扩展到 TPM PCR | EventLog | 完整 UEFI bootloader 事件表，由 TPM 记录并扩展到 TPM PCR bank。相关 PCR 的哈希链会被重放以断言正确性。内核命令行、GUID 分区表和 SecureBoot 状态证明加固计算环境正确性，客户端可对照透明日志验证。 |
| ComputeNode 镜像清单，链接到透明日志记录 | ImageSigstoreBundle | 包含透明日志的最新内容。该证据支持交叉验证其他证据类型内容，包括 EventLog、TpmQuote、OpenPCC 证书以及计算镜像文件系统中的每个不可变分区。 |

图 13：用于验证的 TpmQuote 组件

OpenPCC 操作应验证以下 PCR 值：

- PCR 0：核心系统固件可执行代码。
- PCR 1：核心系统固件数据/宿主平台配置，通常包含序列号和型号。
- PCR 2：扩展或可插拔可执行代码，包括可插拔硬件上的 option ROM。
- PCR 3：扩展或可插拔固件数据，包括可插拔硬件信息。
- PCR 4：bootloader 和额外驱动，包括由 bootloader 加载的二进制和扩展。
- PCR 5：GPT/分区表。GUID 分区表包含版本信息和不可变 GRUB bootloader 分区的 dm-verity 根哈希。
- PCR 7：SecureBoot 状态。
- PCR 8：命令和内核命令行。内核命令行包含所有不可变文件系统分区的 dm-verity 根哈希，以及镜像加固设置和版本信息。
- PCR 12：推理模型摘要，由公开可用的 OpenPCC initramfs 模块在早期启动流程中扩展。

图 13 展示了与 PCR 扩展相关的启动链。任何组件修改，例如核心固件版本或硬件配置，都会改变 PCR bank 的哈希链。TpmQuote 客户端验证例程必须适应这些变化。希望对 TpmQuote 中反映的 PCR 哈希链实现额外检查的用户，可以扩展 OpenPCC 客户端参考实现，对 UEFI 事件日志施加额外约束。此外，OpenPCC 的替代实现可以向 PCR bank 扩展额外内容，只要这些内容完全反映在该变体的 TpmQuote 验证例程中。

验证例程：当用户希望发起推理请求时，其客户端首先为目标计算资源获取证明包。Router 把证明包转发给客户端。注意，证明结果在 ComputeNode 实例初始化时生成。随后用户使用 OpenPCC 客户端中包含且可审计的验证例程验证证明包。

由于远程证明涉及计算环境中的许多不同且经常相互连接的元素，该流程是模块化的。不同硬件和软件配置根据所提供证据走略有差异的验证路径，最终产生客户端将评估的验证结果。

图 14：用于验证的 TpmQuote 组件

模块化验证设计：为使 OpenPCC 成为完全开放且可扩展的平台，它支持可扩展、即插即用的客户端验证例程集成。也就是说，任何人都可以 fork 或 patch OpenPCC 客户端参考实现，以加入额外或替代验证例程。

任何用户都可以为希望检查 OpenPCC ComputeNode 证明结果额外或替代属性的客户端，加固或放宽验证例程。例如，实现方可以扩展验证例程，对 UEFI 事件表内容进行更严格检查，限制客户端只批准使用特定硬件配置的 ComputeNode 实例。

该设计选择也允许替代托管服务进行联合，并支持 Confident-Compute ComputeNode 参考实现的变体。唯一注意点是，联合中的所有参与方都必须准确标记其证据类型，并向所有成员客户端提供验证例程，以防命名空间冲突和客户端验证例程分歧。

到信任根的密码学绑定：所有证据类型最终都绑定到以下之一：

1. OpenPCC 透明日志。
2. 第三方云提供商或互联网公钥基础设施。
3. 硬件信任根。

图 14 映射了所有证据类型及其反映的中间工件之间的组合和证明关系。

每个信任根的绑定都提供一条路径，用于把每个单独声明验证回外部管理的信任来源，最终绑定到硬件组件或 OpenPCC 透明日志。这样，在验证某条具体证据时，客户端不必信任任何专有代码或黑盒组件；所有声明都链接回第三方信任根或 OpenPCC 参考实现提供的开源验证例程。

若想攻破任一单独证据，攻击者需要攻破该证据所使用的第三方信任根或安全硬件元素的 PKI。总体而言，这种攻破要求对证明包中每个相关证据都发起难以实现的攻击，因为任何一个失败都会使证明结果失效，客户端会拒绝它。

图 15

### 2.6 安全考虑

OpenPCC 标准即使在系统单个组件被攻破的情况下，也能向最终用户提供隐私和安全。本节考察可能导致组件被攻破的几种机制，并描述标准要求的具体缓解策略。

#### 2.6.1 供应链提供商

OpenPCC 系统的信任保证锚定在通常由第三方托管环境提供的安全硬件元素中。OpenPCC 实现方应持续监控安全元素密钥材料泄露公告，并可使用远程证明机制处理证书撤销和更新。

表 2：供应链威胁与补救

| 威胁场景 | 细节 | 缓解与补救 |
|---|---|---|
| PKI 被攻破 | 根证书或中间证书被攻破，导致可未授权签发证书或签署恶意代码。 | OpenPCC 要求 TPM 2.0 与 TEE 共址。如果二者之一的证书链被攻破，客户端应参考 TEE 提供的远程证明例程，以及透明日志中的已知可信值，缓解复合 PKI 失败风险。TPM 使用的 AK 和 EK 应包含在透明日志中。 |
| 不可修补硬件漏洞 | 只读内存区域中存在可利用漏洞，可被用于访问内存空间或在 OpenPCC 系统中执行未授权代码。 | 实现方应主动监控硬件级漏洞，定期审查供应链提供商以确保符合 CVE 公告。OpenPCC 实现应维护硬件/固件配置的透明日志记录，在推理开始前由客户端验证。 |
| 软件供应链漏洞或被攻破 | 软件供应链中的漏洞或攻破可能导致易受攻击或恶意代码插入 OpenPCC 依赖链。 | 实现方应使用离线补丁、冻结系统依赖、定期更新和重新部署，以缓解短期供应链攻破。 |

#### 2.6.2 平台提供商

OpenPCC 实现可以使用第三方云、基础设施或托管提供商。标准隐含地把这些参与方视为不可信。Hypervisor 访问权限和物理访问权限级别很高，限制了用户态缓解措施。相反，OpenPCC 要求物理层面对系统的修改必须反映在客户端收到的证明报告中。通过云提供商 TPM、SecureBoot 或 TEE 接收的秘密或工件被明确视为可信，并在通过各自信任链验证后形成 OpenPCC 可信计算基（TCB）。

表 3：平台提供商威胁与补救

| 威胁场景 | 细节 | 缓解与补救 |
|---|---|---|
| 物理硬件篡改 | 现场网络工程师或入侵者可能增强或修改硬件，以破坏 TEE 配置并提取敏感信息。 | 虽然物理访问严格不在范围内，OpenPCC 允许客户端在证明包中验证 SEV-SNP/TDX 配置。 |
| 虚拟化沙箱漏洞 | 攻击者可能利用云虚拟化和多租户操作中的弱点，窃听其他计算实例或跨沙箱边界执行特权操作。 | 虽然云虚拟化严格不在范围内，OpenPCC 允许客户端通过证明包验证 TEE 状态。 |
| 计算镜像篡改 | 内部人员可能操纵分发给计算节点的最终镜像，在原本有效的镜像中插入恶意代码。 | 提供给 OpenPCC 客户端的证明包中包含所有文件系统内容，包括推理模型权重等模型内容。 |

#### 2.6.3 推理引擎

在该设计中，OpenPCC 系统内部使用的推理引擎不被信任。不能假设推理引擎没有漏洞，也不能信任其直接与 OpenPCC 系统中的实体交互。这一设计考虑迫使系统对所选推理引擎（如 SGLang、vLLM 等）潜在零日攻破进行沙箱化和隔离，副作用是平台更能托管通用工作负载。

| 威胁场景 | 细节 | 缓解与补救 |
|---|---|---|
| 推理引擎侧信道（提示/输出泄露、提示注入） | 有漏洞的推理引擎可能通过沙箱内的推理引擎缓存，把敏感用户内容泄露给另一用户，或泄露给其他宿主系统组件。 | 使用 SELinux 等可用安全模块，把推理引擎与宿主系统组件严格隔离。实现方应审查 ComputeNode 实例上的推理引擎租户隔离，并持续监控已识别推理引擎侧信道漏洞。 |
| 推理引擎中可利用漏洞 | 攻击者可通过有漏洞的推理引擎，在宿主计算实例上执行任意操作。 | 实现方必须使用严格应用沙箱和不可变文件系统，限制恶意进程提权。 |
| 沙箱逃逸 | 攻击者可能利用有漏洞的推理引擎逃出单个用户的推理沙箱，访问文件系统内容或执行其他特权操作。 | 实现方必须使用严格应用沙箱和不可变文件系统，限制恶意进程提权。 |
| 不期望的网络行为 | 配置错误的推理引擎和计算实例可能执行不期望的网络操作，从而成为敏感数据侧信道泄露。 | 实现方应包含仅允许必要系统服务流量通过的防火墙规则；在适用的部署环境中，也可在实例层和云提供商层加入限制。 |

#### 2.6.4 系统管理员

OpenPCC 考虑并缓解与被攻破系统管理员和/或开发人员相关的内部威胁。

| 威胁场景 | 细节 | 缓解与补救 |
|---|---|---|
| 远程管理隧道被攻破 | 拥有系统管理权限的攻击者可能利用已有远程隧道（串口控制台、ssh 等）在配置错误时攻破计算实例。 | OpenPCC 计算镜像必须禁用所有可识别远程管理服务，包括但不限于 ssh、串口控制台、cloud-init。客户端应只信任在透明日志中具有合规 OpenPCC 镜像清单记录的 ComputeNode 实例。 |
| 开发者凭据被攻破 | 本地开发者凭据（私钥、认证令牌等）在特定情况下可能被用于篡改云服务和实例。 | 按最小权限原则限制 OpenPCC 相关开发者凭据，并确保即使拥有私钥/秘密，也无法访问所有正在运行的计算节点。 |
| 恶意软件补丁 | 内部威胁可能向栈中推送带漏洞或后门的软件补丁，以便日后利用。 | 为提高此类攻破尝试的可见性，应开源 OpenPCC 栈的核心组件，使任何人都可以审计。此外，实现方可以对所有 OpenPCC 组件补丁采用审查实践。 |

#### 2.6.5 恶意用户

必须考虑试图利用 OpenPCC 系统获取其他用户侧信道信息或直接攻破其他 OpenPCC 基础设施组件的恶意用户。为管理该风险，OpenPCC 提供商必须实现基于能力的权限模型，用于限定组织和用户权限范围。组织和用户只能看到其范围内模型相关信息，也只能请求这些特定模型的推理。此外，OpenPCC 的匿名化方案必须防止用户跟踪或监控其他用户的使用情况。

| 威胁场景 | 细节 | 缓解与补救 |
|---|---|---|
| 侧信道监控 | 恶意用户可能使用自己的 API 凭据主动监控平台使用情况，试图通过相关性重建其他用户行为。 | OpenPCC 控制平面应最小化潜在侧信道泄露数量，在一个平台参与方被攻破时完全容忍，并在除一个平台参与方外其余皆被攻破时保持部分容忍，即最多暴露侧信道相关性。 |
| 非对称资源消耗 | 恶意用户可能使用自己的 API 凭据，以很低个人成本耗尽 OpenPCC 平台资源。 | OpenPCC API 通过按用量付费 Credit 系统与随机舍入降低该风险。 |
| 多租户沙箱逃逸 | 恶意用户可能使用自己的 API 凭据利用有漏洞推理引擎逃出推理引擎沙箱，执行特权操作或泄露其他用户敏感数据。 | 使用内核安全模块、严格防火墙规则和不可变文件系统内容加固 OpenPCC 计算镜像，限制被攻破推理引擎可执行的操作。 |

#### 2.6.6 外部攻击者

外部攻击者威胁被建模为来自低权限、公开可访问攻击面。

| 威胁场景 | 细节 | 缓解与补救 |
|---|---|---|
| 公共 API 滥用 | 外部攻击者可能针对任何无需认证的 API 端点，评估侧信道泄露并尝试提权。 | 所有无需认证的 API 端点不得泄露任何敏感数据，也不得执行可变操作；它们必须是只读操作。 |

## 3. 实现

OpenPCC 项目在 OpenPCC GitHub 仓库中提供了采用 Apache 2.0 许可证的开源实现，覆盖 Client、AuthBank、Relay、Gateway、BlindBank 和 Router 组件，以及必要共享库、protobuf 和工具。OpenPCC 实现方需要采用符合其服务需求的 ComputeNode 目标子集。Confident Security 提供了一个采用 source-available 许可证的生产就绪 ComputeNode 实现。

在生产服务中，Relay 组件必须由无关第三方运营，以确保 Relay 请求日志不由运行其他组件的主要运营方掌握。截至发布时，Fastly、Oblivious Network 和 Cloudflare 提供商业 OHTTP Relay 服务。

### 3.1 OpenPCC Client SDK

- Python Client SDK：github.com/confidentsecurity/confsec-py
- TypeScript & JavaScript SDK：github.com/confidentsecurity/confsec-js
- Go Client SDK：github.com/openpcc/openpcc

### 3.2 OpenPCC 系统组件

- AuthBank、Relay、Gateway、BlindBank、Router：github.com/openpcc/openpcc
- ComputeNode：github.com/confidentsecurity/confidentcompute

#### 3.2.1 跨组件库

- Binary HTTP（Go）：github.com/openpcc/bhttp
- Oblivious HTTP（Go）：github.com/openpcc/ohttp
- Two-way HPKE（Go）：github.com/openpcc/twoway
- NVIDIA Trusted Compute（Go）：github.com/confidentsecurity/go-nvtrust

### 3.3 CONFSEC：端到端 OpenPCC 服务

Confident Security 运营 CONFSEC，这是一个受管 OpenPCC 服务。它包含第三方 Relay，以及 OpenPCC 系统中的所有其他组件。作为 CONFSEC 的一部分，Confident Security 提供 source-available ComputeNode，满足前文描述的 Confident-Compute 标准要求。关于 Confident Security 的 CONFSEC 端到端 OpenPCC 服务，详见 confident.security。

## 4. 附录 A：OpenPCC HTTP API 参考

所有 OpenPCC API 端点请求都使用 OpenPCC 参考实现中的 schema 定义序列化为 Protobuf。除认证和带身份银行操作外，所有端点都通过 OHTTP 访问。

### 4.1 Auth Config 与 Withdrawal

Auth Config 和 Withdrawal 操作用于客户端最初向 OpenPCC 验证身份，并从 AuthBank 提现资金，以便兑换成 Credit。这些 API 端点不经由 OHTTP，因为初始认证需要直接绑定到用户身份。

#### 4.1.1 Auth Config 细节

客户端使用通过带外方式协商得到的 API key，向 AuthBank 服务发出 Auth Request，并提供 API key。AuthBank 必须验证该 API key 并响应。

API key 必须包含：

- 组织标识符。
- 用户身份标签。
- 过期时间戳。

验证客户端身份后，AuthBank 必须返回 AuthConfigResponse，其中包括：

- OHTTP Relay URL。
- OHTTP trust bundle，用于加密 OHTTP body，使只有 Gateway 可以解密其内容；该内容必须存在于透明日志中。
- CurrencyKey bundle，用于验证 BlindBank 签发的盲化 Credit。

#### 4.1.2 Auth Withdrawal 细节

在 Auth Config 操作中收到 OpenPCC 路由配置和密钥包后，客户端可以执行 Auth Withdrawal 操作，以获得稍后存入 BlindBank 的 Credit，以及 user badge。user badge 是一种已签名、基于能力的授权结构。

Auth Withdrawal 请求必须包含：

- 客户端 API key。
- 要以 Credit 形式提取的资金数额。

AuthBank 验证客户端 API key 和剩余余额后，必须返回：

- 与提现资金数额对应的盲化 Credit。
- user badge，用于表示用户能够查询哪些推理模型；其中包括由 AuthBank 签名的许可模型列表。

#### 4.1.3 Auth Refund

Auth Refund 操作允许客户端把 Credit 重新存入自己的资金储备。注意，该端点不应支持超过与真实用户身份绑定总资金余额的退款。

协议细节：为发出 Auth Refund 请求，客户端必须包含：

- 客户端 API key。
- 要退款的 Credit。

AuthBank 验证客户端 API key 和剩余余额后，必须补充客户端资金。资金管理不在本规范范围内，留给实现 OpenPCC 的受管服务作为实现细节。

#### 4.1.4 Bank Refund Deposit 与 Withdrawal

Bank Deposit 和 Withdrawal 操作允许客户端把从 AuthBank 提取的 Credit 存入假名银行账户，并从账户中提取 Credit，从而进一步去标识化。这些银行账户作为一种机制，使客户端可以把交易拆分到不同“桶”中，同时与真实用户身份解耦。这些交易通过 OHTTP 执行，以去除可识别网络元数据。

#### 4.1.5 Bank Deposit 细节

客户端可以使用 Bank Deposit 操作把 Credit 存入假名账户。这允许客户端把 Credit 分桶成多个池，并进一步解耦原始提现资金与存入 Credit 之间的关系。注意，假名账户令牌本质上是不记名令牌；任何拥有其值的用户都能操作相应账户。因此，作者提醒不要复用账户令牌，也不要意外把它们发布到公共仓库。

Bank Deposit 请求必须包含：

- 假名账户令牌。
- 要存入的 Credit。

BlindBank 随后必须把存款放入指定盲银行账户，必要时分配一个账户。由于 Credit 本身的密码学保证，银行账户的期望或管理不在 OpenPCC 规范范围内，留给实现 OpenPCC 的合规 BlindBank 作为实现细节。

#### 4.1.6 Bank Withdrawal 细节

客户端随后可以执行 Bank Withdrawal 操作，从 BlindBank 取回盲化 Credit。

Bank Withdrawal 请求必须包含：

- 假名账户令牌。
- 要提取的 Credit 数额。

BlindBank 必须向客户端签发等于提现金额的盲化 Credit，最高不超过账户中已有 Credit 总额。

#### 4.1.7 非盲化全额提现

Unblinded Full Withdrawal 是 Bank Withdrawal 操作的一个变体，允许客户端以随机舍入方式提取盲银行账户中的全部余额。该余额作为非盲化 Credit 返回给客户端，必须像退款 Credit 一样进行兑换。

### 4.2 Compute Request

Compute Request 是 OpenPCC API 的核心组件。高层流程如下：

- Login（一次性）：客户端向 AuthBank 认证并获得 Credit。
- Deposit Credits：客户端把 Credit 存入匿名 BlindBank 账户。
- Withdraw Credits：客户端从指定 BlindBank 账户提取 Credit。
- List Available Nodes：客户端从 Router 获取可用 ComputeNode 证明包列表。
- Validate Attestation Bundle：客户端选择希望使用的一组已验证 ComputeNode，并使用透明日志提供的信息验证其证明包。
- Compute Request：客户端在验证所选 ComputeNode 后，携带 Credit 发出推理请求；Router 随机选择候选 ComputeNode 使用，并返回推理结果和可重新存入的退款 Credit。

图 16：端到端 Compute Request 网络流程时序图，包括 OHTTP。注意，除 ComputeNode 和推理引擎外，用户提示对所有参与方都只表现为密文。除 “Login（one-time）” 外，所有动作都通过 OHTTP 匿名化。

Compute Request 是仅客户端和目标 ComputeNode 可见的加密推理请求。客户端验证 ComputeNode 证明包后，Compute Request 由客户端加密，并且只能由指定 ComputeNode 解密和服务。

协议细节：Compute Request API 调用本身是一个 HTTP 请求。该 HTTP 请求的 BHTTP 编码版本使用每次计算请求独立的 DEK 加密。

每个请求 body 本身映射到目标推理引擎的请求结构。例如，面向 vLLM 实例的 compute request 会在内部载荷中使用 OpenAI Chat Completions API 请求格式。

从 Router 角度看：Compute Request 需要先发送经过 Router 节点。这要求额外元数据来正确转发请求。为了让 ComputeNode 能解密 Compute Request，它需要访问 DEK。客户端使用驻留在 ComputeNode TPM 中的 REK，分别为每个 ComputeNode 加密 DEK。注意，Router 只能路由到客户端能够为其生成加密 DEK 的 ComputeNode 实例。

发送给 Router 的 Compute Request 最终是一个流式 HTTP 请求，其中 body 是 Compute Request 内容，header 包含目标模型、Credit，以及为目标 ComputeNode 的 REK 加密后的 DEK。

从 OHTTP 角度看：为使 Compute Request 匿名，系统使用 OHTTP 隐藏发出请求客户端的 IP 地址和其他路由元数据。这是进一步嵌套：Router 所看到的 Compute Request 使用分块 OHTTP 序列化，并用 OHTTP Gateway 的公钥加密。

OHTTP Relay：Relay 接收 OHTTP 请求并把数据转发给 OHTTP Gateway，同时去除可识别元数据，如源地址、时间、header 等。

OHTTP Gateway：Gateway 解封装 OHTTP 载荷，并把请求转发给 Router。

从 ComputeNode 角度看：Router 消耗已分配 Credit，并把 Compute Request 转发给目标 ComputeNode。ComputeNode 随后使用驻留在其 TPM 上的 REK 解密 DEK。

ComputeNode 再使用 DEK 解密 Compute Request 的载荷（提示）。目标推理引擎处理明文提示，ComputeNode 把加密结果连同计算成本返回给 Router。Router 随后签发退款，并把退款和结果发送给客户端，从而终止 Compute Request。

#### 4.2.1 用户权限与模型选择

OpenPCC 设计为支持即插即用推理引擎，并一流支持受完整性保护的用户自定义模型。当前 OpenPCC 目标是支持提供 OpenAI API schema 访问方式的推理引擎。所选推理引擎必须在 Confident-Compute 镜像上作为不可变文件系统内容被证明。虽然初始用例聚焦某个 HTTP API，但 OpenPCC 的通用 HTTP 协议可以推广到任何可用推理引擎，甚至用户自带的自定义工作负载（Bring-Your-Own-Workload）。

现有推理引擎的自定义模型：用户必须指定由推理引擎服务的模型。模型位于 ComputeNode 实例上；模型权重和元数据在早期启动过程中下载，模型摘要会扩展到计算实例 TPM 的 PCR 12 以供证明。

OpenPCC 允许单个 ComputeNode 实例服务多个模型。该机制为匿名路由提供额外混淆，使 Router 即使知道要把请求服务到哪个 ComputeNode，也不能直接确定客户端请求的是哪个模型。

请求模型时，用户会向 OpenPCC Router 查询可用推理引擎-模型对集合。如果期望模型尚不可用，OpenPCC 建议使用带外机制让用户上传自定义模型。

选择模型时，用户客户端执行以下步骤：

- 向 AuthBank 认证，获取本会话 Credit。
- 把 Credit 存入 BlindBank，获得请求大小的 Credit。
- 从 Router 获取可用 ComputeNode 证明包列表，并提供零价值 Credit 用于认证。
- 如果期望模型不可用，用户必须通过带外方式上传模型。
- 使用公钥和透明日志验证 ComputeNode 证明包。
- 通过 Router 向期望 ComputeNode 发出推理请求。

隐私考虑：用户只能查询其用户账户或组织已知的证明包。这防止恶意用户跟踪领域专用模型的使用情况，因为这种信息可能显示哪些用户在进行推理以及为什么发起推理请求。

User Badge：AuthBank 服务在认证用户时向其签发一种名为 badge 的授权签名。badge 包含用户级权限，如有相关组织账户，也可能与组织账户绑定。Compute Request 操作中以 HTTP header 形式包含该 badge，用于授权用户查询目标模型。badge 包含每个用户的权限集合，并由 AuthBank 服务签名。当前，badge 中包含的用户凭据是其有权查询并发出 Compute Request 的模型列表。

注意，badge 内容，即用户权限，在到达 ComputeNode 之前都是加密的，并在 ComputeNode 中验证。这防止中间参与方根据权限识别用户。badge 内容被限制为用户被授权访问的模型，防止 ComputeNode 直接把用户 badge 绑定到用户身份。作者承认，对于拥有私有模型的组织和用户来说，这仍可能与用户身份形成松散绑定。作者计划增强该流程，使其只揭示用户直接请求的模型。不过，当前方案已经能防止攻击者把某个特定请求归因到某个组织或个人，并防止把某个特定请求归因到其关联推理模型。

还需要注意，OpenPCC 提供一组“公共”模型，免费分配给平台所有用户。由于使用了自动扩缩容机制，恶意用户可以根据可用证明包数量，猜测某个公共模型的大致使用量。对于相较其他用户对特定模型使用量异常高的组织，如果结合带外信息，这可能向恶意用户透露一个非常粗略的模型使用估计。因此，如果使用量跟踪是顾虑，建议用户创建这些公共模型的私有变体，并限制其可见性。

### 4.3 Go、TypeScript、C 和 Python 客户端库

Confident Security 为 OpenPCC API 提供 Go 模块和 C 绑定。JavaScript、TypeScript 和 Python SDK 实现通过外部函数接口（FFI）调用 C 绑定。OpenPCC 的 GitHub 仓库提供文档和示例。

# 快速阅读指南

## 一句话看懂本文

OpenPCC 想解决的问题是：用户把敏感提示词交给云端 AI 推理时，既不想让模型服务商、云平台、路由层、记账层看到内容，也不想让这些组件通过时间、支付、模型选择等侧信道把请求关联回真实用户。

它的方案可以简化为：

1. 请求内容用端到端加密保护，只有客户端和 ComputeNode 内的推理引擎能看到。
2. 网络身份用 OHTTP 隐藏，服务端组件看不到真实来源。
3. 付费用盲签名 Credit 完成，支付身份和推理请求脱钩。
4. ComputeNode 用 TEE + TPM + 透明日志证明自己确实运行的是加固镜像，且没有 SSH、远程 shell、日志等后门。
5. 推理引擎本身也不被信任，所以必须放进沙箱，并用 SELinux、dm-verity、dm-crypt、防火墙等限制它。

## 建议阅读顺序

如果时间只有 10 分钟：

1. 读第 1 节：明白它为什么认为云端 AI 推理有隐私问题。
2. 读第 2 节开头和 2.1：抓住五个目标，尤其是“无状态计算”“无特权运行时访问”“不可定向攻击”。
3. 读 2.2：记住组件分工：AuthBank 管身份和充值，BlindBank 管匿名 Credit，Router 管路由和扣费，ComputeNode 才真正解密推理。
4. 读 2.3 和 2.4：理解隐私保护的两条线：OHTTP 隐藏网络身份，盲签名 Credit 隐藏支付身份。
5. 读 2.5.5：理解证明链：TEE/TPM/GPU/镜像/透明日志共同证明 ComputeNode 可信。

如果要做汇报：

- 第 1 部分讲问题背景：AI 提示词可能被保存、训练、泄露、传唤。
- 第 2 部分画组件图：Client、AuthBank、Relay、Gateway、BlindBank、Router、ComputeNode。
- 第 3 部分讲三层隐私：
  - 内容隐私：HPKE + DEK/REK，端到端加密。
  - 网络隐私：OHTTP，隐藏 IP 和请求元数据。
  - 支付隐私：盲签名 Credit，切断真实账户与推理请求。
- 第 4 部分讲可信计算：TEE 保护内存，TPM 保存密钥和 PCR，透明日志让客户端验证镜像。
- 第 5 部分讲威胁模型：供应链、云平台、推理引擎、管理员、恶意用户、外部攻击者。

## 重点术语速查

| 术语 | 快速理解 |
|---|---|
| OpenPCC | 面向云端私有推理的安全隐私标准。 |
| ComputeNode | 真正运行推理引擎的计算节点，也是唯一解密提示词的服务端位置。 |
| AuthBank | 管真实身份、API key、充值和余额。 |
| BlindBank | 管匿名 Credit，不知道真实身份。 |
| Router | 扣 Credit、选择 ComputeNode、转发请求。 |
| Relay | 第三方 OHTTP 中继，去掉客户端网络身份信息。 |
| Gateway | 解开 OHTTP 外层加密，把内部请求转给 BlindBank 或 Router。 |
| OHTTP | Oblivious HTTP，用来隐藏请求来源和网络元数据。 |
| Credit | OpenPCC 内部货币，用于按用量支付计算资源。 |
| 盲签名 | 签名者不知道自己签的具体内容，之后也难以把签名结果关联回原请求。 |
| HPKE | 混合公钥加密，用于建立端到端加密层。 |
| DEK | Data Encryption Key，按请求生成的数据加密密钥，用来加密提示和响应。 |
| REK | Request Encryption Key，驻留在 ComputeNode TPM 上，用来加密/解密 DEK。 |
| TPM | 可信平台模块，保存密钥、签署证明、维护 PCR。 |
| TEE | 可信执行环境，保护内存和执行环境，如 Intel TDX、AMD SEV-SNP。 |
| PCR | TPM 中的平台配置寄存器，用于记录启动链和系统状态摘要。 |
| 透明日志 | 公开追加式日志，记录镜像、摘要、证书等，供客户端验证。 |
| dm-verity | 让只读分区可完整性验证，防止系统镜像被篡改。 |
| dm-crypt | 磁盘加密，用于临时分区。 |
| SELinux | Linux 强制访问控制，用策略限制进程行为。 |

## 读这篇最容易卡住的点

1. 它不是只做“加密提示词”。单纯加密提示词不够，因为支付记录、API 时间、模型选择、IP 地址都可能暴露身份。
2. 它不是信任云平台。云平台被视为不可信，可信部分要通过 TEE、TPM 和证明链来约束。
3. 它不是信任推理引擎。推理引擎也可能有漏洞，所以要用沙箱、不可变文件系统和网络限制关起来。
4. AuthBank 知道真实身份，但看不到匿名推理请求；BlindBank 和 Router 处理匿名 Credit，但不知道真实身份。
5. ComputeNode 能看到明文提示，但只能在经过证明的加固环境中看到，并且请求完成后不应持久化用户数据。

