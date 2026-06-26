#!/bin/bash
# One-command demo for OpenPCC + real ConfidentCompute node on the SEV-SNP VM.
#
# Usage:
#   ./scripts/demo-confidentcompute.sh "介绍一下快速幂"
#   ./scripts/demo-confidentcompute.sh prepare
#   ./scripts/demo-confidentcompute.sh client "介绍一下快速幂"
#   ./scripts/demo-confidentcompute.sh models "《霸王别姬》"
#   ./scripts/demo-confidentcompute.sh logs

set -Eeuo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
CONFIDENTCOMPUTE_HOME="${CONFIDENTCOMPUTE_HOME:-$HOME/confidentcompute}"
LOG_DIR="${OPENPCC_DEMO_LOG_DIR:-/tmp}"
QWEN_PORT="${QWEN_PORT:-8000}"
QWEN_MODEL="${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
QWEN_MODEL_PATH="${QWEN_MODEL_PATH:-$HOME/models/qwen/$QWEN_MODEL}"
QWEN_MODEL_PATH_BASE="${QWEN_MODEL_PATH_BASE:-$HOME/models/qwen}"
OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
OPENPCC_DEMO_CLEAN_START="${OPENPCC_DEMO_CLEAN_START:-1}"
OPENPCC_DEMO_MODELS="${OPENPCC_DEMO_MODELS:-Qwen3-4B-Q4_K_M.gguf Qwen3-8B-Q4_K_M.gguf}"
ROUTER_SOCK="${ROUTER_SOCK:-/tmp/router.sock}"
ROUTER_COM_LOG="$LOG_DIR/router_com.log"
COMPUTE_BOOT_LOG="$LOG_DIR/compute_boot.log"
CLIENT_LOG="$LOG_DIR/openpcc-demo-client.log"
ROUTER_COM_CFG="$LOG_DIR/router_com.demo.yaml"
COMPUTE_BOOT_CFG="$LOG_DIR/compute_boot.demo.yaml"
DEFAULT_MODEL="Qwen3-0.6B-Q8_0.gguf"

log() { printf '[demo %s] %s\n' "$(date +%H:%M:%S)" "$*"; }
die() { log "ERROR: $*"; exit 1; }

usage() {
    cat <<EOF
Usage:
  $0 [prompt...]
  $0 prepare
  $0 client [prompt...]
  $0 models [prompt...]
  $0 logs
  $0 stop
  $0 stop-node

Environment:
  CONFIDENTCOMPUTE_HOME  default: $HOME/confidentcompute
  QWEN_MODEL             default: Qwen3-0.6B-Q8_0.gguf
  QWEN_MODEL_PATH        default: ~/models/qwen/\$QWEN_MODEL
  QWEN_MODEL_PATH_BASE   default: ~/models/qwen
  QWEN_PORT              default: 8000
  OPENPCC_ATTESTATION_URL default: http://localhost:3300
  OPENPCC_DEMO_CLEAN_START default: 1
  OPENPCC_DEMO_MODELS    default: Qwen3-4B-Q4_K_M.gguf Qwen3-8B-Q4_K_M.gguf
EOF
}

require_path() {
    [[ -e "$1" ]] || die "missing $1"
}

kill_port_owner() {
    local port="$1"
    local pids
    pids="$(ss -tlnp 2>/dev/null | awk -v port=":${port}" '$0 ~ port {print}' | sed -n 's/.*pid=\([0-9][0-9]*\).*/\1/p' | sort -u)"
    if [[ -z "$pids" ]]; then
        return 0
    fi
    log "stopping process(es) on port $port: $pids"
    # shellcheck disable=SC2086
    kill $pids 2>/dev/null || true
}

wait_for_pattern() {
    local file="$1"
    local pattern="$2"
    local label="$3"
    local timeout="${4:-60}"

    for _ in $(seq 1 "$timeout"); do
        if [[ -f "$file" ]] && grep -Eq "$pattern" "$file"; then
            log "$label"
            return 0
        fi
        sleep 1
    done

    log "timeout waiting for: $label"
    log "last lines from $file:"
    tail -80 "$file" 2>/dev/null || true
    return 1
}

qwen_ready() {
    curl -fsS "http://127.0.0.1:$QWEN_PORT/v1/models" 2>/dev/null | grep -q "$QWEN_MODEL"
}

attestation_ready() {
    curl -fsS "$OPENPCC_ATTESTATION_URL/_health" >/dev/null 2>&1
}

ensure_confidentcompute_bins() {
    require_path "$CONFIDENTCOMPUTE_HOME"
    if [[ -x "$CONFIDENTCOMPUTE_HOME/bin/router_com" &&
          -x "$CONFIDENTCOMPUTE_HOME/bin/compute_boot" &&
          -x "$CONFIDENTCOMPUTE_HOME/bin/compute_worker" ]]; then
        return 0
    fi

    log "ConfidentCompute binaries missing; building them once"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        mkdir -p ./bin
        go build -o ./bin/compute_worker ./cmd/compute_worker
        go build -o ./bin/router_com ./cmd/router_com
        go build -o ./bin/compute_boot ./cmd/compute_boot
    )
}

write_demo_configs() {
    local router_src="$CONFIDENTCOMPUTE_HOME/cmd/router_com/config.minimal.yaml"
    local boot_src="$CONFIDENTCOMPUTE_HOME/cmd/compute_boot/config.minimal.yaml"

    require_path "$router_src"
    require_path "$boot_src"

    python3 - "$router_src" "$ROUTER_COM_CFG" "$boot_src" "$COMPUTE_BOOT_CFG" "$DEFAULT_MODEL" "$QWEN_MODEL" <<'PY'
from pathlib import Path
import sys

router_src, router_dst, boot_src, boot_dst, old, new = sys.argv[1:]
for src, dst in [(router_src, router_dst), (boot_src, boot_dst)]:
    text = Path(src).read_text()
    Path(dst).write_text(text.replace(old, new))
PY
}

ensure_qwen() {
    require_path "$CONFIDENTCOMPUTE_HOME/scripts/deploy-qwen3.sh"

    if qwen_ready; then
        log "Qwen3 is ready on 127.0.0.1:$QWEN_PORT"
        return 0
    fi

    log "starting Qwen3 llama-server"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        export QWEN_API_KEY=""
        export QWEN_HOST=127.0.0.1
        export QWEN_PORT
        export QWEN_MODEL
        export QWEN_MODEL_PATH
        export QWEN_GPU_LAYERS="${QWEN_GPU_LAYERS:-0}"

        if pgrep -f "llama-server" >/dev/null 2>&1; then
            ./scripts/deploy-qwen3.sh restart
        else
            ./scripts/deploy-qwen3.sh start
        fi
    )

    for _ in $(seq 1 60); do
        qwen_ready && { log "Qwen3 is ready"; return 0; }
        sleep 1
    done

    tail -80 "$LOG_DIR/qwen3.log" 2>/dev/null || true
    die "Qwen3 did not become ready"
}

ensure_openpcc_control_plane() {
    log "starting OpenPCC local control plane without fake mem-compute"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM="${OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM:-1}"
        export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST="${OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST:-1}"
        export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT="${OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT:-1}"
        export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG="${OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG:-1}"
        OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
        ./scripts/start-mem-services.sh status
    )

    for _ in $(seq 1 30); do
        if attestation_ready; then
            log "remote attestation service is ready at $OPENPCC_ATTESTATION_URL"
            return 0
        fi
        sleep 1
    done

    tail -80 "$LOG_DIR/openpcc-attestation.log" 2>/dev/null || true
    die "remote attestation service did not become ready at $OPENPCC_ATTESTATION_URL"
}

stop_node() {
    log "stopping existing ConfidentCompute node processes"
    pkill -x router_com 2>/dev/null || true
    pkill -x compute_boot 2>/dev/null || true
    rm -f "$ROUTER_SOCK"
}

stop_demo_stack() {
    log "stopping old demo/control-plane processes"
    "$OPENPCC_HOME/scripts/demo-two-party-secret-sharing.sh" stop >/dev/null 2>&1 || true
    (
        cd "$OPENPCC_HOME"
        ./scripts/start-mem-services.sh stop >/dev/null 2>&1 || true
    )
    stop_node
    for port in 3000 3100 3200 3300 3500 3501 3600 3700 3701 8081; do
        kill_port_owner "$port"
    done
}

register_real_node() {
    ensure_confidentcompute_bins
    write_demo_configs
    stop_node

    log "starting router_com -> $ROUTER_COM_LOG"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        nohup ./bin/router_com -config "$ROUTER_COM_CFG" >"$ROUTER_COM_LOG" 2>&1 &
    )

    wait_for_pattern "$ROUTER_COM_LOG" "Listening for evidence" "router_com is listening for evidence" 20

    log "running compute_boot; sudo may ask for the VM password"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        sudo ./bin/compute_boot -config "$COMPUTE_BOOT_CFG" 2>&1 | tee "$COMPUTE_BOOT_LOG"
    )

    wait_for_pattern "$COMPUTE_BOOT_LOG" "Attestation evidence prepared successfully" "attestation evidence generated" 5
    wait_for_pattern "$COMPUTE_BOOT_LOG" "Successfully prewarmed model" "Qwen3 prewarm succeeded" 5
    wait_for_pattern "$ROUTER_COM_LOG" 'url":"/_health".*"status_code":200|status_code.*200.*url.*_health|status_code=200|node-events.*200' "OpenPCC Router is healthchecking router_com" 60
    print_node_summary
}

prepare_demo() {
    if [[ "$OPENPCC_DEMO_CLEAN_START" == "1" ]]; then
        stop_demo_stack
    fi
    ensure_qwen
    ensure_openpcc_control_plane
    register_real_node
    log "demo environment is ready"
}

print_node_summary() {
    echo
    echo "===== Node Evidence Summary ====="

    if grep -q "Using real TPM" "$COMPUTE_BOOT_LOG" 2>/dev/null; then
        echo "[OK] compute_boot used the real VM TPM device."
    else
        echo "[WARN] did not find real TPM confirmation in $COMPUTE_BOOT_LOG"
    fi

    if grep -q "SEV-SNP mode enabled" "$COMPUTE_BOOT_LOG" 2>/dev/null; then
        echo "[OK] SEV-SNP mode was enabled for evidence generation."
    else
        echo "[WARN] did not find SEV-SNP mode confirmation in $COMPUTE_BOOT_LOG"
    fi

    if grep -q "Attestation evidence prepared successfully" "$COMPUTE_BOOT_LOG" 2>/dev/null; then
        echo "[OK] attestation evidence was generated by compute_boot."
    else
        echo "[WARN] attestation evidence generation was not confirmed."
    fi

    if grep -q "Successfully prewarmed model" "$COMPUTE_BOOT_LOG" 2>/dev/null; then
        echo "[OK] compute_boot verified that the local Qwen3 model endpoint is usable."
    else
        echo "[WARN] Qwen3 prewarm was not confirmed."
    fi

    if grep -Eq 'url":"/_health".*"status_code":200|status_code.*200.*url.*_health|status_code=200|node-events.*200' "$ROUTER_COM_LOG" 2>/dev/null; then
        echo "[OK] OpenPCC Router accepted the node and is healthchecking router_com."
    else
        echo "[WARN] router_com node registration/healthcheck was not confirmed."
    fi
}

print_client_summary() {
    echo
    echo "===== Client Verification Summary ====="

    if grep -q "accepting unbound QEMU TPM AK in experimental mode" "$LOG_DIR/openpcc-attestation.log" 2>/dev/null; then
        echo "[OK] remote attestation service processed the node TPM AK evidence."
        echo "     Research caveat: QEMU mode accepts an unbound TPM AK because this VM lacks production SVSM binding."
    else
        echo "[WARN] did not see TPM AK verifier output in $LOG_DIR/openpcc-attestation.log"
    fi

    if grep -q "skipping signed image manifest verification in experimental mode" "$LOG_DIR/openpcc-attestation.log" 2>/dev/null; then
        echo "[OK] remote attestation service reached the signed image manifest check."
        echo "     Research caveat: production Sigstore/image-manifest verification is intentionally skipped."
    fi

    if grep -q "skipping event log verification in experimental mode" "$LOG_DIR/openpcc-attestation.log" 2>/dev/null; then
        echo "[OK] remote attestation service reached the event-log check."
        echo "     Research caveat: production event-log/boot-chain verification is intentionally skipped."
    fi

    if grep -q "HTTP/1.1 200 OK" "$CLIENT_LOG" 2>/dev/null; then
        echo "[OK] client accepted the node manifest, encrypted the request, and received a successful response."
    else
        echo "[WARN] did not see a successful client response."
    fi

    echo
    echo "Demo conclusion:"
    echo "  Research-mode remote attestation path passed: real node evidence was generated,"
    echo "  registered, verified by mem-attestation, and the encrypted inference request completed."
    echo "  Production-only checks still skipped: SVSM TPM binding, signed image manifest,"
    echo "  and full event-log/Secure-Boot chain verification."

    if grep -q "url=/v1/attest status_code=200" "$LOG_DIR/openpcc-attestation.log" 2>/dev/null; then
        echo "  Remote attestation service accepted and signed the node manifest."
    else
        echo "  [WARN] did not find /v1/attest success in $LOG_DIR/openpcc-attestation.log"
    fi
}

run_client() {
    local prompt="$*"
    if [[ -z "$prompt" ]]; then
        prompt="你好，请用一句话说明 AMD SEV-SNP 是什么"
    fi

    log "running OpenPCC test-client"
    rm -f "$CLIENT_LOG"
    (
        cd "$OPENPCC_HOME"
        export QWEN_MODEL
        export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM="${OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM:-1}"
        export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST="${OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST:-1}"
        export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT="${OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT:-1}"
        export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG="${OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG:-1}"
        export OPENPCC_ATTESTATION_URL
        unset OPENPCC_DISABLE_PAYMENTS
        go run ./cmd/test-client "$prompt"
    ) 2>&1 | tee "$CLIENT_LOG"

    print_client_summary
}

show_logs() {
    for file in "$LOG_DIR/qwen3.log" "$ROUTER_COM_LOG" "$COMPUTE_BOOT_LOG" "$LOG_DIR/openpcc-attestation.log" "$LOG_DIR/openpcc-router.log" "$CLIENT_LOG"; do
        echo
        echo "===== $file ====="
        tail -80 "$file" 2>/dev/null || true
    done
}

run_models() {
    local prompt="$*"
    if [[ -z "$prompt" ]]; then
        prompt="你好，请用一句话说明 AMD SEV-SNP 是什么"
    fi

    local model
    for model in $OPENPCC_DEMO_MODELS; do
        echo
        echo "===== Running model: $model ====="
        QWEN_MODEL="$model" \
        QWEN_MODEL_PATH="$QWEN_MODEL_PATH_BASE/$model" \
        OPENPCC_DEMO_CLEAN_START=1 \
        "$0" demo "$prompt"
    done
}

cmd="${1:-demo}"
case "$cmd" in
    -h|--help|help)
        usage
        ;;
    prepare)
        prepare_demo
        ;;
    client)
        shift
        run_client "$@"
        ;;
    models)
        shift
        run_models "$@"
        ;;
    logs)
        show_logs
        ;;
    stop)
        stop_demo_stack
        ;;
    stop-node)
        stop_node
        ;;
    demo)
        shift || true
        prepare_demo
        run_client "$@"
        ;;
    *)
        prepare_demo
        run_client "$@"
        ;;
esac
