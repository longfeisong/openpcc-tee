# OpenPCC

OpenPCC is an open-source framework for provably private AI inference, inspired by Apple’s Private Cloud Compute but fully open, auditable, and deployable on your own infrastructure. It allows anyone to run open or custom AI models without exposing prompts, outputs, or logs - enforcing privacy with encrypted streaming, hardware attestation, and unlinkable requests.

OpenPCC is designed to become a transparent, community-governed standard for AI data privacy.

Read the OpenPCC Whitepaper: https://github.com/openpcc/openpcc/blob/main/whitepaper/openpcc.pdf

## Managed Service

Confident Security is building a fully managed service, called CONFSEC, based on the OpenPCC standard. To learn more and sign up, visit https://confident.security.

## OpenPCC Client

This repo contains the code for an OpenPCC compliant go client as well as a c library that is used as the basis of python and javascript clients. In addition, it contains a number of in-memory services that can be used to exercise the client.

## Oblivious HTTP Relay (OHTTP)

To ensure compute providers cannot learn about individual user actions, OpenPCC uses Oblivious HTTP (OHTTP). OpenPCC deployments are expected to operate an OHTTP Gateway and configure clients use an OHTTP Relay, operated by a third party, to reach the Gateway. At present, we recommend [Oblivious.network](https://oblivious.network/) as the only OHTTP Relay service that is usable immediately upon signup.

## OpenPCC Compute Node

Refer to https://github.com/confidentsecurity/confidentcompute for the related compute node implementation that accompanies this repo.

### Go Usage

see cmd/test-client/main.go for a local dev example. To connect to a prod service, it would look something like this:

```go
import (
    "context"
    "fmt"
    "net/http"
    "os"
    "strings"

    "github.com/openpcc/openpcc"
    "github.com/openpcc/openpcc/inttest"
    "github.com/openpcc/openpcc/transparency"
)

func makePCCRequest() error {
    ctx := context.Background()

    identityPolicy := transparency.IdentityPolicy{
		OIDCSubjectRegex: "^https://github.com/confidentsecurity/T/.github/workflows.*",
		OIDCIssuerRegex:  "https://token.actions.githubusercontent.com",
    }

    cfg := openpcc.DefaultConfig()
    cfg.APIURL = "https://app.confident.security"
    cfg.APIKey = os.Getenv("<APIKEY_ENV_VAR_NAME>")
    cfg.TransparencyVerifier = transparency.DefaultVerifierConfig()
    cfg.TransparencyIdentityPolicy = &identityPolicy

    client, err := openpcc.NewFromConfig(ctx, cfg)
    if err != nil {
        return fmt.Errorf("failed to create openpcc client: %w", err)
    }

    // Inference requests use OpenAI API generate format
    body := "{\"model\":\"qwen3:1.7b\",\"prompt\":\"why is the sky blue?\"}"
    // nosemgrep: problem-based-packs.insecure-transport.go-stdlib.http-customized-request.http-customized-request
    req, err := http.NewRequest("POST", "http://confsec.invalid/v1/completions", strings.NewReader(body))
    if err != nil {
        return err
    }
    // add a tag to the request to route request to compute nodes that are running the specified model
    req.Header.Add("X-Confsec-Node-Tags", "qwen3:1.7b")

    resp, err := client.RoundTrip(req)
    if err != nil {
        return err
    }

    return nil
}
```

## Development

Dev commands are run using the go tool [`mage`](https://magefile.org)

you can run it just from the go.mod tool install with `go tool mage [cmd]`, or you can install mage itself to save the key presses: `go install github.com/magefile/mage@latest`

`mage` will print a list of commands (see /magefiles/* for the source of the commands)

To exercise the library in development, use `mage runMemServices` to run all the in-memory OpenPCC services. Then use `mage runClient` to make a test request into the system.

For local protocol development without `reflex`, you can start the in-memory stack in the background:

```bash
./scripts/start-mem-services.sh start   # ports 3000,3100,3200,3500,3501,3600,3700
./scripts/start-mem-services.sh status
go run -tags=include_fake_attestation ./cmd/test-client
```

This path uses fake attestation and is not the real SEV-SNP/TPM compute node. For a real confidential VM node, build and run the `compute_boot`, `router_com`, and `compute_worker` binaries from the companion `confidentcompute` repo without the `include_fake_attestation` build tag.

When using a real `confidentcompute` node with the local OpenPCC control plane, skip the fake `mem-compute` service:

```bash
OPENPCC_SKIP_MEM_COMPUTE=1 ./scripts/start-mem-services.sh start
```

To forward local dev requests to an OpenAI-compatible model server, start the model server first and export:

```bash
export QWEN_API_URL=http://127.0.0.1:8000/v1/chat/completions
export QWEN_API_KEY=slf-qwen-api-key
export QWEN_MODEL=Qwen3-0.6B-Q8_0.gguf
```

If `test-client` fails while fetching compute nodes with an OHTTP `400` on `/compute-manifests`, restart mem services so `mem-gateway` picks up a fresh key validity window, or bypass OHTTP for local debugging:

```bash
export OPENPCC_DISABLE_OHTTP=1
go run -tags=include_fake_attestation ./cmd/test-client
```

Keep `QWEN_MODEL` in sync between `mem-compute` and `test-client` when overriding the default model. Do not start services twice on the same ports; run `./scripts/start-mem-services.sh stop` before a second start.
