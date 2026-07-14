package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestTwoPCIdentitySessionFlow(t *testing.T) {
	handler := newTwoPCTestHandler("party-a")

	resp := doTwoPCJSON(t, handler, http.MethodPost, "/_2pc/sessions", map[string]any{
		"session_id": "session-1",
		"modulus":    97,
		"operation":  "identity",
	}, http.StatusCreated)

	if resp.Node != "party-a" {
		t.Fatalf("node = %q, want party-a", resp.Node)
	}
	if resp.State != "created" {
		t.Fatalf("state = %q, want created", resp.State)
	}
	if resp.InputShare != nil || resp.OutputShare != nil {
		t.Fatalf("new session shares = input:%v output:%v, want nil", resp.InputShare, resp.OutputShare)
	}

	resp = doTwoPCJSON(t, handler, http.MethodPost, "/_2pc/sessions/session-1/input-share", map[string]any{
		"share": -3,
	}, http.StatusOK)
	if resp.InputShare == nil || *resp.InputShare != 94 {
		t.Fatalf("input_share = %v, want 94", resp.InputShare)
	}
	if resp.State != "input-ready" {
		t.Fatalf("state = %q, want input-ready", resp.State)
	}

	doTwoPCJSON(t, handler, http.MethodGet, "/_2pc/sessions/session-1/output-share", nil, http.StatusConflict)

	resp = doTwoPCJSON(t, handler, http.MethodPost, "/_2pc/sessions/session-1/run", map[string]any{
		"operation": "identity",
	}, http.StatusOK)
	if resp.OutputShare == nil || *resp.OutputShare != 94 {
		t.Fatalf("output_share = %v, want 94", resp.OutputShare)
	}
	if resp.State != "complete" {
		t.Fatalf("state = %q, want complete", resp.State)
	}

	resp = doTwoPCJSON(t, handler, http.MethodGet, "/_2pc/sessions/session-1/output-share", nil, http.StatusOK)
	if resp.OutputShare == nil || *resp.OutputShare != 94 {
		t.Fatalf("GET output_share = %v, want 94", resp.OutputShare)
	}
}

func TestTwoPCSessionRejectsUnsupportedOperation(t *testing.T) {
	handler := newTwoPCTestHandler("party-a")

	doTwoPCJSON(t, handler, http.MethodPost, "/_2pc/sessions", map[string]any{
		"session_id": "session-1",
		"modulus":    97,
		"operation":  "public_matmul",
	}, http.StatusBadRequest)
}

func TestTwoPCPublicLinearSessionFlow(t *testing.T) {
	partyA := newTwoPCTestHandler("party-a")
	partyB := newTwoPCTestHandler("party-b")
	weights := [][]uint64{
		{2, 3, 5},
		{7, 11, 13},
	}
	xPlain := []uint64{17, 19}
	xA := []uint64{4, 30}
	xB := []uint64{xPlain[0] - xA[0], xPlain[1] - xA[1]}

	for _, tc := range []struct {
		name        string
		handler     http.Handler
		vectorShare []uint64
	}{
		{name: "party-a", handler: partyA, vectorShare: xA},
		{name: "party-b", handler: partyB, vectorShare: xB},
	} {
		resp := doTwoPCJSON(t, tc.handler, http.MethodPost, "/_2pc/sessions", map[string]any{
			"session_id": "linear-1",
			"modulus":    97,
			"operation":  "public_linear",
			"weights":    weights,
		}, http.StatusCreated)
		if resp.Operation != "public_linear" {
			t.Fatalf("%s operation = %q, want public_linear", tc.name, resp.Operation)
		}

		resp = doTwoPCJSON(t, tc.handler, http.MethodPost, "/_2pc/sessions/linear-1/input-share", map[string]any{
			"vector_share": tc.vectorShare,
		}, http.StatusOK)
		if !reflect.DeepEqual(resp.InputVectorShare, tc.vectorShare) {
			t.Fatalf("%s input_vector_share = %v, want %v", tc.name, resp.InputVectorShare, tc.vectorShare)
		}

		doTwoPCJSON(t, tc.handler, http.MethodPost, "/_2pc/sessions/linear-1/run", map[string]any{
			"operation": "public_linear",
		}, http.StatusOK)
	}

	outA := doTwoPCJSON(t, partyA, http.MethodGet, "/_2pc/sessions/linear-1/output-share", nil, http.StatusOK)
	outB := doTwoPCJSON(t, partyB, http.MethodGet, "/_2pc/sessions/linear-1/output-share", nil, http.StatusOK)
	got := make([]uint64, len(outA.OutputVectorShare))
	for i := range got {
		got[i] = outA.OutputVectorShare[i] + outB.OutputVectorShare[i]
	}
	want := []uint64{167, 260, 332}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reconstructed public_linear = %v, want %v", got, want)
	}
}

func TestTwoPCPublicLinearMatrixSessionFlow(t *testing.T) {
	partyA := newTwoPCTestHandler("party-a")
	partyB := newTwoPCTestHandler("party-b")
	weights := [][]uint64{
		{2, 3},
		{5, 7},
	}
	xPlain := [][]uint64{
		{11, 13},
		{17, 19},
	}
	xA := [][]uint64{
		{4, 30},
		{8, 9},
	}
	xB := [][]uint64{
		{xPlain[0][0] - xA[0][0], xPlain[0][1] - xA[0][1]},
		{xPlain[1][0] - xA[1][0], xPlain[1][1] - xA[1][1]},
	}

	for _, tc := range []struct {
		name        string
		handler     http.Handler
		matrixShare [][]uint64
	}{
		{name: "party-a", handler: partyA, matrixShare: xA},
		{name: "party-b", handler: partyB, matrixShare: xB},
	} {
		resp := doTwoPCJSON(t, tc.handler, http.MethodPost, "/_2pc/sessions", map[string]any{
			"session_id": "linear-matrix-1",
			"modulus":    97,
			"operation":  "public_linear_matrix",
			"weights":    weights,
		}, http.StatusCreated)
		if resp.Operation != "public_linear_matrix" {
			t.Fatalf("%s operation = %q, want public_linear_matrix", tc.name, resp.Operation)
		}

		resp = doTwoPCJSON(t, tc.handler, http.MethodPost, "/_2pc/sessions/linear-matrix-1/input-share", map[string]any{
			"matrix_share": tc.matrixShare,
		}, http.StatusOK)
		if !reflect.DeepEqual(resp.InputMatrixShare, tc.matrixShare) {
			t.Fatalf("%s input_matrix_share = %v, want %v", tc.name, resp.InputMatrixShare, tc.matrixShare)
		}

		doTwoPCJSON(t, tc.handler, http.MethodPost, "/_2pc/sessions/linear-matrix-1/run", map[string]any{
			"operation": "public_linear_matrix",
		}, http.StatusOK)
	}

	outA := doTwoPCJSON(t, partyA, http.MethodGet, "/_2pc/sessions/linear-matrix-1/output-share", nil, http.StatusOK)
	outB := doTwoPCJSON(t, partyB, http.MethodGet, "/_2pc/sessions/linear-matrix-1/output-share", nil, http.StatusOK)
	got := make([][]uint64, len(outA.OutputMatrixShare))
	for row := range got {
		got[row] = make([]uint64, len(outA.OutputMatrixShare[row]))
		for col := range got[row] {
			got[row][col] = outA.OutputMatrixShare[row][col] + outB.OutputMatrixShare[row][col]
		}
	}
	want := [][]uint64{
		{87, 124},
		{129, 184},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reconstructed public_linear_matrix = %v, want %v", got, want)
	}
}

func TestTwoPCBeaverMulSessionFlow(t *testing.T) {
	partyA := newTwoPCTestHandler("party-a")
	partyB := newTwoPCTestHandler("party-b")
	x := []uint64{3, 5, 8}
	y := []uint64{7, 11, 13}
	xA := []uint64{101, 102, 103}
	yA := []uint64{201, 202, 203}
	xB := []uint64{x[0] - xA[0], x[1] - xA[1], x[2] - xA[2]}
	yB := []uint64{y[0] - yA[0], y[1] - yA[1], y[2] - yA[2]}

	a := []uint64{2, 4, 6}
	b := []uint64{9, 10, 12}
	c := []uint64{a[0] * b[0], a[1] * b[1], a[2] * b[2]}
	aA := []uint64{301, 302, 303}
	bA := []uint64{401, 402, 403}
	cA := []uint64{501, 502, 503}
	aB := []uint64{a[0] - aA[0], a[1] - aA[1], a[2] - aA[2]}
	bB := []uint64{b[0] - bA[0], b[1] - bA[1], b[2] - bA[2]}
	cB := []uint64{c[0] - cA[0], c[1] - cA[1], c[2] - cA[2]}

	type partyInput struct {
		name          string
		handler       http.Handler
		xShare        []uint64
		yShare        []uint64
		tripleAShare  []uint64
		tripleBShare  []uint64
		tripleCShare  []uint64
		addPublicTerm bool
	}
	parties := []partyInput{
		{name: "party-a", handler: partyA, xShare: xA, yShare: yA, tripleAShare: aA, tripleBShare: bA, tripleCShare: cA, addPublicTerm: true},
		{name: "party-b", handler: partyB, xShare: xB, yShare: yB, tripleAShare: aB, tripleBShare: bB, tripleCShare: cB},
	}

	maskResponses := make([]twoPCSessionResponse, 0, 2)
	for _, party := range parties {
		resp := doTwoPCJSON(t, party.handler, http.MethodPost, "/_2pc/sessions", map[string]any{
			"session_id": "mul-1",
			"modulus":    97,
			"operation":  "beaver_mul",
		}, http.StatusCreated)
		if resp.Operation != "beaver_mul" {
			t.Fatalf("%s operation = %q, want beaver_mul", party.name, resp.Operation)
		}

		resp = doTwoPCJSON(t, party.handler, http.MethodPost, "/_2pc/sessions/mul-1/input-share", map[string]any{
			"x_share":         party.xShare,
			"y_share":         party.yShare,
			"triple_a_share":  party.tripleAShare,
			"triple_b_share":  party.tripleBShare,
			"triple_c_share":  party.tripleCShare,
			"add_public_term": party.addPublicTerm,
		}, http.StatusOK)
		if resp.State != "input-ready" {
			t.Fatalf("%s input state = %q, want input-ready", party.name, resp.State)
		}

		resp = doTwoPCJSON(t, party.handler, http.MethodPost, "/_2pc/sessions/mul-1/run", map[string]any{
			"operation": "beaver_mul",
		}, http.StatusOK)
		if resp.State != "mask-ready" {
			t.Fatalf("%s mask state = %q, want mask-ready", party.name, resp.State)
		}
		maskResponses = append(maskResponses, resp)
	}

	openedD := make([]uint64, len(x))
	openedE := make([]uint64, len(x))
	for i := range x {
		openedD[i] = maskResponses[0].MaskDShare[i] + maskResponses[1].MaskDShare[i]
		openedE[i] = maskResponses[0].MaskEShare[i] + maskResponses[1].MaskEShare[i]
	}

	for _, party := range parties {
		resp := doTwoPCJSON(t, party.handler, http.MethodPost, "/_2pc/sessions/mul-1/input-share", map[string]any{
			"opened_d": openedD,
			"opened_e": openedE,
		}, http.StatusOK)
		if resp.State != "opening-ready" {
			t.Fatalf("%s opening state = %q, want opening-ready", party.name, resp.State)
		}
		doTwoPCJSON(t, party.handler, http.MethodPost, "/_2pc/sessions/mul-1/run", map[string]any{
			"operation": "beaver_mul",
		}, http.StatusOK)
	}

	outA := doTwoPCJSON(t, partyA, http.MethodGet, "/_2pc/sessions/mul-1/output-share", nil, http.StatusOK)
	outB := doTwoPCJSON(t, partyB, http.MethodGet, "/_2pc/sessions/mul-1/output-share", nil, http.StatusOK)
	got := make([]uint64, len(outA.OutputVectorShare))
	for i := range got {
		got[i] = outA.OutputVectorShare[i] + outB.OutputVectorShare[i]
	}
	want := []uint64{x[0] * y[0], x[1] * y[1], x[2] * y[2]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reconstructed beaver_mul = %v, want %v", got, want)
	}
}

func newTwoPCTestHandler(nodeName string) http.Handler {
	svc := &RouterComService{
		config: &RCSConfig{
			SecretShare: &SecretShareConfig{
				NodeName: nodeName,
			},
		},
		twoPCSessions: map[string]*twoPCSession{},
	}
	setupHandlers(svc)
	return svc
}

func doTwoPCJSON(t *testing.T, handler http.Handler, method string, path string, body any, wantStatus int) twoPCSessionResponse {
	t.Helper()

	var reqBody bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&reqBody).Encode(body); err != nil {
			t.Fatalf("failed to encode request body: %v", err)
		}
	}

	req := httptest.NewRequest(method, path, &reqBody)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != wantStatus {
		t.Fatalf("%s %s status = %d, want %d; body=%s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	if rec.Code < 200 || rec.Code >= 300 {
		return twoPCSessionResponse{}
	}

	var resp twoPCSessionResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	return resp
}
