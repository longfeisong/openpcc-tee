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

package remote

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/cloudflare/circl/hpke"
	ev "github.com/openpcc/openpcc/attestation/evidence"
	"github.com/openpcc/openpcc/router/api"
)

const DefaultResultTTL = time.Minute

var devSeed = sha256.Sum256([]byte("openpcc insecure local dev attestation signing key"))

var ErrManifestHashMismatch = errors.New("attestation result does not match compute manifest")

// DevPrivateKey returns a deterministic local-development signing key. Do not
// use it for production attestation decisions.
func DevPrivateKey() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(devSeed[:])
}

// DevPublicKey returns the public key matching DevPrivateKey.
func DevPublicKey() ed25519.PublicKey {
	return DevPrivateKey().Public().(ed25519.PublicKey)
}

func DevPublicKeyHex() string {
	return hex.EncodeToString(DevPublicKey())
}

type Result struct {
	NodeID       string    `json:"node_id"`
	ManifestHash []byte    `json:"manifest_hash"`
	Tags         []string  `json:"tags"`
	KEM          uint16    `json:"kem"`
	KDF          uint16    `json:"kdf"`
	AEAD         uint16    `json:"aead"`
	PublicKey    []byte    `json:"public_key"`
	VerifiedAt   time.Time `json:"verified_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	Signature    []byte    `json:"signature"`
}

type unsignedResult struct {
	NodeID       string    `json:"node_id"`
	ManifestHash []byte    `json:"manifest_hash"`
	Tags         []string  `json:"tags"`
	KEM          uint16    `json:"kem"`
	KDF          uint16    `json:"kdf"`
	AEAD         uint16    `json:"aead"`
	PublicKey    []byte    `json:"public_key"`
	VerifiedAt   time.Time `json:"verified_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func NewSignedResult(manifest api.ComputeManifest, data ev.ComputeData, ttl time.Duration, privateKey ed25519.PrivateKey) (*Result, error) {
	if ttl <= 0 {
		ttl = DefaultResultTTL
	}
	manifestBytes, err := manifest.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("failed to marshal manifest for attestation result: %w", err)
	}
	manifestHash := sha256.Sum256(manifestBytes)
	now := time.Now().UTC()
	r := &Result{
		NodeID:       manifest.ID.String(),
		ManifestHash: manifestHash[:],
		Tags:         manifest.WireTags().Slice(),
		KEM:          uint16(data.KEM),
		KDF:          uint16(data.KDF),
		AEAD:         uint16(data.AEAD),
		PublicKey:    data.PublicKey,
		VerifiedAt:   now,
		ExpiresAt:    now.Add(ttl),
	}
	if err := r.Sign(privateKey); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Result) Sign(privateKey ed25519.PrivateKey) error {
	if l := len(privateKey); l != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid attestation signing private key length: %d", l)
	}
	payload, err := r.signedPayload()
	if err != nil {
		return err
	}
	r.Signature = ed25519.Sign(privateKey, payload)
	return nil
}

func (r Result) Verify(publicKey ed25519.PublicKey) error {
	if l := len(publicKey); l != ed25519.PublicKeySize {
		return fmt.Errorf("invalid attestation signing public key length: %d", l)
	}
	if len(r.Signature) != ed25519.SignatureSize {
		return fmt.Errorf("invalid attestation result signature length: %d", len(r.Signature))
	}
	if time.Now().UTC().After(r.ExpiresAt) {
		return errors.New("attestation result has expired")
	}
	payload, err := r.signedPayload()
	if err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, payload, r.Signature) {
		return errors.New("invalid attestation result signature")
	}
	return nil
}

func (r Result) VerifyForManifest(publicKey ed25519.PublicKey, manifest api.ComputeManifest) error {
	if err := r.Verify(publicKey); err != nil {
		return err
	}
	manifestBytes, err := manifest.MarshalBinary()
	if err != nil {
		return fmt.Errorf("failed to marshal manifest for attestation result check: %w", err)
	}
	manifestHash := sha256.Sum256(manifestBytes)
	if !bytes.Equal(r.ManifestHash, manifestHash[:]) {
		return ErrManifestHashMismatch
	}
	return nil
}

func (r Result) ComputeData() ev.ComputeData {
	return ev.ComputeData{
		KEM:       hpke.KEM(r.KEM),
		KDF:       hpke.KDF(r.KDF),
		AEAD:      hpke.AEAD(r.AEAD),
		PublicKey: r.PublicKey,
	}
}

func (r Result) MarshalBinary() ([]byte, error) {
	return json.Marshal(r)
}

func (r *Result) UnmarshalBinary(data []byte) error {
	return json.Unmarshal(data, r)
}

func (r Result) signedPayload() ([]byte, error) {
	return json.Marshal(unsignedResult{
		NodeID:       r.NodeID,
		ManifestHash: r.ManifestHash,
		Tags:         r.Tags,
		KEM:          r.KEM,
		KDF:          r.KDF,
		AEAD:         r.AEAD,
		PublicKey:    r.PublicKey,
		VerifiedAt:   r.VerifiedAt.UTC(),
		ExpiresAt:    r.ExpiresAt.UTC(),
	})
}
