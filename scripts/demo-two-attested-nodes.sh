#!/bin/bash
# Demonstrate two real ConfidentCompute nodes registering with OpenPCC and
# passing remote attestation.
#
# Usage:
#   ./scripts/demo-two-attested-nodes.sh
#   ./scripts/demo-two-attested-nodes.sh prepare
#   ./scripts/demo-two-attested-nodes.sh verify
#   ./scripts/demo-two-attested-nodes.sh logs
#   ./scripts/demo-two-attested-nodes.sh stop

set -Eeuo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
CONFIDENTCOMPUTE_HOME="${CONFIDENTCOMPUTE_HOME:-$HOME/confidentcompute}"
LOG_DIR="${OPENPCC_TWO_NODE_LOG_DIR:-/tmp/openpcc-two-attested}"
QWEN_PORT="${QWEN_PORT:-8000}"
QWEN_MODEL="${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
QWEN_MODEL_PATH="${QWEN_MODEL_PATH:-$HOME/models/qwen/$QWEN_MODEL}"
OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
OPENPCC_TWO_NODE_CLEAN_START="${OPENPCC_TWO_NODE_CLEAN_START:-1}"
OPENPCC_REBUILD_CONFIDENTCOMPUTE="${OPENPCC_REBUILD_CONFIDENTCOMPUTE:-1}"
NODE_A_NAME="${OPENPCC_NODE_A_NAME:-party-a}"
NODE_B_NAME="${OPENPCC_NODE_B_NAME:-party-b}"
NODE_A_PORT="${OPENPCC_NODE_A_PORT:-3700}"
NODE_B_PORT="${OPENPCC_NODE_B_PORT:-3701}"
NODE_A_SOCK="${OPENPCC_NODE_A_SOCK:-/tmp/router-party-a.sock}"
NODE_B_SOCK="${OPENPCC_NODE_B_SOCK:-/tmp/router-party-b.sock}"
DEFAULT_MODEL="Qwen3-0.6B-Q8_0.gguf"

log() { printf '[two-attest %s] %s\n' "$(date +%H:%M:%S)" "$*"; }
die() { log "ERROR: $*"; exit 1; }

usage() {
    cat <<EOF
Usage:
  $0
  $0 prepare
  $0 verify
  $0 logs
  $0 stop

Environment:
  CONFIDENTCOMPUTE_HOME       default: $HOME/confidentcompute
  QWEN_MODEL                  default: Qwen3-0.6B-Q8_0.gguf
  QWEN_MODEL_PATH             default: ~/models/qwen/\$QWEN_MODEL
  OPENPCC_ATTESTATION_URL     default: http://localhost:3300
  OPENPCC_TWO_NODE_LOG_DIR    default: /tmp/openpcc-two-attested
  OPENPCC_NODE_A_PORT         default: 3700
  OPENPCC_NODE_B_PORT         default: 3701
  OPENPCC_NODE_A_SOCK         default: /tmp/router-party-a.sock
  OPENPCC_NODE_B_SOCK         default: /tmp/router-party-b.sock
  OPENPCC_REBUILD_CONFIDENTCOMPUTE default: 1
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
    if [[ "$OPENPCC_REBUILD_CONFIDENTCOMPUTE" != "1" &&
          -x "$CONFIDENTCOMPUTE_HOME/bin/router_com" &&
          -x "$CONFIDENTCOMPUTE_HOME/bin/compute_boot" &&
          -x "$CONFIDENTCOMPUTE_HOME/bin/compute_worker" ]]; then
        return 0
    fi

    log "building ConfidentCompute binaries"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        mkdir -p ./bin
        go build -o ./bin/compute_worker ./cmd/compute_worker
        go build -o ./bin/router_com ./cmd/router_com
        go build -o ./bin/compute_boot ./cmd/compute_boot
    )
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
        export OPENPCC_LOG_DIR="$LOG_DIR"
        export OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM="${OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM:-1}"
        export OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST="${OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST:-1}"
        export OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT="${OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT:-1}"
        export OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG="${OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG:-1}"
        OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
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

write_node_configs() {
    local name="$1"
    local port="$2"
    local sock="$3"
    local router_src="$CONFIDENTCOMPUTE_HOME/cmd/router_com/config.minimal.yaml"
    local boot_src="$CONFIDENTCOMPUTE_HOME/cmd/compute_boot/config.minimal.yaml"
    local router_dst="$LOG_DIR/router_com.${name}.yaml"
    local boot_dst="$LOG_DIR/compute_boot.${name}.yaml"

    require_path "$router_src"
    require_path "$boot_src"

    python3 - "$router_src" "$router_dst" "$boot_src" "$boot_dst" "$DEFAULT_MODEL" "$QWEN_MODEL" "$port" "$sock" <<'PY'
from pathlib import Path
import re
import sys

router_src, router_dst, boot_src, boot_dst, old_model, new_model, port, sock = sys.argv[1:]

def replace_http_port(text):
    match = re.search(r"(?ms)^http:\n(?P<body>(?:^[ \t]+.*\n?)*)", text)
    if not match:
        return text
    body = match.group("body")
    new_body, count = re.subn(r"(?m)^([ \t]*port:[ \t]*).*$", rf"\g<1>{port}", body, count=1)
    if count == 0:
        return text
    return text[:match.start("body")] + new_body + text[match.end("body"):]

def rewrite(text):
    text = text.replace(old_model, new_model)
    text = text.replace("/tmp/router.sock", sock)
    text = text.replace("http://localhost:3700", f"http://localhost:{port}")
    text = text.replace("http://127.0.0.1:3700", f"http://127.0.0.1:{port}")
    text = re.sub(r"(?m)^([ \t]*node_target_url:[ \t]*).*$", rf"\g<1>http://localhost:{port}/generate", text)
    text = re.sub(r"(?m)^([ \t]*node_healthcheck_url:[ \t]*).*$", rf"\g<1>http://localhost:{port}/_health", text)
    return replace_http_port(text)

Path(router_dst).write_text(rewrite(Path(router_src).read_text()))
Path(boot_dst).write_text(rewrite(Path(boot_src).read_text()))
PY

    echo "$router_dst $boot_dst"
}

stop_nodes() {
    log "stopping existing two-node ConfidentCompute processes"
    pkill -x router_com 2>/dev/null || true
    pkill -x compute_boot 2>/dev/null || true
    rm -f "$NODE_A_SOCK" "$NODE_B_SOCK" /tmp/router.sock
    kill_port_owner "$NODE_A_PORT"
    kill_port_owner "$NODE_B_PORT"
}

stop_stack() {
    stop_nodes
    (
        cd "$OPENPCC_HOME"
        OPENPCC_LOG_DIR="$LOG_DIR" ./scripts/start-mem-services.sh stop >/dev/null 2>&1 || true
    )
    for port in 3000 3100 3200 3300 3500 3501 3600; do
        kill_port_owner "$port"
    done
    log "stopped two-node attestation demo"
}

start_node() {
    local name="$1"
    local port="$2"
    local sock="$3"
    local router_log="$LOG_DIR/router_com.${name}.log"
    local boot_log="$LOG_DIR/compute_boot.${name}.log"
    local configs
    local router_cfg
    local boot_cfg

    configs="$(write_node_configs "$name" "$port" "$sock")"
    router_cfg="$(echo "$configs" | awk '{print $1}')"
    boot_cfg="$(echo "$configs" | awk '{print $2}')"

    rm -f "$sock"

    log "starting $name router_com on port $port -> $router_log"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        export CONFIDENTCOMPUTE_SECRET_SHARE_NODE_NAME="$name"
        export CONFIDENTCOMPUTE_SECRET_SHARE_DIR="$LOG_DIR/shares/$name"
        nohup ./bin/router_com -config "$router_cfg" >"$router_log" 2>&1 &
    )

    wait_for_pattern "$router_log" "Listening for evidence" "$name router_com is listening for evidence" 20

    log "running $name compute_boot; sudo may ask for the VM password"
    (
        cd "$CONFIDENTCOMPUTE_HOME"
        sudo ./bin/compute_boot -config "$boot_cfg" 2>&1 | tee "$boot_log"
    )

    wait_for_pattern "$boot_log" "Attestation evidence prepared successfully" "$name generated attestation evidence" 10
    wait_for_pattern "$boot_log" "Successfully prewarmed model" "$name prewarmed model endpoint" 10
    wait_for_pattern "$router_log" 'url":"/_health".*"status_code":200|status_code.*200.*url.*_health|status_code=200|node-events.*200' "$name is accepted and healthchecked by OpenPCC Router" 60
}

prepare_demo() {
    mkdir -p "$LOG_DIR"
    if [[ "$OPENPCC_TWO_NODE_CLEAN_START" == "1" ]]; then
        stop_stack
    fi
    ensure_confidentcompute_bins
    ensure_qwen
    ensure_openpcc_control_plane
    start_node "$NODE_A_NAME" "$NODE_A_PORT" "$NODE_A_SOCK"
    start_node "$NODE_B_NAME" "$NODE_B_PORT" "$NODE_B_SOCK"
    verify_demo
}

verify_demo() {
    log "verifying that two nodes pass remote attestation"
    local output
    local status
    for _ in $(seq 1 30); do
        set +e
        output="$(
            cd "$OPENPCC_HOME"
            export QWEN_MODEL
            export OPENPCC_ATTESTATION_URL
            go run ./cmd/verify-two-attested-nodes \
                -model "$QWEN_MODEL" \
                -required 2 \
                -router-url "http://localhost:3600" \
                -attestation-url "$OPENPCC_ATTESTATION_URL" 2>&1
        )"
        status=$?
        set -e

        if [[ "$status" -eq 0 ]]; then
            printf '%s\n' "$output"
            return 0
        fi

        if grep -q "router returned 1 matching node" <<<"$output"; then
            log "waiting for both nodes to collect enough successful healthchecks"
            sleep 2
            continue
        fi

        printf '%s\n' "$output"
        return "$status"
    done

    printf '%s\n' "$output"
    return "$status"
}

show_logs() {
    for file in \
        "$LOG_DIR/openpcc-attestation.log" \
        "$LOG_DIR/openpcc-router.log" \
        "$LOG_DIR/router_com.${NODE_A_NAME}.log" \
        "$LOG_DIR/compute_boot.${NODE_A_NAME}.log" \
        "$LOG_DIR/router_com.${NODE_B_NAME}.log" \
        "$LOG_DIR/compute_boot.${NODE_B_NAME}.log"; do
        echo
        echo "===== $file ====="
        tail -100 "$file" 2>/dev/null || true
    done
}

case "${1:-prepare}" in
    -h|--help|help)
        usage
        ;;
    prepare|demo)
        prepare_demo
        ;;
    verify)
        verify_demo
        ;;
    logs)
        show_logs
        ;;
    stop)
        stop_stack
        ;;
    *)
        usage
        exit 1
        ;;
esac
