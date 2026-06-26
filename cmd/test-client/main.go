package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"
	"time"

	"github.com/openpcc/openpcc"
	"github.com/openpcc/openpcc/ahttp"
	"github.com/openpcc/openpcc/anonpay"
	"github.com/openpcc/openpcc/app/config/buildspecific"
	"github.com/openpcc/openpcc/auth/credentialing"
	"github.com/openpcc/openpcc/gateway"
	"github.com/openpcc/openpcc/internal/test/anonpaytest"
	"github.com/openpcc/openpcc/inttest"
	"github.com/openpcc/openpcc/keyrotation"
	ctest "github.com/openpcc/openpcc/test"
)

func runTestClientCmd() error {
	ctx := context.Background()
	requestTimeout := 2 * time.Minute
	if timeoutEnv := os.Getenv("OPENPCC_TESTCLIENT_TIMEOUT"); timeoutEnv != "" {
		if parsedTimeout, err := time.ParseDuration(timeoutEnv); err == nil {
			requestTimeout = parsedTimeout
		}
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	devPolicy := inttest.LocalDevIdentityPolicy()
	cfg := openpcc.DefaultConfig()
	cfg.APIURL = "http://localhost:3000"
	cfg.APIKey = "test-key"
	cfg.PingRouter = false
	cfg.DisablePayments = envEnabled("OPENPCC_DISABLE_PAYMENTS")
	// allow overriding the model via env so client and compute node stay in sync
	modelEnv := os.Getenv("QWEN_MODEL")
	if modelEnv == "" {
		modelEnv = "Qwen3-0.6B-Q8_0.gguf"
	}
	cfg.DefaultRequestParams.NodeTags = []string{"llm", "model=" + modelEnv}
	cfg.TransparencyVerifier = inttest.LocalDevVerifierConfig()
	cfg.TransparencyIdentityPolicy = &devPolicy
	cfg.ExperimentalVerifier.AllowUnboundQEMUTPMAK = envEnabled("OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM")
	cfg.ExperimentalVerifier.AllowMissingImageManifest = envEnabled("OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST")
	cfg.ExperimentalVerifier.AllowDisabledSecureBoot = envEnabled("OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT")
	cfg.ExperimentalVerifier.AllowMissingEventLog = envEnabled("OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG")

	keyConfigs, err := gateway.GenerateKeyConfigs([][]byte{
		mustHexDecode("0f4eda2e6c806018fb1082a6b0d8dc30c3aee556b41ac47cda7db81a57985997"),
	})
	if err != nil {
		return fmt.Errorf("failed to generate ohttp key configs: %w", err)
	}
	keyConfigs[0].KeyID = 1
	activePeriod := gateway.KeyRotationPeriodWithID{
		KeyID: 1,
		Period: keyrotation.Period{
			ActiveFrom:  time.Now().Add(-time.Hour),
			ActiveUntil: time.Now().Add(time.Hour),
		},
	}
	baseFakeClient := &ctest.FakeAuthClient{
		RouterURLFunc: func() string {
			return "http://localhost:3600"
		},
		OHTTPKeyConfigs:         keyConfigs,
		OHTTPKeyRotationPeriods: []gateway.KeyRotationPeriodWithID{activePeriod},
	}
	// Use enhanced auth client with token and badge support
	authClient := &CustomFakeAuthClient{
		FakeAuthClient: baseFakeClient,
		Model:          modelEnv,
	}

	var opts []openpcc.Option
	opts = append(opts,
		openpcc.WithAuthClient(authClient),
	)
	opts = buildspecific.AppendFakeAttestationSecretOption(opts, "123456")

	routerURL := os.Getenv("OPENPCC_ROUTER_URL")
	disableOHTTP := os.Getenv("OPENPCC_DISABLE_OHTTP") != ""
	if routerURL != "" {
		opts = append(opts, openpcc.WithRouterURL(routerURL))
	} else if disableOHTTP {
		opts = append(opts, openpcc.WithRouterURL("http://localhost:3600"))
	}
	if disableOHTTP {
		opts = append(opts, openpcc.WithAnonHTTPClient(openpcc.DefaultNonAnonHTTPClient))
	}
	if attestationURL := os.Getenv("OPENPCC_ATTESTATION_URL"); attestationURL != "" {
		opts = append(opts, openpcc.WithRemoteAttestation(attestationURL, os.Getenv("OPENPCC_ATTESTATION_PUBLIC_KEY_HEX")))
	}

	client, err := openpcc.NewFromConfig(ctx, cfg, opts...)
	if err != nil {
		return fmt.Errorf("failed to create confsec client: %w", err)
	}

	prompt := "write a short story in the voice of jane austen about someone horrified at the treatment of pokemon in 1800s england"
	if len(os.Args) > 1 {
		prompt = strings.Join(os.Args[1:], " ")
	}
	bod := fmt.Sprintf("{\"model\":%q,\"messages\":[{\"role\":\"user\",\"content\":%q}]}", modelEnv, prompt)
	// nosemgrep: problem-based-packs.insecure-transport.go-stdlib.http-customized-request.http-customized-request
	req, err := http.NewRequest("POST", "http://confsec.invalid/v1/chat/completions", strings.NewReader(bod))
	if err != nil {
		return err
	}
	req = req.WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Add("X-Confsec-Node-Tags", "llm,model="+modelEnv)

	fmt.Printf("Attempting Request (timeout=%s)\n", requestTimeout)
	resp, err := client.RoundTrip(req)
	if err != nil {
		return err
	}

	rawResp, err := httputil.DumpResponse(resp, true)
	if err != nil {
		return err
	}

	fmt.Printf("Received response: \n%s\n", rawResp)

	return nil
}

func mustHexDecode(v string) []byte {
	b, err := hex.DecodeString(v)
	if err != nil {
		panic(err)
	}
	return b
}

func envEnabled(name string) bool {
	v := strings.ToLower(os.Getenv(name))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// CustomFakeAuthClient wraps FakeAuthClient and provides token + badge support for local testing
type CustomFakeAuthClient struct {
	*ctest.FakeAuthClient
	Model string
}

func (c *CustomFakeAuthClient) GetAttestationToken(ctx context.Context) (*anonpay.BlindedCredit, error) {
	return anonpaytest.MustBlindCredit(ctx, ahttp.AttestationCurrencyValue), nil
}

func (c *CustomFakeAuthClient) GetBadge(ctx context.Context) (credentialing.Badge, error) {
	keyProvider := inttest.NewTestBadgeKeyProvider()
	badgeSK, err := keyProvider.PrivateKey()
	if err != nil {
		return credentialing.Badge{}, err
	}

	badge := credentialing.Badge{
		Credentials: credentialing.Credentials{Models: []string{c.Model}},
	}
	credBytes, err := badge.Credentials.MarshalBinary()
	if err != nil {
		return credentialing.Badge{}, err
	}
	badge.Signature = ed25519.Sign(badgeSK, credBytes)

	return badge, nil
}

func main() {
	fmt.Println("This is a client")

	err := runTestClientCmd()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

}
