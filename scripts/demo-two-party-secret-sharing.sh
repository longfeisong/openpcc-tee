#!/bin/bash
# Run two local mem-compute nodes and demonstrate additive secret sharing.
#
# Usage:
#   ./scripts/demo-two-party-secret-sharing.sh 12345
#   ./scripts/demo-two-party-secret-sharing.sh demo 12345 my-key
#   ./scripts/demo-two-party-secret-sharing.sh status
#   ./scripts/demo-two-party-secret-sharing.sh stop

set -euo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
RUN_DIR="${OPENPCC_TWO_PARTY_RUN_DIR:-/tmp/openpcc-two-party}"
LOG_DIR="${OPENPCC_TWO_PARTY_LOG_DIR:-$RUN_DIR/logs}"
SHARE_ROOT="${OPENPCC_TWO_PARTY_SHARE_DIR:-$RUN_DIR/shares}"
MODULUS="${OPENPCC_SHARE_MODULUS:-2147483647}"
PARTY_A_PORT="${OPENPCC_PARTY_A_PORT:-3700}"
PARTY_B_PORT="${OPENPCC_PARTY_B_PORT:-3701}"
DEMO_MODEL="${OPENPCC_TWO_PARTY_MODEL:-two-party-secret-sharing-demo}"

log() { printf '[two-party %s] %s\n' "$(date +%H:%M:%S)" "$*"; }
die() { log "ERROR: $*"; exit 1; }

usage() {
    cat <<EOF
Usage:
  $0 [secret] [key]
  $0 demo [secret] [key]
  $0 start
  $0 status
  $0 stop

Environment:
  OPENPCC_PARTY_A_PORT       default: 3700
  OPENPCC_PARTY_B_PORT       default: 3701
  OPENPCC_SHARE_MODULUS      default: 2147483647
  OPENPCC_TWO_PARTY_RUN_DIR  default: /tmp/openpcc-two-party
  OPENPCC_TWO_PARTY_MODEL    default: two-party-secret-sharing-demo
EOF
}

pid_alive() {
    local pid_file="$1"
    [[ -f "$pid_file" ]] && kill -0 "$(cat "$pid_file")" 2>/dev/null
}

port_listening() {
    local port="$1"
    ss -tln 2>/dev/null | grep -q ":${port} "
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

wait_for_health() {
    local port="$1"
    local label="$2"

    for _ in $(seq 1 60); do
        if curl -fsS "http://127.0.0.1:${port}/_health" >/dev/null 2>&1; then
            log "$label is healthy on port $port"
            return 0
        fi
        sleep 1
    done

    tail -80 "$LOG_DIR/${label}.log" 2>/dev/null || true
    die "$label did not become healthy on port $port"
}

start_control_plane() {
    log "starting OpenPCC local control plane without the default compute node"
    (
        cd "$OPENPCC_HOME"
        OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
    )
}

start_party() {
    local label="$1"
    local port="$2"
    local pid_file="$RUN_DIR/${label}.pid"
    local share_dir="$SHARE_ROOT/${label}"
    local log_file="$LOG_DIR/${label}.log"

    mkdir -p "$LOG_DIR" "$share_dir"

    if pid_alive "$pid_file"; then
        log "skip $label; already running with pid $(cat "$pid_file")"
        wait_for_health "$port" "$label"
        return 0
    fi

    if port_listening "$port"; then
        die "port $port is already in use; run '$0 stop' or choose another OPENPCC_PARTY_*_PORT"
    fi

    log "starting $label on port $port -> $log_file"
    (
        cd "$OPENPCC_HOME"
        OPENPCC_MEM_COMPUTE_NODE_NAME="$label" \
        OPENPCC_MEM_COMPUTE_PORT="$port" \
        OPENPCC_MEM_COMPUTE_SHARE_DIR="$share_dir" \
        OPENPCC_MEM_COMPUTE_ROUTER_URL="http://localhost:3600" \
        QWEN_MODEL="$DEMO_MODEL" \
        nohup go run -tags=include_fake_attestation ./cmd/mem-compute >"$log_file" 2>&1 &
        echo $! >"$pid_file"
    )

    wait_for_health "$port" "$label"
}

cmd_start() {
    mkdir -p "$RUN_DIR" "$LOG_DIR" "$SHARE_ROOT"
    start_control_plane
    start_party "party-a" "$PARTY_A_PORT"
    start_party "party-b" "$PARTY_B_PORT"
    log "two compute nodes are running"
}

cmd_stop() {
    for label in party-a party-b; do
        local pid_file="$RUN_DIR/${label}.pid"
        if pid_alive "$pid_file"; then
            log "stopping $label pid $(cat "$pid_file")"
            kill "$(cat "$pid_file")" 2>/dev/null || true
        fi
        rm -f "$pid_file"
    done
    kill_port_owner "$PARTY_A_PORT"
    kill_port_owner "$PARTY_B_PORT"
    log "stopped two-party compute nodes"
}

cmd_status() {
    log "compute node processes:"
    for label in party-a party-b; do
        local pid_file="$RUN_DIR/${label}.pid"
        if pid_alive "$pid_file"; then
            echo "  $label pid=$(cat "$pid_file")"
        else
            echo "  $label stopped"
        fi
    done
    log "listening ports:"
    ss -tlnp 2>/dev/null | grep -E ":(${PARTY_A_PORT}|${PARTY_B_PORT}) " || echo "  (none matched)"
}

normalize_key() {
    local key="$1"
    [[ "$key" =~ ^[A-Za-z0-9._-]+$ ]] || die "key may only contain letters, numbers, dots, underscores, and dashes"
    printf '%s' "$key"
}

make_shares() {
    python3 - "$1" "$MODULUS" <<'PY'
import secrets
import sys

secret = int(sys.argv[1])
modulus = int(sys.argv[2])
if modulus <= 1:
    raise SystemExit("modulus must be greater than 1")

secret = secret % modulus
share_a = secrets.randbelow(modulus)
share_b = (secret - share_a) % modulus
print(secret, share_a, share_b)
PY
}

post_share() {
    local port="$1"
    local key="$2"
    local share="$3"
    curl -fsS \
        -X POST \
        -H "Content-Type: application/json" \
        --data "{\"share\":${share},\"modulus\":${MODULUS}}" \
        "http://127.0.0.1:${port}/_demo/shares/${key}"
}

get_result() {
    local port="$1"
    local key="$2"
    curl -fsS "http://127.0.0.1:${port}/_demo/shares/${key}/result"
}

cmd_demo() {
    local secret="${1:-12345}"
    local key="${2:-demo-$(date +%Y%m%d%H%M%S)}"
    key="$(normalize_key "$key")"

    read -r normalized_secret share_a share_b < <(make_shares "$secret")

    cmd_start

    post_share "$PARTY_A_PORT" "$key" "$share_a" >/dev/null
    post_share "$PARTY_B_PORT" "$key" "$share_b" >/dev/null

    local result_a
    local result_b
    result_a="$(get_result "$PARTY_A_PORT" "$key")"
    result_b="$(get_result "$PARTY_B_PORT" "$key")"

    python3 - "$result_a" "$result_b" "$MODULUS" "$normalized_secret" "$SHARE_ROOT" "$key" <<'PY'
import json
import sys

party_a = json.loads(sys.argv[1])
party_b = json.loads(sys.argv[2])
modulus = int(sys.argv[3])
secret = int(sys.argv[4])
share_root = sys.argv[5]
key = sys.argv[6]
result = (int(party_a["local_result"]) + int(party_b["local_result"])) % modulus

print()
print("===== Two-party Secret Sharing Demo =====")
print(f"key: {key}")
print(f"modulus: {modulus}")
print(f"input secret mod modulus: {secret}")
print(f"party-a local result: {party_a['local_result']}")
print(f"party-b local result: {party_b['local_result']}")
print(f"reconstructed result: {result}")
print()
print(f"party-a share saved: {share_root}/party-a/{key}.json")
print(f"party-b share saved: {share_root}/party-b/{key}.json")
PY
}

case "${1:-demo}" in
    demo)
        shift
        cmd_demo "$@"
        ;;
    start)
        cmd_start
        ;;
    prepare)
        cmd_start
        ;;
    stop)
        cmd_stop
        ;;
    status)
        cmd_status
        ;;
    -h|--help|help)
        usage
        ;;
    *)
        cmd_demo "$@"
        ;;
esac
