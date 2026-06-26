#!/bin/bash
# Sync the local OpenPCC checkout, and the companion ConfidentCompute checkout
# when present, into the SEV-SNP VM.
#
# Defaults match the QEMU user-network SSH setup used in command/command.md.

set -euo pipefail

OPENPCC_HOME="$(cd "$(dirname "$0")/.." && pwd)"
CONFIDENTCOMPUTE_HOME="${CONFIDENTCOMPUTE_HOME:-$(cd "$OPENPCC_HOME/../confidentcompute" 2>/dev/null && pwd || true)}"
VM_SSH_HOST="${OPENPCC_VM_SSH_HOST:-127.0.0.1}"
VM_SSH_PORT="${OPENPCC_VM_SSH_PORT:-2222}"
VM_SSH_USER="${OPENPCC_VM_SSH_USER:-ubuntu}"
DEFAULT_VM_SSH_KEY="/workspace/tee/run/cloudinit/id_ed25519"
if [[ ! -f "$DEFAULT_VM_SSH_KEY" && -f "$HOME/tee/run/cloudinit/id_ed25519" ]]; then
    DEFAULT_VM_SSH_KEY="$HOME/tee/run/cloudinit/id_ed25519"
fi
VM_SSH_KEY="${OPENPCC_VM_SSH_KEY:-$DEFAULT_VM_SSH_KEY}"
VM_OPENPCC_DIR="${OPENPCC_VM_OPENPCC_DIR:-/home/ubuntu/openpcc/}"
VM_CONFIDENTCOMPUTE_DIR="${OPENPCC_VM_CONFIDENTCOMPUTE_DIR:-/home/ubuntu/confidentcompute/}"

log() { printf '[sync %s] %s\n' "$(date +%H:%M:%S)" "$*"; }

if [[ ! -f "$VM_SSH_KEY" ]]; then
    echo "missing SSH key: $VM_SSH_KEY" >&2
    echo "set OPENPCC_VM_SSH_KEY if your key lives elsewhere" >&2
    exit 1
fi

log "syncing $OPENPCC_HOME -> $VM_SSH_USER@$VM_SSH_HOST:$VM_OPENPCC_DIR"
rsync -az --delete \
    --exclude .git \
    --exclude .sigstore-cache \
    --exclude 'tmp/' \
    --exclude 'bin/' \
    -e "ssh -i $VM_SSH_KEY -p $VM_SSH_PORT -o StrictHostKeyChecking=no" \
    "$OPENPCC_HOME/" \
    "$VM_SSH_USER@$VM_SSH_HOST:$VM_OPENPCC_DIR"

if [[ -n "$CONFIDENTCOMPUTE_HOME" && -d "$CONFIDENTCOMPUTE_HOME" ]]; then
    log "syncing $CONFIDENTCOMPUTE_HOME -> $VM_SSH_USER@$VM_SSH_HOST:$VM_CONFIDENTCOMPUTE_DIR"
    rsync -az --delete \
        --exclude .git \
        --exclude .sigstore-cache \
        --exclude 'tmp/' \
        --exclude 'bin/' \
        -e "ssh -i $VM_SSH_KEY -p $VM_SSH_PORT -o StrictHostKeyChecking=no" \
        "$CONFIDENTCOMPUTE_HOME/" \
        "$VM_SSH_USER@$VM_SSH_HOST:$VM_CONFIDENTCOMPUTE_DIR"
else
    log "skipping confidentcompute sync; set CONFIDENTCOMPUTE_HOME if it lives elsewhere"
fi

log "done"
