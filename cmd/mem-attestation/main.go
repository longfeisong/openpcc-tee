package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/openpcc/openpcc/app"
	"github.com/openpcc/openpcc/app/httpapp"
	"github.com/openpcc/openpcc/attestation/remote"
	"github.com/openpcc/openpcc/attestation/verify"
	"github.com/openpcc/openpcc/httpfmt"
	"github.com/openpcc/openpcc/inttest"
	"github.com/openpcc/openpcc/otel/otelutil"
	"github.com/openpcc/openpcc/router/api"
	"github.com/openpcc/openpcc/transparency"
)

const serviceName = "memattestation"

type verifierService struct {
	verifier verify.Verifier
	signer   ed25519.PrivateKey
	ttl      time.Duration
}

func main() {
	code := run(context.Background())
	os.Exit(code)
}

func run(ctx context.Context) int {
	shutdown, err := otelutil.Init(context.Background(), serviceName)
	if err != nil {
		slog.Error("failed to init opentelemetry", "error", err)
		return 1
	}
	defer shutdown(context.Background())

	signer, err := signingKeyFromEnv()
	if err != nil {
		slog.Error("failed to load attestation signing key", "error", err)
		return 1
	}

	transparencyVerifier, err := transparency.NewVerifier(inttest.LocalDevVerifierConfig(), http.DefaultClient)
	if err != nil {
		slog.Error("failed to create transparency verifier", "error", err)
		return 1
	}

	verifier := verify.NewConfidentSecurityVerifierWithConfig(
		transparency.NewCachedVerifier(transparencyVerifier),
		inttest.LocalDevIdentityPolicy(),
		verify.ConfidentSecurityVerifierConfig{
			AllowUnboundQEMUTPMAK:     envEnabled("OPENPCC_EXPERIMENTAL_QEMU_WITHOUT_SVSM"),
			AllowMissingImageManifest: envEnabled("OPENPCC_EXPERIMENTAL_SKIP_IMAGE_MANIFEST"),
			AllowDisabledSecureBoot:   envEnabled("OPENPCC_EXPERIMENTAL_ALLOW_DISABLED_SECURE_BOOT"),
			AllowMissingEventLog:      envEnabled("OPENPCC_EXPERIMENTAL_SKIP_EVENT_LOG"),
		},
	)

	ttl := remote.DefaultResultTTL
	if ttlEnv := os.Getenv("OPENPCC_ATTESTATION_RESULT_TTL"); ttlEnv != "" {
		ttl, err = time.ParseDuration(ttlEnv)
		if err != nil {
			slog.Error("failed to parse OPENPCC_ATTESTATION_RESULT_TTL", "error", err)
			return 1
		}
	}

	svc := &verifierService{
		verifier: verifier,
		signer:   signer,
		ttl:      ttl,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /_health", httpfmt.JSONHealthCheck)
	mux.Handle("POST /v1/attest", httpfmt.BinaryHandler[api.ComputeManifest, *api.ComputeManifest, *remote.Result](svc.attest))

	cfg := httpapp.DefaultConfig()
	cfg.Port = "3300"
	if port := os.Getenv("OPENPCC_ATTESTATION_PORT"); port != "" {
		cfg.Port = port
	}

	ctx, _ = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	return app.Run(ctx, httpapp.New(cfg, mux), func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	})
}

func (s *verifierService) attest(ctx context.Context, manifest *api.ComputeManifest) (*remote.Result, error) {
	data, err := s.verifier.VerifyComputeNode(ctx, manifest.Evidence)
	if err != nil {
		return nil, httpfmt.ErrorWithStatusCode{
			Err:           fmt.Errorf("failed to verify compute node evidence: %w", err),
			StatusCode:    http.StatusForbidden,
			PublicMessage: "compute node attestation failed",
		}
	}

	result, err := remote.NewSignedResult(*manifest, *data, s.ttl, s.signer)
	if err != nil {
		return nil, fmt.Errorf("failed to sign attestation result: %w", err)
	}
	return result, nil
}

func signingKeyFromEnv() (ed25519.PrivateKey, error) {
	privateKeyHex := os.Getenv("OPENPCC_ATTESTATION_PRIVATE_KEY_HEX")
	seedHex := os.Getenv("OPENPCC_ATTESTATION_PRIVATE_KEY_SEED_HEX")

	switch {
	case privateKeyHex != "" && seedHex != "":
		return nil, errors.New("set only one of OPENPCC_ATTESTATION_PRIVATE_KEY_HEX or OPENPCC_ATTESTATION_PRIVATE_KEY_SEED_HEX")
	case privateKeyHex != "":
		privateKey, err := hex.DecodeString(privateKeyHex)
		if err != nil {
			return nil, err
		}
		if len(privateKey) != ed25519.PrivateKeySize {
			return nil, fmt.Errorf("private key must be %d bytes, got %d", ed25519.PrivateKeySize, len(privateKey))
		}
		return ed25519.PrivateKey(privateKey), nil
	case seedHex != "":
		seed, err := hex.DecodeString(seedHex)
		if err != nil {
			return nil, err
		}
		if len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("private key seed must be %d bytes, got %d", ed25519.SeedSize, len(seed))
		}
		return ed25519.NewKeyFromSeed(seed), nil
	default:
		slog.Warn("using insecure dev attestation signing key; set OPENPCC_ATTESTATION_PRIVATE_KEY_SEED_HEX for production-like runs", "public_key_hex", remote.DevPublicKeyHex())
		return remote.DevPrivateKey(), nil
	}
}

func envEnabled(name string) bool {
	v := strings.ToLower(os.Getenv(name))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
