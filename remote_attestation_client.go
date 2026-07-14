// Copyright 2025 Nonvolatile Inc. d/b/a Confident Security

// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at

//     https://www.apache.org/licenses/LICENSE-2.0

// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package openpcc

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"net/http"
	"strings"

	ev "github.com/openpcc/openpcc/attestation/evidence"
	"github.com/openpcc/openpcc/attestation/remote"
	"github.com/openpcc/openpcc/attestation/verify"
	"github.com/openpcc/openpcc/httpfmt"
	"github.com/openpcc/openpcc/httpretry"
	"github.com/openpcc/openpcc/router/api"
)

type computeManifestVerifier interface {
	VerifyComputeManifest(ctx context.Context, manifest api.ComputeManifest) (*ev.ComputeData, error)
}

type localComputeManifestVerifier struct {
	verifier verify.Verifier
}

func (v *localComputeManifestVerifier) VerifyComputeManifest(ctx context.Context, manifest api.ComputeManifest) (*ev.ComputeData, error) {
	return v.verifier.VerifyComputeNode(ctx, manifest.Evidence)
}

type remoteComputeManifestVerifier struct {
	httpClient *http.Client
	baseURL    string
	publicKey  ed25519.PublicKey
}

func newRemoteComputeManifestVerifier(httpClient *http.Client, baseURL string, publicKey []byte) *remoteComputeManifestVerifier {
	return &remoteComputeManifestVerifier{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(baseURL, "/"),
		publicKey:  ed25519.PublicKey(publicKey),
	}
}

func (v *remoteComputeManifestVerifier) VerifyComputeManifest(ctx context.Context, manifest api.ComputeManifest) (*ev.ComputeData, error) {
	body, err := manifest.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("failed to marshal compute manifest for remote attestation: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.baseURL+"/v1/attest", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create remote attestation request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := httpretry.Do(v.httpClient, req)
	if err != nil {
		return nil, fmt.Errorf("failed to call remote attestation server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("unexpected remote attestation status code %d", resp.StatusCode)
		return nil, httpfmt.ParseBodyAsError(resp, err)
	}

	resultBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read remote attestation result: %w", err)
	}

	result := &remote.Result{}
	if err := result.UnmarshalBinary(resultBytes); err != nil {
		return nil, fmt.Errorf("failed to decode remote attestation result: %w", err)
	}
	if result.NodeID != manifest.ID.String() {
		return nil, fmt.Errorf("remote attestation result node id mismatch: expected %s, got %s", manifest.ID, result.NodeID)
	}
	if err := result.VerifyForManifest(v.publicKey, manifest); err != nil {
		return nil, fmt.Errorf("failed to verify remote attestation result: %w", err)
	}

	data := result.ComputeData()
	return &data, nil
}
