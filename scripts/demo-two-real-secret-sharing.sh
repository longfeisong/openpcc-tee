#!/bin/bash
# Demonstrate additive secret-share storage on two real attested ConfidentCompute nodes.
#
# Usage:
#   ./scripts/demo-two-real-secret-sharing.sh 12345
#   ./scripts/demo-two-real-secret-sharing.sh demo 12345 my-key
#   ./scripts/demo-two-real-secret-sharing.sh coordinator 12345 my-session
#   ./scripts/demo-two-real-secret-sharing.sh public-linear [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh debug-mlp [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh beaver-mul [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh debug-attention [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh debug-transformer [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh debug-token-gen [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh debug-small-model [session-id]
#   ./scripts/demo-two-real-secret-sharing.sh phase9-plan [args...]
#   ./scripts/demo-two-real-secret-sharing.sh phase10-readiness [args...]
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
  $0 coordinator [secret] [session-id]
  $0 public-linear [session-id]
  $0 debug-mlp [session-id]
  $0 beaver-mul [session-id]
  $0 debug-attention [session-id]
  $0 debug-transformer [session-id]
  $0 debug-token-gen [session-id]
  $0 debug-small-model [session-id]
  $0 phase9-plan [args passed to scripts/two-party-protocol-plan.py]
  $0 phase10-readiness [args passed to scripts/two-party-8b-readiness.py]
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
  OPENPCC_TWO_PARTY_VECTOR      default: 17,19
  OPENPCC_TWO_PARTY_WEIGHTS     default: [[2,3,5],[7,11,13]]
  OPENPCC_FIXED_SCALE_BITS      default: 0; set to e.g. 8 for fixed-point public-linear
  OPENPCC_TWO_PARTY_MLP_W1      default: [[0.5,-0.25,0.75],[1,0.5,-0.5]]
  OPENPCC_TWO_PARTY_MLP_W2      default: [[0.25,-0.5],[0.75,0.25],[-0.5,1]]
  OPENPCC_TWO_PARTY_MAX_ABS_ERROR default: 0.0625 for debug-mlp
  OPENPCC_TWO_PARTY_LEFT        default: 3,5,8 for beaver-mul
  OPENPCC_TWO_PARTY_RIGHT       default: 7,11,13 for beaver-mul
  OPENPCC_TWO_PARTY_ATTENTION_X  JSON float matrix; default seq_len=4 hidden=16
  OPENPCC_TWO_PARTY_ATTENTION_WQ JSON float matrix; default hidden=16
  OPENPCC_TWO_PARTY_ATTENTION_WK JSON float matrix; default hidden=16
  OPENPCC_TWO_PARTY_ATTENTION_WV JSON float matrix; default hidden=16
  OPENPCC_TWO_PARTY_TRANSFORMER_X          JSON float matrix; default seq_len=4 hidden=16
  OPENPCC_TWO_PARTY_TRANSFORMER_WQ/WK/WV   JSON float matrices; default hidden=16
  OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1/W2  JSON float matrices; default 16x32 and 32x16
  OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT comma/JSON float vector; default ones
  OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT comma/JSON float vector; default ones
  OPENPCC_TWO_PARTY_TOKEN_PROMPT            default: red blue
  OPENPCC_TWO_PARTY_TOKEN_VOCAB             default: <bos>,red,blue,green,bright,.
  OPENPCC_TWO_PARTY_GENERATE_TOKENS         default: 4; valid range 2..8
  OPENPCC_TWO_PARTY_TOKEN_EMBEDDING         JSON float matrix; default vocab x 4
  OPENPCC_TWO_PARTY_TOKEN_LM_HEAD           JSON float matrix; default hidden x vocab
  OPENPCC_TWO_PARTY_SMALL_MODEL_CONFIG      JSON file with phase-8 small-model weights
  OPENPCC_TWO_PARTY_SMALL_MODEL_PROFILE     default: tiny-2layer
  OPENPCC_TWO_PARTY_SMALL_MODEL_LAYERS      default: 2
  OPENPCC_TWO_PARTY_PHASE9_ARGS             extra args for phase9-plan
  OPENPCC_TWO_PARTY_PHASE10_ARGS            extra args for phase10-readiness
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

cmd_coordinator() {
    local secret="${1:-12345}"
    local session_id="${2:-}"

    prepare_nodes

    local args=(
        -secret "$secret"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 90s
        -manifest-wait 60s
    )
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running phase-1 coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_public_linear() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation public_linear
        -vector "${OPENPCC_TWO_PARTY_VECTOR:-17,19}"
        -weights "${OPENPCC_TWO_PARTY_WEIGHTS:-[[2,3,5],[7,11,13]]}"
        -fixed-scale-bits "${OPENPCC_FIXED_SCALE_BITS:-0}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 90s
        -manifest-wait 60s
    )
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running public_linear coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_debug_mlp() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation debug_mlp
        -vector "${OPENPCC_TWO_PARTY_VECTOR:-0.5,-1}"
        -mlp-w1 "${OPENPCC_TWO_PARTY_MLP_W1:-[[0.5,-0.25,0.75],[1,0.5,-0.5]]}"
        -mlp-w2 "${OPENPCC_TWO_PARTY_MLP_W2:-[[0.25,-0.5],[0.75,0.25],[-0.5,1]]}"
        -fixed-scale-bits "${OPENPCC_FIXED_SCALE_BITS:-8}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 90s
        -manifest-wait 60s
    )
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running debug_mlp coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_beaver_mul() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation beaver_mul
        -left "${OPENPCC_TWO_PARTY_LEFT:-3,5,8}"
        -right "${OPENPCC_TWO_PARTY_RIGHT:-7,11,13}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 90s
        -manifest-wait 60s
    )
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running beaver_mul coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_debug_attention() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation debug_attention
        -fixed-scale-bits "${OPENPCC_FIXED_SCALE_BITS:-12}"
        -max-abs-error "${OPENPCC_TWO_PARTY_MAX_ABS_ERROR:-0.0625}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 90s
        -manifest-wait 60s
    )
    if [[ -n "${OPENPCC_TWO_PARTY_ATTENTION_X:-}" ]]; then
        args+=(-attention-x "$OPENPCC_TWO_PARTY_ATTENTION_X")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_ATTENTION_WQ:-}" ]]; then
        args+=(-attention-wq "$OPENPCC_TWO_PARTY_ATTENTION_WQ")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_ATTENTION_WK:-}" ]]; then
        args+=(-attention-wk "$OPENPCC_TWO_PARTY_ATTENTION_WK")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_ATTENTION_WV:-}" ]]; then
        args+=(-attention-wv "$OPENPCC_TWO_PARTY_ATTENTION_WV")
    fi
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running debug_attention coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_debug_transformer() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation debug_transformer
        -fixed-scale-bits "${OPENPCC_FIXED_SCALE_BITS:-12}"
        -max-abs-error "${OPENPCC_TWO_PARTY_MAX_ABS_ERROR:-0.0625}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 120s
        -manifest-wait 60s
    )
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_X:-}" ]]; then
        args+=(-transformer-x "$OPENPCC_TWO_PARTY_TRANSFORMER_X")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_WQ:-}" ]]; then
        args+=(-transformer-wq "$OPENPCC_TWO_PARTY_TRANSFORMER_WQ")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_WK:-}" ]]; then
        args+=(-transformer-wk "$OPENPCC_TWO_PARTY_TRANSFORMER_WK")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_WV:-}" ]]; then
        args+=(-transformer-wv "$OPENPCC_TWO_PARTY_TRANSFORMER_WV")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1:-}" ]]; then
        args+=(-transformer-mlp-w1 "$OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W2:-}" ]]; then
        args+=(-transformer-mlp-w2 "$OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W2")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT:-}" ]]; then
        args+=(-transformer-rms1-weight "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT:-}" ]]; then
        args+=(-transformer-rms2-weight "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON:-}" ]]; then
        args+=(-transformer-rms-epsilon "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON")
    fi
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running debug_transformer coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_debug_token_gen() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation debug_token_gen
        -fixed-scale-bits "${OPENPCC_FIXED_SCALE_BITS:-12}"
        -max-abs-error "${OPENPCC_TWO_PARTY_MAX_ABS_ERROR:-0.0625}"
        -token-prompt "${OPENPCC_TWO_PARTY_TOKEN_PROMPT:-red blue}"
        -token-vocab "${OPENPCC_TWO_PARTY_TOKEN_VOCAB:-<bos>,red,blue,green,bright,.}"
        -generate-tokens "${OPENPCC_TWO_PARTY_GENERATE_TOKENS:-4}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 180s
        -manifest-wait 60s
    )
    if [[ -n "${OPENPCC_TWO_PARTY_TOKEN_EMBEDDING:-}" ]]; then
        args+=(-token-embedding "$OPENPCC_TWO_PARTY_TOKEN_EMBEDDING")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TOKEN_LM_HEAD:-}" ]]; then
        args+=(-token-lm-head "$OPENPCC_TWO_PARTY_TOKEN_LM_HEAD")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_WQ:-}" ]]; then
        args+=(-transformer-wq "$OPENPCC_TWO_PARTY_TRANSFORMER_WQ")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_WK:-}" ]]; then
        args+=(-transformer-wk "$OPENPCC_TWO_PARTY_TRANSFORMER_WK")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_WV:-}" ]]; then
        args+=(-transformer-wv "$OPENPCC_TWO_PARTY_TRANSFORMER_WV")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1:-}" ]]; then
        args+=(-transformer-mlp-w1 "$OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W1")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W2:-}" ]]; then
        args+=(-transformer-mlp-w2 "$OPENPCC_TWO_PARTY_TRANSFORMER_MLP_W2")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT:-}" ]]; then
        args+=(-transformer-rms1-weight "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS1_WEIGHT")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT:-}" ]]; then
        args+=(-transformer-rms2-weight "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS2_WEIGHT")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON:-}" ]]; then
        args+=(-transformer-rms-epsilon "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON")
    fi
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running debug_token_gen coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_debug_small_model() {
    local session_id="${1:-}"

    prepare_nodes

    local args=(
        -operation debug_small_model
        -fixed-scale-bits "${OPENPCC_FIXED_SCALE_BITS:-12}"
        -max-abs-error "${OPENPCC_TWO_PARTY_MAX_ABS_ERROR:-2.0}"
        -token-prompt "${OPENPCC_TWO_PARTY_TOKEN_PROMPT:-red blue}"
        -token-vocab "${OPENPCC_TWO_PARTY_TOKEN_VOCAB:-<bos>,red,blue,green,bright,.}"
        -small-model-profile "${OPENPCC_TWO_PARTY_SMALL_MODEL_PROFILE:-tiny-2layer}"
        -small-model-layers "${OPENPCC_TWO_PARTY_SMALL_MODEL_LAYERS:-2}"
        -modulus "$MODULUS"
        -model "${QWEN_MODEL:-Qwen3-0.6B-Q8_0.gguf}"
        -node-a-url "http://127.0.0.1:${NODE_A_PORT}"
        -node-b-url "http://127.0.0.1:${NODE_B_PORT}"
        -timeout 240s
        -manifest-wait 60s
    )
    if [[ -n "${OPENPCC_TWO_PARTY_SMALL_MODEL_CONFIG:-}" ]]; then
        args+=(-small-model-config "$OPENPCC_TWO_PARTY_SMALL_MODEL_CONFIG")
    fi
    if [[ -n "${OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON:-}" ]]; then
        args+=(-transformer-rms-epsilon "$OPENPCC_TWO_PARTY_TRANSFORMER_RMS_EPSILON")
    fi
    if [[ -n "$session_id" ]]; then
        args+=(-session-id "$session_id")
    fi

    log "running debug_small_model coordinator on two real attested nodes"
    (
        cd "$OPENPCC_HOME"
        export OPENPCC_ATTESTATION_URL="${OPENPCC_ATTESTATION_URL:-http://localhost:3300}"
        go run ./cmd/two-party-coordinator "${args[@]}"
    )
}

cmd_phase9_plan() {
    local args=("$@")
    if [[ ${#args[@]} -eq 0 && -n "${OPENPCC_TWO_PARTY_PHASE9_ARGS:-}" ]]; then
        # shellcheck disable=SC2206
        args=(${OPENPCC_TWO_PARTY_PHASE9_ARGS})
    fi
    (
        cd "$OPENPCC_HOME"
        python3 scripts/two-party-protocol-plan.py "${args[@]}"
    )
}

cmd_phase10_readiness() {
    local args=("$@")
    if [[ ${#args[@]} -eq 0 && -n "${OPENPCC_TWO_PARTY_PHASE10_ARGS:-}" ]]; then
        # shellcheck disable=SC2206
        args=(${OPENPCC_TWO_PARTY_PHASE10_ARGS})
    fi
    (
        cd "$OPENPCC_HOME"
        python3 scripts/two-party-8b-readiness.py "${args[@]}"
    )
}

case "${1:-demo}" in
    demo)
        shift
        cmd_demo "$@"
        ;;
    coordinator)
        shift
        cmd_coordinator "$@"
        ;;
    public-linear|public_linear)
        shift
        cmd_public_linear "$@"
        ;;
    debug-mlp|debug_mlp)
        shift
        cmd_debug_mlp "$@"
        ;;
    beaver-mul|beaver_mul)
        shift
        cmd_beaver_mul "$@"
        ;;
    debug-attention|debug_attention)
        shift
        cmd_debug_attention "$@"
        ;;
    debug-transformer|debug_transformer)
        shift
        cmd_debug_transformer "$@"
        ;;
    debug-token-gen|debug_token_gen)
        shift
        cmd_debug_token_gen "$@"
        ;;
    debug-small-model|debug_small_model)
        shift
        cmd_debug_small_model "$@"
        ;;
    phase9-plan|phase9_plan)
        shift
        cmd_phase9_plan "$@"
        ;;
    phase10-readiness|phase10_readiness)
        shift
        cmd_phase10_readiness "$@"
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
