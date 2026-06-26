#!/bin/bash
# Demonstrate additive secret-share storage on two real attested ConfidentCompute nodes.
#
# Usage:
#   ./scripts/demo-two-real-secret-sharing.sh 12345
#   ./scripts/demo-two-real-secret-sharing.sh demo 12345 my-key
#   ./scripts/demo-two-real-secret-sharing.sh prepare
#   ./scripts/demo-two-real-secret-sharing.sh verify
#   ./scripts/demo-two-real-secret-sharing.sh logs
#   ./scripts/demo-two-real-secret-sharing.sh stop

set -Eeuo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
LOG_DIR="${OPENPCC_TWO_NODE_LOG_DIR:-/tmp/openpcc-two-attested}"
SHARE_ROOT="${OPENPCC_TWO_NODE_SHARE_DIR:-$LOG_DIR/shares}"
MODULUS="${OPENPCC_SHARE_MODULUS:-2147483647}"
NODE_A_NAME="${OPENPCC_NODE_A_NAME:-party-a}"
NODE_B_NAME="${OPENPCC_NODE_B_NAME:-party-b}"
NODE_A_PORT="${OPENPCC_NODE_A_PORT:-3700}"
NODE_B_PORT="${OPENPCC_NODE_B_PORT:-3701}"
ATTEST_SCRIPT="$OPENPCC_HOME/scripts/demo-two-attested-nodes.sh"

log() { printf '[two-real-share %s] %s\n' "$(date +%H:%M:%S)" "$*"; }
die() { log "ERROR: $*"; exit 1; }

usage() {
    cat <<EOF
Usage:
  $0 [secret] [key]
  $0 demo [secret] [key]
  $0 prepare
  $0 verify
  $0 logs
  $0 stop

Environment:
  OPENPCC_TWO_NODE_LOG_DIR      default: /tmp/openpcc-two-attested
  OPENPCC_TWO_NODE_SHARE_DIR    default: \$OPENPCC_TWO_NODE_LOG_DIR/shares
  OPENPCC_SHARE_MODULUS         default: 2147483647
  OPENPCC_NODE_A_NAME           default: party-a
  OPENPCC_NODE_B_NAME           default: party-b
  OPENPCC_NODE_A_PORT           default: 3700
  OPENPCC_NODE_B_PORT           default: 3701
  OPENPCC_SKIP_TWO_NODE_PREPARE default: 0
EOF
}

require_path() {
    [[ -e "$1" ]] || die "missing $1"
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

try:
    secret = int(sys.argv[1])
    modulus = int(sys.argv[2])
except ValueError as exc:
    raise SystemExit(f"secret and modulus must be integers: {exc}")

if modulus <= 1:
    raise SystemExit("modulus must be greater than 1")

secret = secret % modulus
share_a = secrets.randbelow(modulus)
share_b = (secret - share_a) % modulus
print(secret, share_a, share_b)
PY
}

prepare_nodes() {
    require_path "$ATTEST_SCRIPT"
    if [[ "${OPENPCC_SKIP_TWO_NODE_PREPARE:-0}" == "1" ]]; then
        log "skipping prepare; verifying already-running attested nodes"
        "$ATTEST_SCRIPT" verify
        return 0
    fi

    log "preparing and remotely attesting two real ConfidentCompute nodes"
    "$ATTEST_SCRIPT" prepare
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

    local normalized_secret
    local share_a
    local share_b
    read -r normalized_secret share_a share_b < <(make_shares "$secret")

    prepare_nodes

    post_share "$NODE_A_PORT" "$key" "$share_a" >/dev/null
    post_share "$NODE_B_PORT" "$key" "$share_b" >/dev/null

    local result_a
    local result_b
    result_a="$(get_result "$NODE_A_PORT" "$key")"
    result_b="$(get_result "$NODE_B_PORT" "$key")"

    python3 - "$result_a" "$result_b" "$MODULUS" "$normalized_secret" "$SHARE_ROOT" "$key" "$NODE_A_NAME" "$NODE_B_NAME" <<'PY'
import json
import sys

party_a = json.loads(sys.argv[1])
party_b = json.loads(sys.argv[2])
modulus = int(sys.argv[3])
secret = int(sys.argv[4])
share_root = sys.argv[5]
key = sys.argv[6]
node_a = sys.argv[7]
node_b = sys.argv[8]
result = (int(party_a["local_result"]) + int(party_b["local_result"])) % modulus

print()
print("===== Two Real Attested Nodes Secret Sharing Demo =====")
print(f"key: {key}")
print(f"modulus: {modulus}")
print(f"input secret mod modulus: {secret}")
print(f"{node_a} local result: {party_a['local_result']}")
print(f"{node_b} local result: {party_b['local_result']}")
print(f"reconstructed result: {result}")
print()
print(f"{node_a} share saved: {share_root}/{node_a}/{key}.json")
print(f"{node_b} share saved: {share_root}/{node_b}/{key}.json")
PY
}

case "${1:-demo}" in
    demo)
        shift
        cmd_demo "$@"
        ;;
    prepare)
        prepare_nodes
        ;;
    verify)
        "$ATTEST_SCRIPT" verify
        ;;
    logs)
        "$ATTEST_SCRIPT" logs
        ;;
    stop)
        "$ATTEST_SCRIPT" stop
        ;;
    -h|--help|help)
        usage
        ;;
    *)
        cmd_demo "$@"
        ;;
esac
