# Two-party attested inference plan

This is the execution boundary for the two-node inference work.

## What works today

OpenPCC can discover multiple verified compute nodes, but a normal request is routed to one selected node. That path is suitable for high availability or load balancing, not joint inference.

The `demo-two-real-secret-sharing.sh` script proves only storage and reconstruction of additive numeric shares on two real attested ConfidentCompute nodes. It is not LLM inference.

## Target flow

1. Start two real ConfidentCompute nodes.
2. Each node independently generates evidence with `compute_boot`.
3. Each node registers with OpenPCC Router through its own `router_com`.
4. The client/coordinator fetches and verifies two node manifests through remote attestation.
5. The coordinator splits the request into two cryptographic shares.
6. Node A receives share A and node B receives share B.
7. Nodes run a two-party inference protocol over secret-shared tensors.
8. The coordinator combines the final output shares into the plaintext model response.

## Required new protocol layer

Splitting a prompt into byte or token shares is not enough for LLM inference. A normal model server cannot infer from one share. Joint inference requires an MPC engine that implements transformer operations over shares:

- embedding lookup or secret-shared token representation
- linear layers / matrix multiplication
- attention score computation
- softmax approximation or secure comparison protocol
- activation functions
- sampling or argmax protocol
- output share reconstruction

Until these operations exist, the correct implementation status is:

- two attested nodes: executable infrastructure
- split request storage: executable demo
- joint LLM inference: not implemented

## First executable milestone

The first real milestone is a dual-attestation harness:

- run two `router_com` instances on distinct ports or sockets
- run two `compute_boot` sessions
- verify both nodes appear in `/compute-manifests`
- require the client/coordinator to select exactly two verified manifests before starting any two-party protocol

Only after that should the inference request leave the single-node Router proxy path.

## Second executable milestone

Add a dedicated two-party coordinator entrypoint instead of reusing `Client.RoundTrip`.

The coordinator should:

- query verified nodes with matching tags
- require at least two accepted remote-attested nodes
- create per-node encrypted channels
- send each node its share
- collect output shares
- reconstruct and print the final result

## Non-goal

Do not call a request "two-party inference" if either node can independently see the full prompt, full hidden state, or full output before final reconstruction.
