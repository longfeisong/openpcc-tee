#!/usr/bin/env python3
"""Estimate phase-10 readiness for an OpenPCC 8B two-party one-token run."""

from __future__ import annotations

import argparse
import json
from dataclasses import asdict, dataclass


@dataclass(frozen=True)
class ModelShape:
    name: str
    parameters: int
    layers: int
    hidden: int
    heads: int
    vocab: int
    context: int
    quant_bits: int


@dataclass(frozen=True)
class ReadinessEstimate:
    model: ModelShape
    weight_bytes: int
    weight_gib: float
    kv_elements_per_token: int
    kv_share_bytes_total: int
    kv_share_mib_total: float
    approximate_attention_beaver_muls_per_token: int
    approximate_opened_mask_values_per_token: int
    approximate_opened_mask_bytes_per_token: int
    network_lower_bound_seconds: float | None
    measured_layer_latency_seconds: float | None
    projected_one_token_seconds: float | None
    gates: list[str]
    blockers: list[str]


def estimate(args: argparse.Namespace) -> ReadinessEstimate:
    shape = ModelShape(
        name=args.model_name,
        parameters=args.parameters,
        layers=args.layers,
        hidden=args.hidden,
        heads=args.heads,
        vocab=args.vocab,
        context=args.context,
        quant_bits=args.quant_bits,
    )
    weight_bytes = (shape.parameters * shape.quant_bits + 7) // 8
    kv_elements_per_token = shape.layers * 2 * shape.hidden
    kv_share_bytes_total = kv_elements_per_token * shape.context * 8 * 2

    score_muls = shape.layers * shape.context * shape.hidden
    value_muls = shape.layers * shape.context * shape.hidden
    beaver_muls = score_muls + value_muls
    opened_mask_values = beaver_muls * 2
    opened_mask_bytes = opened_mask_values * 8

    network_lower_bound_seconds = None
    if args.bandwidth_mbps > 0:
        network_lower_bound_seconds = opened_mask_bytes * 8 / (args.bandwidth_mbps * 1_000_000)

    measured_layer_latency_seconds = None
    projected_one_token_seconds = None
    if args.measured_layer_ms > 0:
        measured_layer_latency_seconds = args.measured_layer_ms / 1000
        projected_one_token_seconds = measured_layer_latency_seconds * shape.layers

    gates = [
        "two real attested nodes advertise matching two-party endpoints",
        "phase-8 small-model benchmark runs with attestation enabled",
        "8B weights are converted into the phase-8 small-model config or a streaming equivalent",
        "per-layer benchmark report records matmul, softmax, norm, MLP, opened masks, public-linear sessions, and KV cache shape",
        "single-token output is compared against a plaintext or trusted baseline",
    ]
    blockers = []
    if not args.secure_truncation:
        blockers.append("secure truncation is not implemented; current debug truncation reconstructs fixed-point products")
    if not args.secure_softmax:
        blockers.append("secure softmax is not implemented; current debug softmax reconstructs attention scores")
    if not args.secure_norm:
        blockers.append("secure RMSNorm/LayerNorm is not implemented; current debug norm reconstructs hidden state")
    if not args.real_attestation:
        blockers.append("real attestation was not confirmed for this estimate")
    if weight_bytes > args.node_memory_gib * (1024**3):
        blockers.append(
            f"quantized weights need about {weight_bytes / (1024**3):.2f} GiB per public-weight node, above configured {args.node_memory_gib:.2f} GiB"
        )

    return ReadinessEstimate(
        model=shape,
        weight_bytes=weight_bytes,
        weight_gib=weight_bytes / (1024**3),
        kv_elements_per_token=kv_elements_per_token,
        kv_share_bytes_total=kv_share_bytes_total,
        kv_share_mib_total=kv_share_bytes_total / (1024**2),
        approximate_attention_beaver_muls_per_token=beaver_muls,
        approximate_opened_mask_values_per_token=opened_mask_values,
        approximate_opened_mask_bytes_per_token=opened_mask_bytes,
        network_lower_bound_seconds=network_lower_bound_seconds,
        measured_layer_latency_seconds=measured_layer_latency_seconds,
        projected_one_token_seconds=projected_one_token_seconds,
        gates=gates,
        blockers=blockers,
    )


def render_markdown(report: ReadinessEstimate) -> str:
    lines = [
        "# OpenPCC Phase 10 8B Readiness Report",
        "",
        "## Model Shape",
        "",
        f"- Model: `{report.model.name}`",
        f"- Parameters: {report.model.parameters:,}",
        f"- Layers / hidden / heads / vocab: {report.model.layers} / {report.model.hidden} / {report.model.heads} / {report.model.vocab}",
        f"- Context tokens: {report.model.context}",
        f"- Quantization: {report.model.quant_bits}-bit public weights",
        "",
        "## Resource Estimate",
        "",
        f"- Public weight memory per node: {report.weight_gib:.2f} GiB",
        f"- Secret-shared KV cache elements per token: {report.kv_elements_per_token:,}",
        f"- Secret-shared KV cache for context: {report.kv_share_mib_total:.2f} MiB across two parties",
        f"- Approximate attention Beaver multiplications per generated token: {report.approximate_attention_beaver_muls_per_token:,}",
        f"- Approximate opened mask values per generated token: {report.approximate_opened_mask_values_per_token:,}",
        f"- Approximate opened mask bytes per generated token: {report.approximate_opened_mask_bytes_per_token:,}",
    ]
    if report.network_lower_bound_seconds is not None:
        lines.append(f"- Network lower bound from opened masks only: {report.network_lower_bound_seconds:.2f}s")
    if report.projected_one_token_seconds is not None:
        lines.append(f"- Projection from measured per-layer latency: {report.projected_one_token_seconds:.2f}s per token")
    lines.extend(["", "## Required Gates", ""])
    for gate in report.gates:
        lines.append(f"- {gate}")
    lines.extend(["", "## Current Blockers", ""])
    if report.blockers:
        for blocker in report.blockers:
            lines.append(f"- {blocker}")
    else:
        lines.append("- No readiness blocker was declared by the provided flags. This is still an estimate, not a completed 8B validation.")
    lines.extend(
        [
            "",
            "## Minimal Phase-10 Acceptance",
            "",
            "The first valid phase-10 run is: two real attested nodes jointly generate one token for an 8B-class model, with coordinator attestation enabled, benchmark report captured, and every remaining debug helper explicitly named.",
        ]
    )
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model-name", default="8b-public-weight-target")
    parser.add_argument("--parameters", type=int, default=8_000_000_000)
    parser.add_argument("--layers", type=int, default=32)
    parser.add_argument("--hidden", type=int, default=4096)
    parser.add_argument("--heads", type=int, default=32)
    parser.add_argument("--vocab", type=int, default=32_000)
    parser.add_argument("--context", type=int, default=128)
    parser.add_argument("--quant-bits", type=int, default=8)
    parser.add_argument("--node-memory-gib", type=float, default=16)
    parser.add_argument("--bandwidth-mbps", type=float, default=1000)
    parser.add_argument("--measured-layer-ms", type=float, default=0)
    parser.add_argument("--secure-truncation", action="store_true")
    parser.add_argument("--secure-softmax", action="store_true")
    parser.add_argument("--secure-norm", action="store_true")
    parser.add_argument("--real-attestation", action="store_true")
    parser.add_argument("--format", choices=("markdown", "json"), default="markdown")
    args = parser.parse_args()

    report = estimate(args)
    if args.format == "json":
        print(json.dumps(asdict(report), indent=2))
    else:
        print(render_markdown(report))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
