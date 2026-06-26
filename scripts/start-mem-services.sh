#!/bin/bash
# Start in-memory OpenPCC services for local dev (background).
# Usage: ./scripts/start-mem-services.sh [start|stop|status]
# Set OPENPCC_SKIP_MEM_COMPUTE=1 when using a real confidentcompute node.

set -euo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
LOG_DIR="${OPENPCC_LOG_DIR:-/tmp}"
FAKE_TAGS="-tags=include_fake_attestation"

log() { echo "[$(date +%H:%M:%S)] $*"; }

port_listening() {
    local port="$1"
    ss -tln 2>/dev/null | grep -q ":${port} "
}

start_one() {
    local name="$1"
    local port="$2"
    shift 2
    local logfile="$LOG_DIR/openpcc-${name}.log"
    if pgrep -f "$*" >/dev/null 2>&1; then
        log "skip $name (already running)"
        return 0
    fi
    if [[ -n "$port" ]] && port_listening "$port"; then
        log "WARN: skip $name — port $port already in use (duplicate manual start? run: $0 stop)"
        return 1
    fi
    log "start $name -> $logfile"
    cd "$OPENPCC_HOME"
    nohup "$@" >"$logfile" 2>&1 &
    sleep 1
}

stop_pattern() {
    local pattern="$1"
    pkill -f "$pattern" 2>/dev/null || true
}

cmd_start() {
    mkdir -p "$LOG_DIR"
    # Order matters: relay before gateway; router before compute.
    start_one auth        3000 go run ./cmd/mem-auth
    start_one ohttp-relay 3100 go run ./cmd/ohttp-relay
    start_one gateway     3200 go run ./cmd/mem-gateway
    start_one attestation 3300 go run ./cmd/mem-attestation
    start_one bank        3500 go run ./cmd/mem-bank
    start_one credithole  3501 go run ./cmd/mem-credithole
    start_one router      3600 go run ./cmd/mem-router
    if [[ "${OPENPCC_SKIP_MEM_COMPUTE:-}" == "1" ]]; then
        log "skip compute (OPENPCC_SKIP_MEM_COMPUTE=1)"
    else
        start_one compute 3700 go run $FAKE_TAGS ./cmd/mem-compute
    fi
    log "done. check: $0 status"
}

cmd_stop() {
    stop_pattern "go run ./cmd/mem-"
    stop_pattern "go run ./cmd/ohttp-relay"
    stop_pattern "/tmp/go-build.*/exe/mem-"
    stop_pattern "/tmp/go-build.*/exe/ohttp-relay"
    pkill -x mem-auth 2>/dev/null || true
    pkill -x ohttp-relay 2>/dev/null || true
    pkill -x mem-gateway 2>/dev/null || true
    pkill -x mem-attestation 2>/dev/null || true
    pkill -x mem-bank 2>/dev/null || true
    pkill -x mem-credithole 2>/dev/null || true
    pkill -x mem-router 2>/dev/null || true
    pkill -x mem-compute 2>/dev/null || true
    log "stopped mem services"
}

cmd_status() {
    local ports="3000 3100 3200 3300 3500 3501 3600 3700"
    log "listening ports:"
    ss -tlnp 2>/dev/null | grep -E ":($(echo "$ports" | tr ' ' '|')) " || echo "  (none matched)"
    log "processes:"
    ps aux | grep -E '(go run \./cmd/(mem-|ohttp-relay)|/exe/(mem-|ohttp-relay)|[[:space:]](mem-|ohttp-relay)([[:space:]]|$))' | grep -v grep || echo "  (none)"
}

case "${1:-start}" in
    start)  cmd_start ;;
    stop)   cmd_stop ;;
    status) cmd_status ;;
    *)
        echo "Usage: $0 [start|stop|status]"
        exit 1
        ;;
esac
