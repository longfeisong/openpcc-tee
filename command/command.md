# OpenPCC + ConfidentCompute on AMD SEV-SNP VM

本文档记录当前已经跑通的实验路线：在 AMD SEV-SNP QEMU VM 中运行真实
ConfidentCompute compute node，并接入 OpenPCC 本地控制面和 Qwen3 推理服务。

注意：
- 最终 compute node 使用 confidentcompute 的 `router_com + compute_boot + compute_worker`。
- 不使用 `openpcc/cmd/mem-compute` 作为最终机密节点，因为它是本地开发栈。
- 不使用 `-tags=include_fake_attestation`。
- 当前是研究实验 B 路线：保留真实 SEV-SNP report、TPM quote、REK/TPMT 证据，但允许跳过生产镜像 Sigstore bundle 和生产 event log/GRUB 解析。
- 本文档不保存服务器密码、跳板机密码、私钥内容等敏感信息。

## 0. 已验证结果

最终已跑通：

```bash
cd ~/openpcc
go run ./cmd/test-client "你好，请用一句话说明 AMD SEV-SNP 是什么"
```

成功现象：

```text
HTTP/1.1 200 OK
Server: llama.cpp
model: Qwen3-0.6B-Q8_0.gguf
```

关键日志：

```text
router_com: Listening on 0.0.0.0:8081
mem-router: /node-events status_code=200
mem-router: node status=ok
llama-server: POST /v1/chat/completions 127.0.0.1 200
```

## 0.1 已经跑通后的复跑路径

第一次开荒才需要完整执行本文档后面的所有步骤。已经成功跑通一次后，后面复跑一般只需要下面几步。

### 情况 A：VM 还在运行，只是重新测 OpenPCC/Qwen 链路

在 VM 内执行：

```bash
# 1. 确认 Qwen3 服务还活着
# 1. 先启动 Qwen3，注意不要启用 QWEN_API_KEY
unset QWEN_API_KEY
export QWEN_HOST=127.0.0.1
export QWEN_PORT=8000
export QWEN_MODEL=Qwen3-0.6B-Q8_0.gguf
export QWEN_MODEL_PATH=~/models/qwen/Qwen3-0.6B-Q8_0.gguf
export QWEN_GPU_LAYERS=0
cd ~/confidentcompute
./scripts/deploy-qwen3.sh status || true
./scripts/deploy-qwen3.sh start
./scripts/deploy-qwen3.sh test

# 2. 启动或确认 OpenPCC 控制面
cd ~/openpcc
export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM=1
export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST=1
export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT=1
export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG=1
OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
./scripts/start-mem-services.sh status

# 3. 重新启动真实 compute node，让它注册到 OpenPCC router
cd ~/confidentcompute
pkill -x router_com || true
rm -f /tmp/router.sock
nohup ./bin/router_com -config ./cmd/router_com/config.minimal.yaml > /tmp/router_com.log 2>&1 &

sudo ./bin/compute_boot -config ./cmd/compute_boot/config.minimal.yaml 2>&1 | tee /tmp/compute_boot.log

# 4. 运行客户端
cd ~/openpcc
export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM=1
export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST=1
export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT=1
export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG=1
export OPENPCC_ATTESTATION_URL=http://localhost:3300
unset OPENPCC_DISABLE_PAYMENTS

go run ./cmd/test-client "你好，请用一句话说明 AMD SEV-SNP 是什么"
```

### 情况 B：VM 已关机，需要重新启动 VM 后复跑

在 `slf-env-2510` 容器中执行第 2 节的 QEMU 启动命令。通常不要删除 swtpm 状态：

```bash
pkill -9 -f qemu-system || true
pkill -9 -f swtpm || true
mkdir -p /workspace/tee/run/swtpm

swtpm socket \
  --tpm2 \
  --tpmstate dir=/workspace/tee/run/swtpm \
  --ctrl type=unixio,path=/workspace/tee/run/swtpm/swtpm-sock \
  --daemon

# 然后执行第 2 节里的 /usr/bin/qemu-system-x86_64 ... 完整命令。
```

VM 启动后 SSH 进去，再按“情况 A”执行。

### 情况 C：本地代码改了，需要同步并重编译

只有改了 `openpcc` 或 `confidentcompute` 代码时才需要重新同步：

```bash
rsync -az --exclude .git \
  -e "ssh -i /workspace/tee/run/cloudinit/id_ed25519 -p 2222 -o StrictHostKeyChecking=no" \
  /workspace/project/openpcc/ \
  ubuntu@127.0.0.1:/home/ubuntu/openpcc/

rsync -az --exclude .git \
  -e "ssh -i /workspace/tee/run/cloudinit/id_ed25519 -p 2222 -o StrictHostKeyChecking=no" \
  /workspace/project/confidentcompute/ \
  ubuntu@127.0.0.1:/home/ubuntu/confidentcompute/
```

如果只改了 `confidentcompute`，在 VM 内重编译：

```bash
cd ~/confidentcompute
go build -o ./bin/compute_worker ./cmd/compute_worker
go build -o ./bin/router_com ./cmd/router_com
go build -o ./bin/compute_boot ./cmd/compute_boot
```

如果只改了 `openpcc` 的客户端、router 或 verifier，通常不需要重编译固定二进制；`go run ./cmd/test-client ...` 会直接用当前源码。

### 复跑时通常可以跳过的步骤

- 不用重新安装 QEMU/OVMF/swtpm。
- 不用重新拷贝 kernel/initrd。
- 不用重新下载 Qwen 模型。
- 不用重新 `go mod download`，除非 `go.mod` 变了。
- 不用每次 `rm -rf /workspace/tee/run/swtpm`。
- 不用每次重建 qcow2 镜像。

只有 TPM 状态损坏、想从干净 vTPM 重来、或者 swtpm socket/state 冲突无法恢复时，才删除 `/workspace/tee/run/swtpm`。

## 1. Host/容器环境

QEMU 启动环境使用 Ubuntu 25.10 容器 `slf-env-2510`，因为 Ubuntu 24.04 官方
QEMU 包只看到 `sev-guest`，没有 `sev-snp-guest`。

在 `slf-env-2510` 中确认：

```bash
cat /etc/os-release
qemu-system-x86_64 --version
qemu-system-x86_64 -object help | grep -E 'sev|snp'
ls -l /usr/share/ovmf/OVMF.amdsev.fd
```

期望：

```text
Ubuntu 25.10
QEMU 10.1.x
sev-guest
sev-snp-guest
/usr/share/ovmf/OVMF.amdsev.fd
```

## 2. 启动 SEV-SNP VM

在 `slf-env-2510` 容器中启动 VM。

先确认内核和 initrd 已经存在：

```bash
ls -lh /workspace/tee/run/boot/vmlinuz-6.8.0-124-generic \
       /workspace/tee/run/boot/initrd.img-6.8.0-124-generic
```

正常启动 VM：

```bash
pkill -9 -f qemu-system || true
pkill -9 -f swtpm || true
mkdir -p /workspace/tee/run/swtpm

swtpm socket \
  --tpm2 \
  --tpmstate dir=/workspace/tee/run/swtpm \
  --ctrl type=unixio,path=/workspace/tee/run/swtpm/swtpm-sock \
  --daemon

/usr/bin/qemu-system-x86_64 \
  -enable-kvm \
  -machine q35,confidential-guest-support=sev0,memory-backend=ram1,vmport=off \
  -cpu host,+x2apic \
  -smp 16 \
  -object memory-backend-memfd,id=ram1,size=32G,share=on \
  -object sev-snp-guest,id=sev0,cbitpos=51,reduced-phys-bits=1,policy=0x30000,kernel-hashes=on \
  -chardev socket,id=chrtpm,path=/workspace/tee/run/swtpm/swtpm-sock \
  -tpmdev emulator,id=tpm0,chardev=chrtpm \
  -device tpm-tis,tpmdev=tpm0 \
  -bios /usr/share/ovmf/OVMF.amdsev.fd \
  -drive if=none,id=osdisk,file=/workspace/tee/images/ubuntu-24.04-sevvm01.qcow2,format=qcow2 \
  -device virtio-blk-pci,drive=osdisk,bootindex=1 \
  -netdev user,id=n1,hostfwd=tcp:127.0.0.1:2222-:22 \
  -device virtio-net-pci,netdev=n1 \
  -kernel /workspace/tee/run/boot/vmlinuz-6.8.0-124-generic \
  -initrd /workspace/tee/run/boot/initrd.img-6.8.0-124-generic \
  -append "root=UUID=d77f6a25-e90f-4292-a85d-9bcc1cecf9e2 ro console=tty1 console=ttyS0" \
  -nographic
```

说明：
- 不要再用只带 `-bios + -drive if=virtio` 的旧 OVMF/GRUB 启动方式。
- 当前镜像用 OVMF 直接走 GRUB 会出现 `BdsDxe: failed to load Boot0001 "Grub Bootloader"`。
- 所以这里用 `-kernel/-initrd` 直启内核。

### 什么时候清理 swtpm 状态

平时不要执行：

```bash
rm -rf /workspace/tee/run/swtpm
```

这个目录保存 vTPM persistent handles 和 NV index。每次删除会重置 TPM 状态。

只有以下情况才清理：
- TPM 状态损坏
- 想从干净 vTPM 重新开始
- swtpm socket/state 冲突无法恢复

## 3. SSH 进入 VM

另开一个 `slf-env-2510` 终端：

```bash
ssh -i /workspace/tee/run/cloudinit/id_ed25519 \
  -p 2222 \
  -o StrictHostKeyChecking=no \
  ubuntu@127.0.0.1
```

## 4. VM 内预检查

在 VM 内执行：

```bash
sudo modprobe sev-guest || true

ls -l /dev/sev-guest /dev/tpmrm0
sudo ls -l /sys/firmware/acpi/tables/ | grep -E 'TPM2|TCPA|CCEL' || true
sudo test -r /sys/kernel/security/tpm0/binary_bios_measurements && echo EVENTLOG_OK || echo EVENTLOG_MISSING
sudo dmesg | grep -Ei 'SEV|SNP|TPM|TCG|event log' | tail -120
```

期望：

```text
/dev/sev-guest exists
/dev/tpmrm0 exists
EVENTLOG_OK
Memory Encryption Features active: AMD SEV SEV-ES SEV-SNP
TPMEventLog=...
```

权限处理：

```bash
sudo chgrp tss /dev/sev-guest
sudo chmod 660 /dev/sev-guest

test -r /dev/sev-guest && echo SEV_READ_OK || echo SEV_NO_READ
test -w /dev/sev-guest && echo SEV_WRITE_OK || echo SEV_NO_WRITE
test -r /dev/tpmrm0 && echo TPMRM_READ_OK || echo TPMRM_NO_READ
test -w /dev/tpmrm0 && echo TPMRM_WRITE_OK || echo TPMRM_NO_WRITE
sudo test -r /sys/kernel/security/tpm0/binary_bios_measurements && echo EVENTLOG_ROOT_READ_OK
```

说明：
- `/dev/sev-guest` 默认可能是 `root:root 0600`，需要给 VM 内 `ubuntu` 用户读写权限。
- `binary_bios_measurements` 通常只有 root 能读，所以 `compute_boot` 用 `sudo` 启动。

## 5. 同步代码到 VM

在 `slf-env-2510` 容器中执行：

```bash
rsync -az --exclude .git \
  -e "ssh -i /workspace/tee/run/cloudinit/id_ed25519 -p 2222 -o StrictHostKeyChecking=no" \
  /workspace/project/openpcc/ \
  ubuntu@127.0.0.1:/home/ubuntu/openpcc/

rsync -az --exclude .git \
  -e "ssh -i /workspace/tee/run/cloudinit/id_ed25519 -p 2222 -o StrictHostKeyChecking=no" \
  /workspace/project/confidentcompute/ \
  ubuntu@127.0.0.1:/home/ubuntu/confidentcompute/
```

如果本地文件被 Docker root 改成 root-owned，可在宿主机执行：

```bash
uid=$(id -u)
gid=$(id -g)
docker exec slf-env-2510 chown -R ${uid}:${gid} \
  /workspace/project/openpcc \
  /workspace/project/confidentcompute
```

## 6. 构建真实 compute node

在 VM 内执行：

```bash
cd ~/confidentcompute
go mod download
mkdir -p ./bin
go build -o ./bin/compute_worker ./cmd/compute_worker
go build -o ./bin/router_com ./cmd/router_com
go build -o ./bin/compute_boot ./cmd/compute_boot
```

## 7. 启动 Qwen3

在 VM 内执行：

```bash
cd ~/confidentcompute

# compute_boot 预热请求不带 Authorization，所以这里不要启用 llama-server --api-key。
unset QWEN_API_KEY
export QWEN_HOST=127.0.0.1
export QWEN_MODEL=Qwen3-0.6B-Q8_0.gguf
export QWEN_MODEL_PATH=~/models/qwen/Qwen3-0.6B-Q8_0.gguf
export QWEN_GPU_LAYERS=0

./scripts/deploy-qwen3.sh start
./scripts/deploy-qwen3.sh test
```

期望：

```text
Qwen3已就绪
POST /v1/chat/completions 返回 200
```

如果报模型或 llama-server 不存在：

```bash
ls -lh ~/llama.cpp/build/bin/llama-server \
       ~/models/qwen/Qwen3-0.6B-Q8_0.gguf
```

## 8. 启动真实 compute node

### 8.1 启动 router_com

在 VM 内执行：

```bash
cd ~/confidentcompute
pkill -x router_com || true
rm -f /tmp/router.sock
nohup ./bin/router_com -config ./cmd/router_com/config.minimal.yaml > /tmp/router_com.log 2>&1 &
```

### 8.2 启动 compute_boot

```bash
cd ~/confidentcompute
sudo ./bin/compute_boot -config ./cmd/compute_boot/config.minimal.yaml 2>&1 | tee /tmp/compute_boot.log
```

期望：

```text
Using real TPM
SEV-SNP mode enabled
Attestation evidence prepared successfully
Successfully prewarmed model
Connecting to receiver socket=/tmp/router.sock
```

## 9. 启动 OpenPCC 控制面

在 VM 内执行：

```bash
cd ~/openpcc
export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM=1
export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST=1
export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT=1
export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG=1
OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
./scripts/start-mem-services.sh status
```

说明：
- 这里启动 `mem-auth`、`ohttp-relay`、`mem-gateway`、`mem-attestation`、`mem-bank`、`mem-credithole`、`mem-router`。
- 必须设置 `OPENPCC_SKIP_MEM_COMPUTE=1`，避免启动假的 `mem-compute`。
- 真实 compute node 已由 confidentcompute 提供。
- 当前远程认证由 `mem-attestation` 执行；实验验证开关需要在启动控制面前导出，因为这些开关由认证服务读取。

如果 `router_com` 先于 `mem-router` 启动，日志会暂时出现：

```text
Post "http://localhost:3600/node-events": connect: connection refused
```

这是因为 `mem-router` 还没起来。启动控制面后，`router_com` 会定时重试。
不想等重试，也可以重启 `router_com + compute_boot`：

```bash
cd ~/confidentcompute
pkill -x router_com || true
rm -f /tmp/router.sock
nohup ./bin/router_com -config ./cmd/router_com/config.minimal.yaml > /tmp/router_com.log 2>&1 &
sudo ./bin/compute_boot -config ./cmd/compute_boot/config.minimal.yaml 2>&1 | tee /tmp/compute_boot.log
```

确认注册成功：

```bash
tail -100 /tmp/router_com.log
tail -100 /tmp/openpcc-router.log
```

成功现象：

```text
/node-events status_code=200
checked_nodes=1 total_nodes=1
status=ok
node_tags="map[engine=qwen3:{} llm:{} model=Qwen3-0.6B-Q8_0.gguf:{}]"
```

## 10. 运行 test-client

在 VM 内执行：

```bash
cd ~/openpcc

export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM=1
export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST=1
export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT=1
export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG=1
export OPENPCC_ATTESTATION_URL=http://localhost:3300

# 不要设置 OPENPCC_DISABLE_PAYMENTS=1。
# test-client 需要本地测试 credit，否则 router 会转发 X-Credit-Amount=0，compute node 会拒绝。
unset OPENPCC_DISABLE_PAYMENTS

go run ./cmd/test-client "你好，请用一句话说明 AMD SEV-SNP 是什么"
```

成功现象：

```text
INFO making request with credit
HTTP/1.1 200 OK
Server: llama.cpp
model: Qwen3-0.6B-Q8_0.gguf
```

## 11. 当前做过的代码改动

### openpcc

1. `cmd/test-client/main.go`
   - 默认不再强制 `DisablePayments=true`，改为由 `OPENPCC_DISABLE_PAYMENTS` 控制。
   - 给测试请求补 `Content-Type: application/json`。
   - 支持实验验证开关：
     - `OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM`
     - `OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST`
     - `OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT`
     - `OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG`

2. verifier 相关实验开关
   - 允许 QEMU SEV-SNP 环境下没有 SVSM quote provider。
   - 允许跳过生产 image manifest 验证。
   - 允许跳过生产 event log 验证。
   - 允许 disabled secure boot 的研究实验路径。

### confidentcompute

1. `computeboot`
   - 支持 `experimental_qemu_without_svsm`。
   - 支持普通 QEMU `/dev/sev-guest` SEV-SNP quote provider。
   - 支持缺失 image bundle / event log 时继续生成研究实验 evidence。

2. `scripts/deploy-qwen3.sh`
   - 默认不启用 `--api-key`，因为 `compute_boot` 预热请求不带 Authorization。
   - `--alias` 使用 `QWEN_MODEL`，与 `config.minimal.yaml` 保持一致。
   - 等待 `/v1/models` 中真正出现目标模型后再认为 Qwen3 ready。

3. `cmd/compute_boot/config.minimal.yaml`
   - 当前 B 路线实验开关：

```yaml
attestation:
  attest_gpu: false
  experimental_qemu_without_svsm: true
  experimental_allow_missing_image_bundle: true
  experimental_allow_missing_event_log: true
```

## 12. 常见问题

### QEMU 启动后看不到 `/dev/sev-guest`

在 VM 内执行：

```bash
sudo modprobe sev-guest || true
find /lib/modules/$(uname -r) -iname '*sev*' -o -iname '*snp*'
ls -l /dev/sev-guest
```

### `EVENTLOG_MISSING`

检查是否用官方 OVMF + TPM + `kernel-hashes=on` 启动。

成功时 dmesg 中应看到：

```text
TPMEventLog=...
Memory Encryption Features active: AMD SEV SEV-ES SEV-SNP
```

### `compute_boot` 报 `no supported SEV-SNP QuoteProvider found`

检查 `/dev/sev-guest` 权限：

```bash
sudo chgrp tss /dev/sev-guest
sudo chmod 660 /dev/sev-guest
test -r /dev/sev-guest && test -w /dev/sev-guest && echo OK
```

### `compute_boot` 报 Qwen connection refused

先启动 Qwen：

```bash
cd ~/confidentcompute
unset QWEN_API_KEY
export QWEN_HOST=127.0.0.1
export QWEN_MODEL=Qwen3-0.6B-Q8_0.gguf
export QWEN_MODEL_PATH=~/models/qwen/Qwen3-0.6B-Q8_0.gguf
export QWEN_GPU_LAYERS=0
./scripts/deploy-qwen3.sh start
```

### `compute_boot` 报 `401 Invalid API Key`

不要给 llama-server 启用 `--api-key`。

当前实验中 Qwen3 只监听 `127.0.0.1:8000`，由 VM 内部服务访问。

### `router_com` 报 `localhost:3600 connection refused`

启动 OpenPCC 控制面：

```bash
cd ~/openpcc
OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
```

### test-client 报 `credit amount must be greater than 0`

不要设置：

```bash
OPENPCC_DISABLE_PAYMENTS=1
```

并确认 `cmd/test-client/main.go` 使用当前版本。

### test-client 报 `Content-Type header must be set to application/json`

确认 `cmd/test-client/main.go` 中设置了：

```go
req.Header.Set("Content-Type", "application/json")
```

## 13. 如何汇报

### 一句话总结

我在 AMD SEV-SNP QEMU VM 中跑通了 OpenPCC 与 ConfidentCompute 的真实机密计算节点联动：节点使用真实 `/dev/sev-guest` 和 vTPM 生成 attestation evidence，经 `router_com` 注册到 OpenPCC router，最终 `test-client` 能通过 OpenPCC 链路访问 VM 内部 Qwen3 推理服务并返回 200。

### 背景问题

原项目默认更偏本地开发/云环境路径：
- OpenPCC 的 `mem-compute` 使用 fake attestation。
- ConfidentCompute 生产路径假设更完整的 image Sigstore bundle、event log/GRUB 测量和 SVSM quote provider。
- 当前实验环境是 QEMU SEV-SNP VM，且使用 `-kernel/-initrd` 直启内核，没有完整生产镜像 provenance 和 GRUB 测量。

### 我完成的工作

1. 搭建官方 QEMU/OVMF/swtpm SEV-SNP VM 启动路线。
2. 修复 VM 中 `/dev/sev-guest`、`/dev/tpmrm0`、TPM event log 的预检查与权限问题。
3. 将 ConfidentCompute compute node 跑在真实 SEV-SNP VM 中。
4. 接入 VM 内部 Qwen3 llama-server。
5. 修改实验验证逻辑，使 QEMU SEV-SNP 环境可以使用普通 SNP report + TPM quote + REK/TPMT evidence。
6. 启动 OpenPCC 控制面但跳过 fake `mem-compute`，改由真实 ConfidentCompute node 注册。
7. 修复 test-client 本地测试 payment 和 Content-Type 问题。
8. 端到端验证成功：OpenPCC client -> router -> real compute node -> Qwen3 -> 200 OK。

### 当前验证证据

可以展示以下日志：

```text
Memory Encryption Features active: AMD SEV SEV-ES SEV-SNP
EVENTLOG_OK
Attestation evidence prepared successfully
Successfully prewarmed model
/node-events status_code=200
status=ok
HTTP/1.1 200 OK
Server: llama.cpp
```

### 当前限制

当前仍是研究实验路线，不等价于生产合规验证：
- 暂未使用真实 image Sigstore bundle。
- 因为 QEMU 直启内核，暂时跳过生产 event log/GRUB measurement 解析。
- Qwen3-0.6B 模型回答质量有限，链路验证成功不代表模型知识正确。
- vTPM 是 swtpm，适合本地/论文实验，不等同于云厂商生产 vTPM。

### 下一步计划

1. 构建带完整 provenance 的 compute image，并接入真实 Sigstore bundle。
2. 研究 QEMU/OVMF/GRUB/UKI 测量链，尽量恢复生产 event log 验证。
3. 将实验开关与生产验证路径隔离，形成清晰的 research mode / production mode。
4. 使用更强模型或外部评测集验证推理质量。
5. 整理成论文实验流程图和可复现实验脚本。
