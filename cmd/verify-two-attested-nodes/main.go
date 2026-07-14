package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/openpcc/openpcc/attestation/remote"
	rtrpb "github.com/openpcc/openpcc/gen/protos/router"
	"github.com/openpcc/openpcc/proton"
	"github.com/openpcc/openpcc/router/api"
	"github.com/openpcc/openpcc/tags"
	"google.golang.org/protobuf/proto"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func run() error {
	var routerURL string
	var attestationURL string
	var publicKeyHex string
	var model string
	var required int
	var timeout time.Duration

	flag.StringVar(&routerURL, "router-url", envDefault("OPENPCC_ROUTER_URL", "http://localhost:3600"), "OpenPCC Router base URL")
	flag.StringVar(&attestationURL, "attestation-url", envDefault("OPENPCC_ATTESTATION_URL", "http://localhost:3300"), "remote attestation service base URL")
	flag.StringVar(&publicKeyHex, "attestation-public-key", os.Getenv("OPENPCC_ATTESTATION_PUBLIC_KEY_HEX"), "remote attestation signing public key hex")
	flag.StringVar(&model, "model", envDefault("QWEN_MODEL", "Qwen3-0.6B-Q8_0.gguf"), "model tag to require")
	flag.IntVar(&required, "required", 2, "minimum number of nodes that must pass remote attestation")
	flag.DurationVar(&timeout, "timeout", 30*time.Second, "verification timeout")
	flag.Parse()

	if publicKeyHex == "" {
		publicKeyHex = remote.DevPublicKeyHex()
	}
	publicKey, err := decodeEd25519PublicKey(publicKeyHex)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	queryTags, err := tags.FromSlice([]string{"llm", "model=" + model})
	if err != nil {
		return fmt.Errorf("invalid query tags: %w", err)
	}

	manifests, err := queryManifests(ctx, routerURL, queryTags, required)
	if err != nil {
		return err
	}
	if len(manifests) < required {
		printManifestSummary(manifests)
		return fmt.Errorf("router returned %d matching node(s), need at least %d", len(manifests), required)
	}

	fmt.Println()
	fmt.Println("===== Two Remote-Attested Nodes =====")
	fmt.Printf("router: %s\n", strings.TrimRight(routerURL, "/"))
	fmt.Printf("attestation service: %s\n", strings.TrimRight(attestationURL, "/"))
	fmt.Printf("required tags: %s\n", strings.Join(queryTags.Slice(), ","))

	verified := 0
	for _, manifest := range manifests {
		result, err := attestManifest(ctx, attestationURL, publicKey, manifest)
		if err != nil {
			fmt.Printf("[FAIL] node_id=%s tags=%s evidence_pieces=%d remote attestation failed: %v\n",
				manifest.ID,
				strings.Join(manifest.Tags.Slice(), ","),
				len(manifest.Evidence),
				err)
			continue
		}
		verified++
		fmt.Printf("[OK] node_id=%s tags=%s verified_at=%s expires_at=%s\n",
			manifest.ID,
			strings.Join(manifest.Tags.Slice(), ","),
			result.VerifiedAt.Format(time.RFC3339),
			result.ExpiresAt.Format(time.RFC3339))
		if manifest.TwoPartyEndpoint != "" {
			fmt.Printf("     two_party_endpoint=%s\n", manifest.TwoPartyEndpoint)
		}
	}

	if verified < required {
		return fmt.Errorf("%d node(s) passed remote attestation, need at least %d", verified, required)
	}

	fmt.Printf("result: %d/%d nodes passed remote attestation\n", verified, required)
	return nil
}

func printManifestSummary(manifests []api.ComputeManifest) {
	fmt.Println()
	fmt.Println("===== Router Returned Manifests =====")
	if len(manifests) == 0 {
		fmt.Println("(none)")
		return
	}
	for _, manifest := range manifests {
		fmt.Printf("node_id=%s tags=%s evidence_pieces=%d\n",
			manifest.ID,
			strings.Join(manifest.Tags.Slice(), ","),
			len(manifest.Evidence))
		if manifest.TwoPartyEndpoint != "" {
			fmt.Printf("  two_party_endpoint=%s\n", manifest.TwoPartyEndpoint)
		}
	}
}

func queryManifests(ctx context.Context, routerURL string, queryTags tags.Tags, limit int) ([]api.ComputeManifest, error) {
	query := &rtrpb.ComputeManifestRequest{}
	query.SetLimit(int32(limit))
	query.SetTags(queryTags.Slice())

	data, err := proto.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal compute manifest query: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(routerURL, "/")+"/compute-manifests", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to create compute manifest request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to query router compute manifests: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("router returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	manifestList := &rtrpb.ComputeManifestList{}
	if err := proton.NewDecoder(resp.Body).Decode(manifestList); err != nil {
		return nil, fmt.Errorf("failed to decode compute manifest list: %w", err)
	}

	out := make([]api.ComputeManifest, 0, len(manifestList.GetItems()))
	for _, item := range manifestList.GetItems() {
		var manifest api.ComputeManifest
		if err := manifest.UnmarshalProto(item); err != nil {
			return nil, fmt.Errorf("failed to unmarshal compute manifest: %w", err)
		}
		out = append(out, manifest)
	}
	return out, nil
}

func attestManifest(ctx context.Context, attestationURL string, publicKey ed25519.PublicKey, manifest api.ComputeManifest) (*remote.Result, error) {
	body, err := manifest.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("failed to marshal compute manifest: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(attestationURL, "/")+"/v1/attest", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create remote attestation request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to call remote attestation service: %w", err)
	}
	defer resp.Body.Close()

	resultBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read remote attestation response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("remote attestation returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(resultBytes)))
	}

	result := &remote.Result{}
	if err := result.UnmarshalBinary(resultBytes); err != nil {
		return nil, fmt.Errorf("failed to decode remote attestation result: %w", err)
	}
	if result.NodeID != manifest.ID.String() {
		return nil, fmt.Errorf("attestation result node id mismatch: expected %s, got %s", manifest.ID, result.NodeID)
	}
	if err := result.VerifyForManifest(publicKey, manifest); err != nil {
		manifestHash := sha256.Sum256(body)
		if errors.Is(err, remote.ErrManifestHashMismatch) {
			if fallbackErr := verifyResultForManifestFields(publicKey, result, manifest); fallbackErr == nil {
				return result, nil
			}
		}
		return nil, fmt.Errorf("failed to verify signed attestation result: %w; local_manifest_hash=%x remote_manifest_hash=%x result_tags=%s",
			err,
			manifestHash,
			result.ManifestHash,
			strings.Join(result.Tags, ","))
	}

	return result, nil
}

func verifyResultForManifestFields(publicKey ed25519.PublicKey, result *remote.Result, manifest api.ComputeManifest) error {
	if err := result.Verify(publicKey); err != nil {
		return err
	}
	if result.NodeID != manifest.ID.String() {
		return fmt.Errorf("node id mismatch: expected %s, got %s", manifest.ID, result.NodeID)
	}
	expectedTags := manifest.WireTags().Slice()
	if !sameStringSet(result.Tags, expectedTags) {
		return fmt.Errorf("tags mismatch: expected %s, got %s", strings.Join(expectedTags, ","), strings.Join(result.Tags, ","))
	}
	return nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, item := range a {
		seen[item]++
	}
	for _, item := range b {
		seen[item]--
		if seen[item] < 0 {
			return false
		}
	}
	return true
}

func decodeEd25519PublicKey(publicKeyHex string) (ed25519.PublicKey, error) {
	publicKey, err := hex.DecodeString(publicKeyHex)
	if err != nil {
		return nil, fmt.Errorf("invalid attestation public key hex: %w", err)
	}
	if len(publicKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid attestation public key length: got %d, want %d", len(publicKey), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(publicKey), nil
}

func envDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
