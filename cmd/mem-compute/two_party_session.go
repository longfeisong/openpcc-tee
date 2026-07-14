package main

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/openpcc/openpcc/twopc"
)

const (
	twoPCIdentityOperation           = "identity"
	twoPCPublicLinearOperation       = "public_linear"
	twoPCPublicLinearMatrixOperation = "public_linear_matrix"
	twoPCBeaverMulOperation          = "beaver_mul"
)

type twoPCSession struct {
	SessionID         string
	Modulus           int64
	Operation         string
	InputShare        *int64
	OutputShare       *int64
	InputVectorShare  []uint64
	OutputVectorShare []uint64
	InputMatrixShare  [][]uint64
	OutputMatrixShare [][]uint64
	Weights           [][]uint64
	XShare            []uint64
	YShare            []uint64
	TripleAShare      []uint64
	TripleBShare      []uint64
	TripleCShare      []uint64
	OpenedD           []uint64
	OpenedE           []uint64
	MaskDShare        []uint64
	MaskEShare        []uint64
	AddPublicTerm     bool
	State             string
}

type twoPCSessionRequest struct {
	SessionID string     `json:"session_id"`
	Modulus   int64      `json:"modulus"`
	Operation string     `json:"operation"`
	Weights   [][]uint64 `json:"weights,omitempty"`
}

type twoPCInputShareRequest struct {
	Share         int64      `json:"share"`
	VectorShare   []uint64   `json:"vector_share,omitempty"`
	MatrixShare   [][]uint64 `json:"matrix_share,omitempty"`
	XShare        []uint64   `json:"x_share,omitempty"`
	YShare        []uint64   `json:"y_share,omitempty"`
	TripleAShare  []uint64   `json:"triple_a_share,omitempty"`
	TripleBShare  []uint64   `json:"triple_b_share,omitempty"`
	TripleCShare  []uint64   `json:"triple_c_share,omitempty"`
	OpenedD       []uint64   `json:"opened_d,omitempty"`
	OpenedE       []uint64   `json:"opened_e,omitempty"`
	AddPublicTerm *bool      `json:"add_public_term,omitempty"`
}

type twoPCSessionResponse struct {
	SessionID         string     `json:"session_id"`
	Node              string     `json:"node"`
	Operation         string     `json:"operation"`
	Modulus           int64      `json:"modulus"`
	InputShare        *int64     `json:"input_share,omitempty"`
	OutputShare       *int64     `json:"output_share,omitempty"`
	InputVectorShare  []uint64   `json:"input_vector_share,omitempty"`
	OutputVectorShare []uint64   `json:"output_vector_share,omitempty"`
	InputMatrixShare  [][]uint64 `json:"input_matrix_share,omitempty"`
	OutputMatrixShare [][]uint64 `json:"output_matrix_share,omitempty"`
	MaskDShare        []uint64   `json:"mask_d_share,omitempty"`
	MaskEShare        []uint64   `json:"mask_e_share,omitempty"`
	State             string     `json:"state"`
}

func (s *RouterComService) registerTwoPCHandlers(mux *http.ServeMux) {
	mux.HandleFunc("POST /_2pc/sessions", s.createTwoPCSessionHandler)
	mux.HandleFunc("POST /_2pc/sessions/{id}/input-share", s.setTwoPCInputShareHandler)
	mux.HandleFunc("POST /_2pc/sessions/{id}/run", s.runTwoPCSessionHandler)
	mux.HandleFunc("GET /_2pc/sessions/{id}/output-share", s.getTwoPCOutputShareHandler)
}

func (s *RouterComService) createTwoPCSessionHandler(w http.ResponseWriter, r *http.Request) {
	var req twoPCSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	sessionID, err := validSecretShareKey(req.SessionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Modulus <= 1 {
		http.Error(w, "modulus must be greater than 1", http.StatusBadRequest)
		return
	}
	if req.Operation == "" {
		req.Operation = twoPCIdentityOperation
	}
	switch req.Operation {
	case twoPCIdentityOperation:
	case twoPCPublicLinearOperation, twoPCPublicLinearMatrixOperation:
		if err := validatePublicLinearWeights(req.Weights); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	case twoPCBeaverMulOperation:
	default:
		http.Error(w, fmt.Sprintf("unsupported two-party operation %q", req.Operation), http.StatusBadRequest)
		return
	}

	session := &twoPCSession{
		SessionID: sessionID,
		Modulus:   req.Modulus,
		Operation: req.Operation,
		Weights:   cloneWeights(req.Weights),
		State:     "created",
	}

	s.twoPCMu.Lock()
	s.ensureTwoPCSessionMap()
	s.twoPCSessions[sessionID] = session
	resp := s.twoPCSessionResponse(session)
	s.twoPCMu.Unlock()

	writeTwoPCSessionJSON(w, http.StatusCreated, resp)
}

func (s *RouterComService) setTwoPCInputShareHandler(w http.ResponseWriter, r *http.Request) {
	var req twoPCInputShareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	sessionID, err := validSecretShareKey(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.twoPCMu.Lock()
	session, ok := s.twoPCSessions[sessionID]
	if !ok {
		s.twoPCMu.Unlock()
		http.Error(w, "two-party session not found", http.StatusNotFound)
		return
	}

	switch session.Operation {
	case twoPCIdentityOperation:
		share := mod(req.Share, session.Modulus)
		session.InputShare = &share
		session.OutputShare = nil
		session.InputVectorShare = nil
		session.OutputVectorShare = nil
		session.InputMatrixShare = nil
		session.OutputMatrixShare = nil
	case twoPCPublicLinearOperation:
		if len(req.VectorShare) != len(session.Weights) {
			s.twoPCMu.Unlock()
			http.Error(w, fmt.Sprintf("vector_share length %d does not match weight rows %d", len(req.VectorShare), len(session.Weights)), http.StatusBadRequest)
			return
		}
		session.InputVectorShare = cloneUint64s(req.VectorShare)
		session.OutputVectorShare = nil
		session.InputMatrixShare = nil
		session.OutputMatrixShare = nil
		session.InputShare = nil
		session.OutputShare = nil
	case twoPCPublicLinearMatrixOperation:
		if err := validatePublicLinearMatrixShare(req.MatrixShare, session.Weights); err != nil {
			s.twoPCMu.Unlock()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		session.InputMatrixShare = cloneMatrix(req.MatrixShare)
		session.OutputMatrixShare = nil
		session.InputVectorShare = nil
		session.OutputVectorShare = nil
		session.InputShare = nil
		session.OutputShare = nil
	case twoPCBeaverMulOperation:
		if len(req.OpenedD) > 0 || len(req.OpenedE) > 0 {
			if len(req.OpenedD) != len(req.OpenedE) {
				s.twoPCMu.Unlock()
				http.Error(w, fmt.Sprintf("opened_d and opened_e lengths differ: %d vs %d", len(req.OpenedD), len(req.OpenedE)), http.StatusBadRequest)
				return
			}
			if len(session.TripleAShare) != len(req.OpenedD) {
				s.twoPCMu.Unlock()
				http.Error(w, fmt.Sprintf("opened length %d does not match triple count %d", len(req.OpenedD), len(session.TripleAShare)), http.StatusBadRequest)
				return
			}
			session.OpenedD = cloneUint64s(req.OpenedD)
			session.OpenedE = cloneUint64s(req.OpenedE)
			session.OutputVectorShare = nil
			session.State = "opening-ready"
			resp := s.twoPCSessionResponse(session)
			s.twoPCMu.Unlock()

			writeTwoPCSessionJSON(w, http.StatusOK, resp)
			return
		}
		if err := validateBeaverMulInput(req); err != nil {
			s.twoPCMu.Unlock()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		session.XShare = cloneUint64s(req.XShare)
		session.YShare = cloneUint64s(req.YShare)
		session.TripleAShare = cloneUint64s(req.TripleAShare)
		session.TripleBShare = cloneUint64s(req.TripleBShare)
		session.TripleCShare = cloneUint64s(req.TripleCShare)
		session.AddPublicTerm = req.AddPublicTerm != nil && *req.AddPublicTerm
		session.OpenedD = nil
		session.OpenedE = nil
		session.MaskDShare = nil
		session.MaskEShare = nil
		session.OutputVectorShare = nil
		session.InputMatrixShare = nil
		session.OutputMatrixShare = nil
		session.InputVectorShare = nil
		session.InputShare = nil
		session.OutputShare = nil
	default:
		s.twoPCMu.Unlock()
		http.Error(w, fmt.Sprintf("unsupported two-party operation %q", session.Operation), http.StatusBadRequest)
		return
	}
	session.State = "input-ready"
	resp := s.twoPCSessionResponse(session)
	s.twoPCMu.Unlock()

	writeTwoPCSessionJSON(w, http.StatusOK, resp)
}

func (s *RouterComService) runTwoPCSessionHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Operation string `json:"operation"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}

	sessionID, err := validSecretShareKey(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.twoPCMu.Lock()
	session, ok := s.twoPCSessions[sessionID]
	if !ok {
		s.twoPCMu.Unlock()
		http.Error(w, "two-party session not found", http.StatusNotFound)
		return
	}

	if req.Operation == "" {
		req.Operation = session.Operation
	}
	if req.Operation != session.Operation {
		s.twoPCMu.Unlock()
		http.Error(w, fmt.Sprintf("operation mismatch: session uses %q, request uses %q", session.Operation, req.Operation), http.StatusBadRequest)
		return
	}
	if !isSupportedTwoPCOperation(session.Operation) {
		s.twoPCMu.Unlock()
		http.Error(w, fmt.Sprintf("unsupported two-party operation %q", session.Operation), http.StatusBadRequest)
		return
	}

	switch session.Operation {
	case twoPCIdentityOperation:
		if session.InputShare == nil {
			s.twoPCMu.Unlock()
			http.Error(w, "input share is required before run", http.StatusConflict)
			return
		}
		out := mod(*session.InputShare, session.Modulus)
		session.OutputShare = &out
	case twoPCPublicLinearOperation:
		if len(session.InputVectorShare) == 0 {
			s.twoPCMu.Unlock()
			http.Error(w, "input vector share is required before run", http.StatusConflict)
			return
		}
		out, err := runPublicLinear(session.InputVectorShare, session.Weights)
		if err != nil {
			s.twoPCMu.Unlock()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		session.OutputVectorShare = out
	case twoPCPublicLinearMatrixOperation:
		if len(session.InputMatrixShare) == 0 {
			s.twoPCMu.Unlock()
			http.Error(w, "input matrix share is required before run", http.StatusConflict)
			return
		}
		out, err := runPublicLinearMatrix(session.InputMatrixShare, session.Weights)
		if err != nil {
			s.twoPCMu.Unlock()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		session.OutputMatrixShare = out
	case twoPCBeaverMulOperation:
		if len(session.XShare) == 0 {
			s.twoPCMu.Unlock()
			http.Error(w, "beaver input shares are required before run", http.StatusConflict)
			return
		}
		if len(session.OpenedD) == 0 {
			maskD, maskE, err := runBeaverMaskShare(session.XShare, session.YShare, session.TripleAShare, session.TripleBShare, session.TripleCShare)
			if err != nil {
				s.twoPCMu.Unlock()
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			session.MaskDShare = maskD
			session.MaskEShare = maskE
			session.State = "mask-ready"
			resp := s.twoPCSessionResponse(session)
			s.twoPCMu.Unlock()

			writeTwoPCSessionJSON(w, http.StatusOK, resp)
			return
		}
		out, err := runBeaverMulShare(session.OpenedD, session.OpenedE, session.TripleAShare, session.TripleBShare, session.TripleCShare, session.AddPublicTerm)
		if err != nil {
			s.twoPCMu.Unlock()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		session.OutputVectorShare = out
	default:
		s.twoPCMu.Unlock()
		http.Error(w, fmt.Sprintf("unsupported two-party operation %q", session.Operation), http.StatusBadRequest)
		return
	}

	session.State = "complete"
	resp := s.twoPCSessionResponse(session)
	s.twoPCMu.Unlock()

	writeTwoPCSessionJSON(w, http.StatusOK, resp)
}

func (s *RouterComService) getTwoPCOutputShareHandler(w http.ResponseWriter, r *http.Request) {
	sessionID, err := validSecretShareKey(r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.twoPCMu.Lock()
	session, ok := s.twoPCSessions[sessionID]
	if !ok {
		s.twoPCMu.Unlock()
		http.Error(w, "two-party session not found", http.StatusNotFound)
		return
	}
	if session.OutputShare == nil && len(session.OutputVectorShare) == 0 && len(session.OutputMatrixShare) == 0 && len(session.MaskDShare) == 0 {
		s.twoPCMu.Unlock()
		http.Error(w, "output share is not ready", http.StatusConflict)
		return
	}
	resp := s.twoPCSessionResponse(session)
	s.twoPCMu.Unlock()
	writeTwoPCSessionJSON(w, http.StatusOK, resp)
}

func (s *RouterComService) twoPCSessionResponse(session *twoPCSession) twoPCSessionResponse {
	return twoPCSessionResponse{
		SessionID:         session.SessionID,
		Node:              s.twoPCNodeName(),
		Operation:         session.Operation,
		Modulus:           session.Modulus,
		InputShare:        cloneInt64Ptr(session.InputShare),
		OutputShare:       cloneInt64Ptr(session.OutputShare),
		InputVectorShare:  cloneUint64s(session.InputVectorShare),
		OutputVectorShare: cloneUint64s(session.OutputVectorShare),
		InputMatrixShare:  cloneMatrix(session.InputMatrixShare),
		OutputMatrixShare: cloneMatrix(session.OutputMatrixShare),
		MaskDShare:        cloneUint64s(session.MaskDShare),
		MaskEShare:        cloneUint64s(session.MaskEShare),
		State:             session.State,
	}
}

func writeTwoPCSessionJSON(w http.ResponseWriter, status int, resp twoPCSessionResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *RouterComService) ensureTwoPCSessionMap() {
	if s.twoPCSessions == nil {
		s.twoPCSessions = map[string]*twoPCSession{}
	}
}

func (s *RouterComService) twoPCNodeName() string {
	if s.config != nil && s.config.SecretShare != nil && s.config.SecretShare.NodeName != "" {
		return s.config.SecretShare.NodeName
	}
	return "mem-compute"
}

func cloneInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	out := *v
	return &out
}

func isSupportedTwoPCOperation(operation string) bool {
	return operation == twoPCIdentityOperation || operation == twoPCPublicLinearOperation || operation == twoPCPublicLinearMatrixOperation || operation == twoPCBeaverMulOperation
}

func validatePublicLinearWeights(weights [][]uint64) error {
	if len(weights) == 0 {
		return fmt.Errorf("%s requires non-empty weights", twoPCPublicLinearOperation)
	}
	outLen := len(weights[0])
	if outLen == 0 {
		return fmt.Errorf("%s requires at least one output column", twoPCPublicLinearOperation)
	}
	for row := range weights {
		if len(weights[row]) != outLen {
			return fmt.Errorf("weight row %d has length %d, want %d", row, len(weights[row]), outLen)
		}
	}
	return nil
}

func runPublicLinear(vectorShare []uint64, weights [][]uint64) ([]uint64, error) {
	shares := make([]twopc.Share, len(vectorShare))
	for i, value := range vectorShare {
		shares[i] = twopc.Share(value)
	}

	outShares, err := twopc.PublicMatMul(shares, weights)
	if err != nil {
		return nil, err
	}

	out := make([]uint64, len(outShares))
	for i, value := range outShares {
		out[i] = uint64(value)
	}
	return out, nil
}

func validatePublicLinearMatrixShare(matrixShare [][]uint64, weights [][]uint64) error {
	if len(matrixShare) == 0 {
		return fmt.Errorf("%s requires non-empty matrix_share", twoPCPublicLinearMatrixOperation)
	}
	for row := range matrixShare {
		if len(matrixShare[row]) != len(weights) {
			return fmt.Errorf("matrix_share row %d length %d does not match weight rows %d", row, len(matrixShare[row]), len(weights))
		}
	}
	return nil
}

func runPublicLinearMatrix(matrixShare [][]uint64, weights [][]uint64) ([][]uint64, error) {
	out := make([][]uint64, len(matrixShare))
	for row := range matrixShare {
		projected, err := runPublicLinear(matrixShare[row], weights)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", row, err)
		}
		out[row] = projected
	}
	return out, nil
}

func validateBeaverMulInput(req twoPCInputShareRequest) error {
	if len(req.XShare) == 0 {
		return fmt.Errorf("%s requires non-empty x_share", twoPCBeaverMulOperation)
	}
	if len(req.XShare) != len(req.YShare) {
		return fmt.Errorf("x_share and y_share lengths differ: %d vs %d", len(req.XShare), len(req.YShare))
	}
	if len(req.XShare) != len(req.TripleAShare) {
		return fmt.Errorf("x_share length %d does not match triple_a_share length %d", len(req.XShare), len(req.TripleAShare))
	}
	if len(req.XShare) != len(req.TripleBShare) {
		return fmt.Errorf("x_share length %d does not match triple_b_share length %d", len(req.XShare), len(req.TripleBShare))
	}
	if len(req.XShare) != len(req.TripleCShare) {
		return fmt.Errorf("x_share length %d does not match triple_c_share length %d", len(req.XShare), len(req.TripleCShare))
	}
	return nil
}

func runBeaverMaskShare(xShare, yShare, tripleAShare, tripleBShare, tripleCShare []uint64) ([]uint64, []uint64, error) {
	x, y, triples, err := beaverInputsToShares(xShare, yShare, tripleAShare, tripleBShare, tripleCShare)
	if err != nil {
		return nil, nil, err
	}
	maskD, maskE, err := twopc.BeaverMaskVectorShare(x, y, triples)
	if err != nil {
		return nil, nil, err
	}
	return sharesToUint64s(maskD), sharesToUint64s(maskE), nil
}

func runBeaverMulShare(openedD, openedE, tripleAShare, tripleBShare, tripleCShare []uint64, addPublicTerm bool) ([]uint64, error) {
	if len(openedD) != len(openedE) {
		return nil, fmt.Errorf("opened_d and opened_e lengths differ: %d vs %d", len(openedD), len(openedE))
	}
	if len(openedD) != len(tripleAShare) {
		return nil, fmt.Errorf("opened length %d does not match triple count %d", len(openedD), len(tripleAShare))
	}

	d := uint64sToShares(openedD)
	e := uint64sToShares(openedE)
	triples, err := beaverTriplesToShares(tripleAShare, tripleBShare, tripleCShare)
	if err != nil {
		return nil, err
	}
	out, err := twopc.BeaverMulVectorShare(d, e, triples, addPublicTerm)
	if err != nil {
		return nil, err
	}
	return sharesToUint64s(out), nil
}

func beaverInputsToShares(xShare, yShare, tripleAShare, tripleBShare, tripleCShare []uint64) ([]twopc.Share, []twopc.Share, []twopc.BeaverTripleShare, error) {
	x := uint64sToShares(xShare)
	y := uint64sToShares(yShare)
	triples, err := beaverTriplesToShares(tripleAShare, tripleBShare, tripleCShare)
	if err != nil {
		return nil, nil, nil, err
	}
	return x, y, triples, nil
}

func beaverTriplesToShares(tripleAShare, tripleBShare, tripleCShare []uint64) ([]twopc.BeaverTripleShare, error) {
	if len(tripleAShare) != len(tripleBShare) {
		return nil, fmt.Errorf("triple_a_share and triple_b_share lengths differ: %d vs %d", len(tripleAShare), len(tripleBShare))
	}
	if len(tripleAShare) != len(tripleCShare) {
		return nil, fmt.Errorf("triple_a_share and triple_c_share lengths differ: %d vs %d", len(tripleAShare), len(tripleCShare))
	}
	triples := make([]twopc.BeaverTripleShare, len(tripleAShare))
	for i := range triples {
		triples[i] = twopc.BeaverTripleShare{
			A: twopc.Share(tripleAShare[i]),
			B: twopc.Share(tripleBShare[i]),
			C: twopc.Share(tripleCShare[i]),
		}
	}
	return triples, nil
}

func uint64sToShares(in []uint64) []twopc.Share {
	out := make([]twopc.Share, len(in))
	for i, value := range in {
		out[i] = twopc.Share(value)
	}
	return out
}

func sharesToUint64s(in []twopc.Share) []uint64 {
	out := make([]uint64, len(in))
	for i, value := range in {
		out[i] = uint64(value)
	}
	return out
}

func cloneUint64s(in []uint64) []uint64 {
	if in == nil {
		return nil
	}
	out := make([]uint64, len(in))
	copy(out, in)
	return out
}

func cloneWeights(in [][]uint64) [][]uint64 {
	return cloneMatrix(in)
}

func cloneMatrix(in [][]uint64) [][]uint64 {
	if in == nil {
		return nil
	}
	out := make([][]uint64, len(in))
	for i := range in {
		out[i] = cloneUint64s(in[i])
	}
	return out
}
