package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var secretShareKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type SecretShareConfig struct {
	// NodeName is written into persisted demo records so two local parties are easy to distinguish.
	NodeName string `yaml:"node_name"`
	// Directory is where demo secret shares are persisted.
	Directory string `yaml:"directory"`
}

type secretShareRequest struct {
	Share   int64 `json:"share"`
	Modulus int64 `json:"modulus"`
}

type secretShareRecord struct {
	Node        string    `json:"node"`
	Key         string    `json:"key"`
	Share       int64     `json:"share"`
	LocalResult int64     `json:"local_result"`
	Modulus     int64     `json:"modulus"`
	SavedAt     time.Time `json:"saved_at"`
}

func (s *RouterComService) registerSecretShareHandlers(mux *http.ServeMux) {
	mux.HandleFunc("POST /_demo/shares/{key}", s.saveSecretShareHandler)
	mux.HandleFunc("GET /_demo/shares/{key}", s.getSecretShareHandler)
	mux.HandleFunc("GET /_demo/shares/{key}/result", s.getSecretShareResultHandler)
}

func (s *RouterComService) saveSecretShareHandler(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.secretShareConfig()
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	key, err := validSecretShareKey(r.PathValue("key"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var req secretShareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if req.Modulus <= 1 {
		http.Error(w, "modulus must be greater than 1", http.StatusBadRequest)
		return
	}

	share := mod(req.Share, req.Modulus)
	rec := secretShareRecord{
		Node:        cfg.NodeName,
		Key:         key,
		Share:       share,
		LocalResult: share,
		Modulus:     req.Modulus,
		SavedAt:     time.Now().UTC(),
	}

	if err := os.MkdirAll(cfg.Directory, 0o700); err != nil {
		http.Error(w, fmt.Sprintf("failed to create share directory: %v", err), http.StatusInternalServerError)
		return
	}

	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		http.Error(w, "failed to encode share", http.StatusInternalServerError)
		return
	}
	b = append(b, '\n')

	if err := os.WriteFile(secretSharePath(cfg.Directory, key), b, 0o600); err != nil {
		http.Error(w, fmt.Sprintf("failed to save share: %v", err), http.StatusInternalServerError)
		return
	}

	writeSecretShareJSON(w, http.StatusCreated, rec)
}

func (s *RouterComService) getSecretShareHandler(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.readSecretShareRecord(w, r)
	if !ok {
		return
	}
	writeSecretShareJSON(w, http.StatusOK, rec)
}

func (s *RouterComService) getSecretShareResultHandler(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.readSecretShareRecord(w, r)
	if !ok {
		return
	}
	rec.LocalResult = mod(rec.Share, rec.Modulus)
	writeSecretShareJSON(w, http.StatusOK, rec)
}

func (s *RouterComService) readSecretShareRecord(w http.ResponseWriter, r *http.Request) (secretShareRecord, bool) {
	cfg, err := s.secretShareConfig()
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return secretShareRecord{}, false
	}

	key, err := validSecretShareKey(r.PathValue("key"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return secretShareRecord{}, false
	}

	b, err := os.ReadFile(secretSharePath(cfg.Directory, key))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, "share not found", http.StatusNotFound)
			return secretShareRecord{}, false
		}
		http.Error(w, fmt.Sprintf("failed to read share: %v", err), http.StatusInternalServerError)
		return secretShareRecord{}, false
	}

	var rec secretShareRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		http.Error(w, "stored share is invalid", http.StatusInternalServerError)
		return secretShareRecord{}, false
	}
	return rec, true
}

func (s *RouterComService) secretShareConfig() (*SecretShareConfig, error) {
	if s.config == nil || s.config.SecretShare == nil || s.config.SecretShare.Directory == "" {
		return nil, errors.New("secret share demo store is disabled")
	}
	cfg := *s.config.SecretShare
	if cfg.NodeName == "" {
		cfg.NodeName = "mem-compute"
	}
	return &cfg, nil
}

func validSecretShareKey(key string) (string, error) {
	if key == "" {
		return "", errors.New("share key is required")
	}
	if !secretShareKeyPattern.MatchString(key) {
		return "", errors.New("share key may only contain letters, numbers, dots, underscores, and dashes")
	}
	return key, nil
}

func secretSharePath(dir string, key string) string {
	return filepath.Join(dir, key+".json")
}

func writeSecretShareJSON(w http.ResponseWriter, status int, rec secretShareRecord) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(rec)
}

func mod(v, m int64) int64 {
	out := v % m
	if out < 0 {
		out += m
	}
	return out
}
