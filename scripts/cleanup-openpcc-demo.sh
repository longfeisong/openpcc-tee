#!/bin/bash
# Stop OpenPCC demo services and stale compute-node processes.
#
# Usage:
#   ./scripts/cleanup-openpcc-demo.sh
#   ./scripts/cleanup-openpcc-demo.sh all
#   ./scripts/cleanup-openpcc-demo.sh control-plane
#   ./scripts/cleanup-openpcc-demo.sh nodes
#   ./scripts/cleanup-openpcc-demo.sh status
#
# By default this does not stop llama-server/Qwen on port 8000. Set
# OPENPCC_CLEANUP_QWEN=1 when a full model-server restart is desired.

set -euo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
CONTROL_PLANE_PORTS="${OPENPCC_CLEANUP_CONTROL_PLANE_PORTS:-3000 3100 3200 3300 3500 3501 3600}"
NODE_PORTS="${OPENPCC_CLEANUP_NODE_PORTS:-3700 3701 8081}"
QWEN_PORT="${QWEN_PORT:-8000}"
MODE="${1:-all}"

log() { printf '[cleanup %s] %s\n' "$(date +%H:%M:%S)" "$*"; }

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

stop_patterns() {
    pkill -f "go run ./cmd/mem-" 2>/dev/null || true
    pkill -f "go run ./cmd/ohttp-relay" 2>/dev/null || true
    pkill -f "go run -tags=include_fake_attestation ./cmd/mem-compute" 2>/dev/null || true
    pkill -f "go run ./cmd/two-party-coordinator" 2>/dev/null || true
    pkill -f "/tmp/go-build.*/exe/mem-" 2>/dev/null || true
    pkill -f "/tmp/go-build.*/exe/ohttp-relay" 2>/dev/null || true
}

stop_control_plane() {
    log "stopping OpenPCC local control plane"
    (
        cd "$OPENPCC_HOME"
        ./scripts/start-mem-services.sh stop >/dev/null 2>&1 || true
    )
    stop_patterns
    pkill -x mem-auth 2>/dev/null || true
    pkill -x ohttp-relay 2>/dev/null || true
    pkill -x mem-gateway 2>/dev/null || true
    pkill -x mem-attestation 2>/dev/null || true
    pkill -x mem-bank 2>/dev/null || true
    pkill -x mem-credithole 2>/dev/null || true
    pkill -x mem-router 2>/dev/null || true

    for port in $CONTROL_PLANE_PORTS; do
        kill_port_owner "$port"
    done
}

stop_nodes() {
    log "stopping demo compute nodes"
    pkill -x router_com 2>/dev/null || true
    pkill -x compute_boot 2>/dev/null || true
    pkill -x mem-compute 2>/dev/null || true
    pkill -f "go run -tags=include_fake_attestation ./cmd/mem-compute" 2>/dev/null || true
    pkill -f "/tmp/go-build.*/exe/mem-compute" 2>/dev/null || true

    rm -f \
        /tmp/router.sock \
        /tmp/router-party-a.sock \
        /tmp/router-party-b.sock \
        /tmp/openpcc-router.sock \
        2>/dev/null || true

    for port in $NODE_PORTS; do
        kill_port_owner "$port"
    done
}

stop_qwen() {
    if [[ "${OPENPCC_CLEANUP_QWEN:-0}" != "1" ]]; then
        log "skip llama-server/Qwen stop (set OPENPCC_CLEANUP_QWEN=1 to stop it)"
        return 0
    fi

    log "stopping llama-server/Qwen"
    pkill -f "llama-server" 2>/dev/null || true
    kill_port_owner "$QWEN_PORT"
}

show_status() {
    local ports
    ports="$CONTROL_PLANE_PORTS $NODE_PORTS $QWEN_PORT"
    log "listening demo ports:"
    # shellcheck disable=SC2086
    ss -ltnp 2>/dev/null | grep -E ":($(echo $ports | tr ' ' '|')) " || echo "  (none matched)"

    log "demo processes:"
    ps aux | grep -E '(go run \./cmd/(mem-|ohttp-relay|two-party-coordinator)|/exe/(mem-|ohttp-relay)|[[:space:]](mem-|ohttp-relay|router_com|compute_boot|llama-server)([[:space:]]|$))' | grep -v grep || echo "  (none)"
}

usage() {
    cat <<EOF
Usage:
  $0 [all|control-plane|nodes|status]

Environment:
  OPENPCC_CLEANUP_CONTROL_PLANE_PORTS default: "$CONTROL_PLANE_PORTS"
  OPENPCC_CLEANUP_NODE_PORTS          default: "$NODE_PORTS"
  OPENPCC_CLEANUP_QWEN                default: 0
  QWEN_PORT                           default: 8000
EOF
}

case "$MODE" in
    all)
        stop_nodes
        stop_control_plane
        stop_qwen
        log "cleanup complete"
        ;;
    control-plane)
        stop_control_plane
        log "control plane cleanup complete"
        ;;
    nodes)
        stop_nodes
        log "node cleanup complete"
        ;;
    status)
        show_status
        ;;
    -h|--help|help)
        usage
        ;;
    *)
        usage
        exit 1
        ;;
esac
