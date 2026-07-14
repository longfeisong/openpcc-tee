#!/usr/bin/env python3
"""Generate a phase-9 protocol upgrade plan for OpenPCC two-party inference."""

from __future__ import annotations

import argparse
import json
from dataclasses import asdict, dataclass
from typing import Iterable


@dataclass(frozen=True)
class ProtocolCandidate:
    name: str
    setting: str
    best_for: tuple[str, ...]
    fit: str
    openpcc_action: str
    caveat: str
    source: str


@dataclass(frozen=True)
class PlanItem:
    priority: str
    component: str
    selected_reference: str
    implementation_step: str
    validation_gate: str
    risk: str


CANDIDATES = (
    ProtocolCandidate(
        name="Nimbus",
        setting="strict two-party transformer inference",
        best_for=("matmul", "softmax", "activation", "network"),
        fit="High for OpenPCC's current two-node architecture because it targets 2PC transformer inference directly.",
        openpcc_action="Use as the primary reference for two-party linear-layer scheduling and low-degree polynomial GELU/Softmax replacements.",
        caveat="Requires careful adaptation because OpenPCC currently uses public weights and debug helpers instead of Nimbus' full protocol stack.",
        source="NeurIPS 2024: Nimbus: Secure and Efficient Two-Party Inference for Transformers",
    ),
    ProtocolCandidate(
        name="BumbleBee",
        setting="strict two-party private transformer inference",
        best_for=("matmul", "activation", "llama", "network"),
        fit="High as a large-transformer 2PC systems reference and sanity check for one-token LLaMA-class latency targets.",
        openpcc_action="Use its communication-friendly matrix multiplication and activation design as the phase-10 comparison baseline.",
        caveat="Its private-input/private-model setting is stronger than OpenPCC v1 public-weight scope, so implementation can be narrower.",
        source="NDSS: BumbleBee: Secure Two-party Inference Framework for Large Transformers",
    ),
    ProtocolCandidate(
        name="SIGMA",
        setting="two-party inference with FSS preprocessing",
        best_for=("softmax", "activation", "gpu", "preprocessing"),
        fit="Medium-high when preprocessing and GPU acceleration are acceptable.",
        openpcc_action="Use as the reference for replacing debug Softmax/GELU/SiLU with FSS-backed protocols after basic secure truncation lands.",
        caveat="Adds preprocessing assumptions and implementation complexity; not the first step if the immediate goal is minimal strict 2PC integration.",
        source="PoPETs 2024: SIGMA: Secure GPT Inference with Function Secret Sharing",
    ),
    ProtocolCandidate(
        name="PUMA / SecretFlow-SPU",
        setting="MPC backend for LLaMA-scale inference",
        best_for=("llama", "layernorm", "embedding", "softmax", "accuracy"),
        fit="Medium for strict OpenPCC two-node work, high as an 8B feasibility and approximation-quality reference.",
        openpcc_action="Use its LLaMA-scale approximation choices and LayerNorm/Embedding treatment to define phase-10 accuracy targets.",
        caveat="May imply backend or threat-model changes; keep it as a benchmark/reference unless the project explicitly accepts a backend pivot.",
        source="PUMA: Secure Inference of LLaMA-7B in Five Minutes",
    ),
)


def choose_plan(threat_model: str, bottleneck: str) -> list[PlanItem]:
    if threat_model == "tee-first":
        return [
            PlanItem(
                "P0",
                "attested transcript and audit boundary",
                "OpenPCC TEE path",
                "Record per-session protocol mode, debug-helper usage, triple source, manifest hash, and output reconstruction policy.",
                "Every phase-8/10 report includes attestation status and debug-helper inventory.",
                "This improves deployability but does not replace MPC helpers.",
            ),
            PlanItem(
                "P1",
                "network and batching",
                "BumbleBee",
                "Batch Beaver openings and public-linear sessions before changing the cryptographic core.",
                "Benchmark report shows fewer round trips per layer with unchanged logits.",
                "May hide protocol weaknesses behind TEE assumptions if reported imprecisely.",
            ),
        ]

    if threat_model == "research-demo":
        return [
            PlanItem(
                "P0",
                "secure softmax / activation",
                "SIGMA",
                "Prototype an FSS-backed or FSS-shaped replacement interface for debug Softmax and cubic activation.",
                "A toy attention run completes without coordinator-side score reconstruction.",
                "Requires preprocessing and may exceed the current real-node implementation budget.",
            ),
            PlanItem(
                "P1",
                "LLaMA approximation quality",
                "PUMA",
                "Compare OpenPCC polynomial/lookup approximations against PUMA-style Softmax, GeLU/SiLU, LayerNorm choices.",
                "Phase-10 readiness report includes accuracy and latency deltas against plaintext tiny model and exported small model.",
                "Backend assumptions may diverge from strict two-node OpenPCC.",
            ),
        ]

    component = bottleneck
    if component == "auto":
        component = "truncation"

    items = [
        PlanItem(
            "P0",
            "secure fixed-point truncation",
            "Nimbus + standard Beaver/truncation literature",
            "Replace coordinator-side debugTruncateOutputShares with a share-preserving truncation interface and a first real-node handler.",
            "public_linear, attention, transformer, token_gen, and small_model run without coordinator reconstructing intermediate fixed-point products.",
            "Wrong signed truncation semantics can silently corrupt logits; keep plaintext and randomized ring tests.",
        ),
        PlanItem(
            "P1",
            "secure softmax approximation",
            "Nimbus first, SIGMA if preprocessing/GPU is allowed",
            "Introduce a protocol interface for Softmax and implement a low-degree polynomial approximation over shares before FSS.",
            "debug_attention no longer reconstructs scores at coordinator; max output error remains within the configured threshold.",
            "Approximation quality may degrade generation; keep per-layer and per-token error reporting.",
        ),
        PlanItem(
            "P2",
            "linear-layer and secret matmul scheduling",
            "Nimbus + BumbleBee",
            "Batch matrix products and Beaver openings per layer, then evaluate outer-product-style scheduling for transformer projections.",
            "Layer report shows lower opened-mask count or fewer network round trips at same output.",
            "Batching changes transcript shape; preserve session IDs and attestation-bound endpoint selection.",
        ),
        PlanItem(
            "P3",
            "norm and activation replacement",
            "PUMA + SIGMA",
            "Replace coordinator-side RMSNorm inverse sqrt and cubic activation with share-preserving approximation interfaces.",
            "Transformer block completes with no coordinator-side hidden-state reconstruction except final logits.",
            "LayerNorm/RMSNorm accuracy is a phase-10 quality gate, not just a speed optimization.",
        ),
    ]

    if component != "truncation":
        items.sort(key=lambda item: 0 if component in item.component else 1)
        for idx, item in enumerate(items):
            items[idx] = PlanItem(f"P{idx}", item.component, item.selected_reference, item.implementation_step, item.validation_gate, item.risk)
    return items


def candidate_table(candidates: Iterable[ProtocolCandidate]) -> str:
    lines = [
        "| Candidate | Setting | Best for | OpenPCC action | Caveat |",
        "| --- | --- | --- | --- | --- |",
    ]
    for candidate in candidates:
        lines.append(
            f"| {candidate.name} | {candidate.setting} | {', '.join(candidate.best_for)} | "
            f"{candidate.openpcc_action} | {candidate.caveat} |"
        )
    return "\n".join(lines)


def render_markdown(threat_model: str, bottleneck: str, items: list[PlanItem]) -> str:
    lines = [
        "# OpenPCC Phase 9 Protocol Upgrade Plan",
        "",
        f"- Threat model: `{threat_model}`",
        f"- Primary bottleneck: `{bottleneck}`",
        "- Decision: keep OpenPCC on the real attested two-node path and replace debug helpers incrementally.",
        "",
        "## Candidate Matrix",
        "",
        candidate_table(CANDIDATES),
        "",
        "## Selected Sequence",
        "",
    ]
    for item in items:
        lines.extend(
            [
                f"### {item.priority}: {item.component}",
                "",
                f"- Reference: {item.selected_reference}",
                f"- Implementation: {item.implementation_step}",
                f"- Validation gate: {item.validation_gate}",
                f"- Risk: {item.risk}",
                "",
            ]
        )
    lines.extend(
        [
            "## Reporting Boundary",
            "",
            "Do not count fake attestation, local mem-compute fallback, or coordinator-side reconstruction of hidden states as satisfying a secure protocol upgrade.",
            "A phase is validated only when the selected real attested node endpoints implement the required `_2pc` handler and the report names any remaining debug helper explicitly.",
        ]
    )
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--threat-model", choices=("strict-2pc", "tee-first", "research-demo"), default="strict-2pc")
    parser.add_argument(
        "--bottleneck",
        choices=("auto", "truncation", "softmax", "activation", "matmul", "network", "norm", "llama"),
        default="auto",
    )
    parser.add_argument("--format", choices=("markdown", "json"), default="markdown")
    args = parser.parse_args()

    items = choose_plan(args.threat_model, args.bottleneck)
    if args.format == "json":
        print(
            json.dumps(
                {
                    "threat_model": args.threat_model,
                    "bottleneck": args.bottleneck,
                    "candidates": [asdict(candidate) for candidate in CANDIDATES],
                    "selected_sequence": [asdict(item) for item in items],
                },
                indent=2,
            )
        )
    else:
        print(render_markdown(args.threat_model, args.bottleneck, items))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
