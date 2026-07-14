package main

import (
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/openpcc/openpcc/twopc"
)

func TestParsePublicLinearInputsInteger(t *testing.T) {
	vector, weights, floatVector, floatWeights, err := parsePublicLinearInputs("17,19", "[[2,3,5],[7,11,13]]", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(vector, []uint64{17, 19}) {
		t.Fatalf("vector = %v, want [17 19]", vector)
	}
	if !reflect.DeepEqual(weights, [][]uint64{{2, 3, 5}, {7, 11, 13}}) {
		t.Fatalf("weights = %v", weights)
	}
	if floatVector != nil || floatWeights != nil {
		t.Fatalf("float inputs = %v %v, want nil", floatVector, floatWeights)
	}
}

func TestParsePublicLinearInputsFixedPoint(t *testing.T) {
	vector, weights, floatVector, floatWeights, err := parsePublicLinearInputs("1.5,-2", "[[0.5,1],[-1,2]]", 8)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(floatVector, []float64{1.5, -2}) {
		t.Fatalf("float vector = %v", floatVector)
	}
	if !reflect.DeepEqual(floatWeights, [][]float64{{0.5, 1}, {-1, 2}}) {
		t.Fatalf("float weights = %v", floatWeights)
	}
	if got := twopc.DecodeFixed(vector[0], 8); math.Abs(got-1.5) > 1.0/256.0 {
		t.Fatalf("decoded vector[0] = %f, want 1.5", got)
	}
	if got := twopc.DecodeFixed(weights[1][0], 8); math.Abs(got+1) > 1.0/256.0 {
		t.Fatalf("decoded weights[1][0] = %f, want -1", got)
	}
}

func TestFixedPointPublicLinearTruncateError(t *testing.T) {
	vector, weights, floatVector, floatWeights, err := parsePublicLinearInputs("1.5,-2", "[[0.5,1],[-1,2]]", 8)
	if err != nil {
		t.Fatal(err)
	}
	shareA := []uint64{11, 22}
	shareB := []uint64{vector[0] - shareA[0], vector[1] - shareA[1]}

	yA, err := twopc.PublicMatMulPlain(shareA, weights)
	if err != nil {
		t.Fatal(err)
	}
	yB, err := twopc.PublicMatMulPlain(shareB, weights)
	if err != nil {
		t.Fatal(err)
	}
	truncatedShares, err := debugTruncateOutputShares(yA, yB, 8)
	if err != nil {
		t.Fatal(err)
	}
	decoded := twopc.DecodeFixedVector(sharesToUint64s(truncatedShares), 8)
	baseline, err := publicMatMulFloatPlain(floatVector, floatWeights)
	if err != nil {
		t.Fatal(err)
	}
	if maxErr := maxAbsError(decoded, baseline); maxErr > 1.0/128.0 {
		t.Fatalf("max fixed-point error = %f, want <= %f; decoded=%v baseline=%v", maxErr, 1.0/128.0, decoded, baseline)
	}
}

func TestParseDebugMLPInputsFixedPoint(t *testing.T) {
	vector, w1, w2, floatVector, floatW1, floatW2, err := parseDebugMLPInputs(
		"0.5,-1",
		"[[1,-0.5],[0.25,0.75]]",
		"[[0.5,-1],[1.5,0.25]]",
		8,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(floatVector, []float64{0.5, -1}) {
		t.Fatalf("float vector = %v", floatVector)
	}
	if !reflect.DeepEqual(floatW1, [][]float64{{1, -0.5}, {0.25, 0.75}}) {
		t.Fatalf("float w1 = %v", floatW1)
	}
	if !reflect.DeepEqual(floatW2, [][]float64{{0.5, -1}, {1.5, 0.25}}) {
		t.Fatalf("float w2 = %v", floatW2)
	}
	if got := twopc.DecodeFixed(vector[0], 8); math.Abs(got-0.5) > 1.0/256.0 {
		t.Fatalf("decoded vector[0] = %f, want 0.5", got)
	}
	if got := twopc.DecodeFixed(w1[0][1], 8); math.Abs(got+0.5) > 1.0/256.0 {
		t.Fatalf("decoded w1[0][1] = %f, want -0.5", got)
	}
	if got := twopc.DecodeFixed(w2[1][0], 8); math.Abs(got-1.5) > 1.0/256.0 {
		t.Fatalf("decoded w2[1][0] = %f, want 1.5", got)
	}
}

func TestDebugMLPFixedPointPipelineError(t *testing.T) {
	vector, w1, w2, floatVector, floatW1, floatW2, err := parseDebugMLPInputs(
		"0.5,-1",
		"[[1,-0.5],[0.25,0.75]]",
		"[[0.5,-1],[1.5,0.25]]",
		10,
	)
	if err != nil {
		t.Fatal(err)
	}

	inputA := []uint64{11, 22}
	inputB := []uint64{vector[0] - inputA[0], vector[1] - inputA[1]}
	hiddenA, err := twopc.PublicMatMulPlain(inputA, w1)
	if err != nil {
		t.Fatal(err)
	}
	hiddenB, err := twopc.PublicMatMulPlain(inputB, w1)
	if err != nil {
		t.Fatal(err)
	}
	hiddenShares, err := debugTruncateOutputShares(hiddenA, hiddenB, 10)
	if err != nil {
		t.Fatal(err)
	}
	activated, err := twopc.DebugCubicActivationPlain(sharesToUint64s(hiddenShares), 10)
	if err != nil {
		t.Fatal(err)
	}
	activationA := []uint64{33, 44}
	activationB := []uint64{activated[0] - activationA[0], activated[1] - activationA[1]}
	projectedA, err := twopc.PublicMatMulPlain(activationA, w2)
	if err != nil {
		t.Fatal(err)
	}
	projectedB, err := twopc.PublicMatMulPlain(activationB, w2)
	if err != nil {
		t.Fatal(err)
	}
	projectedShares, err := debugTruncateOutputShares(projectedA, projectedB, 10)
	if err != nil {
		t.Fatal(err)
	}
	projected := sharesToUint64s(projectedShares)
	final := []uint64{projected[0] + vector[0], projected[1] + vector[1]}
	decoded := twopc.DecodeFixedVector(final, 10)
	baseline, err := twopc.DebugPublicWeightMLPFloatPlain(floatVector, floatW1, floatW2)
	if err != nil {
		t.Fatal(err)
	}
	if maxErr := maxAbsError(decoded, baseline); maxErr > 1.0/64.0 {
		t.Fatalf("max debug MLP error = %f, want <= %f; decoded=%v baseline=%v", maxErr, 1.0/64.0, decoded, baseline)
	}
}

func TestParseDebugAttentionInputsDefaultShape(t *testing.T) {
	x, wq, wk, wv, floatX, floatWq, floatWk, floatWv, err := parseDebugAttentionInputs("", "", "", "", 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != 4 || len(x[0]) != 16 {
		t.Fatalf("x shape = %dx%d, want 4x16", len(x), len(x[0]))
	}
	if len(wq) != 16 || len(wq[0]) != 16 {
		t.Fatalf("wq shape = %dx%d, want 16x16", len(wq), len(wq[0]))
	}
	if len(wk) != 16 || len(wk[0]) != 16 {
		t.Fatalf("wk shape = %dx%d, want 16x16", len(wk), len(wk[0]))
	}
	if len(wv) != 16 || len(wv[0]) != 16 {
		t.Fatalf("wv shape = %dx%d, want 16x16", len(wv), len(wv[0]))
	}
	if len(floatX) != 4 || len(floatWq) != 16 || len(floatWk) != 16 || len(floatWv) != 16 {
		t.Fatalf("unexpected float defaults: x=%d wq=%d wk=%d wv=%d", len(floatX), len(floatWq), len(floatWk), len(floatWv))
	}
}

func TestParseDebugAttentionInputsCustomShape(t *testing.T) {
	x, wq, wk, wv, floatX, _, _, _, err := parseDebugAttentionInputs(
		"[[0.25,-0.5],[0.75,0.125]]",
		"[[1,0],[0,1]]",
		"[[1,0],[0,1]]",
		"[[0.5],[1.5]]",
		8,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != 2 || len(x[0]) != 2 || len(wq) != 2 || len(wq[0]) != 2 || len(wk) != 2 || len(wk[0]) != 2 || len(wv) != 2 || len(wv[0]) != 1 {
		t.Fatalf("unexpected custom shapes: x=%v wq=%v wk=%v wv=%v", x, wq, wk, wv)
	}
	if !reflect.DeepEqual(floatX, [][]float64{{0.25, -0.5}, {0.75, 0.125}}) {
		t.Fatalf("float x = %v", floatX)
	}
}

func TestParseDebugAttentionInputsRejectsBadShape(t *testing.T) {
	_, _, _, _, _, _, _, _, err := parseDebugAttentionInputs(
		"[[1,2]]",
		"[[1],[1]]",
		"[[1]]",
		"[[1],[1]]",
		8,
	)
	if err == nil {
		t.Fatal("parseDebugAttentionInputs accepted mismatched Wk shape")
	}
}

func TestParseDebugTransformerInputsDefaultShape(t *testing.T) {
	x, wq, wk, wv, mlpW1, mlpW2, floatX, _, _, _, _, _, rms1, rms2, err := parseDebugTransformerInputs("", "", "", "", "", "", "", "", 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != 4 || len(x[0]) != 16 {
		t.Fatalf("x shape = %dx%d, want 4x16", len(x), len(x[0]))
	}
	if len(wq) != 16 || len(wq[0]) != 16 || len(wk) != 16 || len(wk[0]) != 16 || len(wv) != 16 || len(wv[0]) != 16 {
		t.Fatalf("unexpected attention shapes: wq=%dx%d wk=%dx%d wv=%dx%d", len(wq), len(wq[0]), len(wk), len(wk[0]), len(wv), len(wv[0]))
	}
	if len(mlpW1) != 16 || len(mlpW1[0]) != 32 || len(mlpW2) != 32 || len(mlpW2[0]) != 16 {
		t.Fatalf("unexpected MLP shapes: w1=%dx%d w2=%dx%d", len(mlpW1), len(mlpW1[0]), len(mlpW2), len(mlpW2[0]))
	}
	if len(floatX) != 4 || len(rms1) != 16 || len(rms2) != 16 {
		t.Fatalf("unexpected float defaults: x=%d rms1=%d rms2=%d", len(floatX), len(rms1), len(rms2))
	}
}

func TestParseDebugTransformerInputsCustomShape(t *testing.T) {
	x, _, _, wv, mlpW1, mlpW2, floatX, _, _, _, _, _, rms1, rms2, err := parseDebugTransformerInputs(
		"[[0.25,-0.5],[0.75,0.125]]",
		"[[1,0],[0,1]]",
		"[[1,0],[0,1]]",
		"[[0.5,0],[0,1.5]]",
		"[[0.5,-1],[1.5,0.25]]",
		"[[0.5,-0.25],[0.75,0.5]]",
		"1,0.5",
		"[0.75,1.25]",
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != 2 || len(x[0]) != 2 || len(wv) != 2 || len(wv[0]) != 2 || len(mlpW1) != 2 || len(mlpW1[0]) != 2 || len(mlpW2) != 2 || len(mlpW2[0]) != 2 {
		t.Fatalf("unexpected custom shapes: x=%v wv=%v mlpW1=%v mlpW2=%v", x, wv, mlpW1, mlpW2)
	}
	if !reflect.DeepEqual(floatX, [][]float64{{0.25, -0.5}, {0.75, 0.125}}) {
		t.Fatalf("float x = %v", floatX)
	}
	if !reflect.DeepEqual(rms1, []float64{1, 0.5}) {
		t.Fatalf("rms1 = %v", rms1)
	}
	if !reflect.DeepEqual(rms2, []float64{0.75, 1.25}) {
		t.Fatalf("rms2 = %v", rms2)
	}
}

func TestParseDebugTransformerInputsRejectsBadResidualShape(t *testing.T) {
	_, _, _, _, _, _, _, _, _, _, _, _, _, _, err := parseDebugTransformerInputs(
		"[[1,2]]",
		"[[1],[1]]",
		"[[1],[1]]",
		"[[1],[1]]",
		"[[1],[1]]",
		"[[1],[1]]",
		"",
		"",
		8,
	)
	if err == nil {
		t.Fatal("parseDebugTransformerInputs accepted attention output width that cannot be added residually")
	}
}

func TestDebugRMSNormMatrixSharesRoundTrip(t *testing.T) {
	encoded, err := encodeFixedMatrix([][]float64{{3, 4}, {0, -2}}, 10)
	if err != nil {
		t.Fatal(err)
	}
	shareA := [][][]uint64{
		{{11, 22}, {33, 44}},
		{{encoded[0][0] - 11, encoded[0][1] - 22}, {encoded[1][0] - 33, encoded[1][1] - 44}},
	}
	gotShares, err := debugRMSNormMatrixShares(shareA, []float64{1, 0.5}, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	gotEncoded, err := reconstructMatrixShares(gotShares)
	if err != nil {
		t.Fatal(err)
	}
	got := []float64{
		twopc.DecodeFixed(gotEncoded[0][0], 10),
		twopc.DecodeFixed(gotEncoded[0][1], 10),
	}
	scale0 := 1 / math.Sqrt((9+16)/2.0)
	want := []float64{3 * scale0, 4 * scale0 * 0.5}
	if maxErr := maxAbsError(got, want); maxErr > 1.0/512.0 {
		t.Fatalf("max RMSNorm fixed-point error = %f, got=%v want=%v", maxErr, got, want)
	}
}

func TestParseDebugTokenGenerationInputsDefault(t *testing.T) {
	inputs, err := parseDebugTokenGenerationInputs(
		"red blue",
		"<bos>,red,blue,green,bright,.",
		4,
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		12,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inputs.PromptTokenIDs, []int{1, 2}) {
		t.Fatalf("prompt token ids = %v, want [1 2]", inputs.PromptTokenIDs)
	}
	if len(inputs.Vocab) != 6 || len(inputs.Embedding) != 6 || len(inputs.Embedding[0]) != 4 {
		t.Fatalf("unexpected vocab/embedding shape: vocab=%d embedding=%dx%d", len(inputs.Vocab), len(inputs.Embedding), len(inputs.Embedding[0]))
	}
	if len(inputs.LMHead) != 4 || len(inputs.LMHead[0]) != 6 {
		t.Fatalf("unexpected lm head shape: %dx%d", len(inputs.LMHead), len(inputs.LMHead[0]))
	}
	generated, _, err := twopc.DebugTinyTokenGenerateFloatPlain(
		inputs.PromptTokenIDs,
		4,
		inputs.FloatEmbedding,
		inputs.FloatWq,
		inputs.FloatWk,
		inputs.FloatWv,
		inputs.FloatMLPW1,
		inputs.FloatMLPW2,
		inputs.FloatLMHead,
		inputs.RMS1Weight,
		inputs.RMS2Weight,
		twopc.DebugRMSNormDefaultEpsilon,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 4 {
		t.Fatalf("generated length = %d, want 4", len(generated))
	}
}

func TestParseDebugTokenGenerationInputsRejectsUnknownPromptToken(t *testing.T) {
	_, err := parseDebugTokenGenerationInputs("red missing", "red,blue", 2, "", "", "", "", "", "", "", "", "", 12)
	if err == nil {
		t.Fatal("parseDebugTokenGenerationInputs accepted an unknown prompt token")
	}
}

func TestParseDebugTokenGenerationInputsRejectsBadStepCount(t *testing.T) {
	_, err := parseDebugTokenGenerationInputs("red", "red,blue", 9, "", "", "", "", "", "", "", "", "", 12)
	if err == nil {
		t.Fatal("parseDebugTokenGenerationInputs accepted generate-tokens > 8")
	}
}

func TestParseDebugSmallModelInputsDefault(t *testing.T) {
	inputs, err := parseDebugSmallModelInputs(
		"",
		"tiny-2layer",
		"red blue",
		"<bos>,red,blue,green,bright,.",
		2,
		twopc.DebugRMSNormDefaultEpsilon,
		12,
	)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.ModelName != "tiny-2layer" {
		t.Fatalf("model name = %q", inputs.ModelName)
	}
	if len(inputs.Layers) != 2 {
		t.Fatalf("layer count = %d, want 2", len(inputs.Layers))
	}
	if len(inputs.Embedding) != 6 || len(inputs.Embedding[0]) != 8 {
		t.Fatalf("embedding shape = %dx%d, want 6x8", len(inputs.Embedding), len(inputs.Embedding[0]))
	}
	floatLayers := make([]twopc.DebugTransformerLayerFloat, len(inputs.Layers))
	for i, layer := range inputs.Layers {
		floatLayers[i] = twopc.DebugTransformerLayerFloat{
			Wq:         layer.FloatWq,
			Wk:         layer.FloatWk,
			Wv:         layer.FloatWv,
			MLPW1:      layer.FloatMLPW1,
			MLPW2:      layer.FloatMLPW2,
			RMS1Weight: layer.RMS1Weight,
			RMS2Weight: layer.RMS2Weight,
		}
	}
	next, logits, err := twopc.DebugSmallModelSingleTokenFloatPlain(inputs.PromptTokenIDs, inputs.FloatEmbedding, inputs.FloatLMHead, floatLayers, inputs.RMSEpsilon)
	if err != nil {
		t.Fatal(err)
	}
	if len(logits) != len(inputs.Vocab) {
		t.Fatalf("logits length = %d, want vocab size %d", len(logits), len(inputs.Vocab))
	}
	if next != twopc.ArgmaxFloat64(logits) {
		t.Fatalf("next token = %d, want argmax %d", next, twopc.ArgmaxFloat64(logits))
	}
}

func TestParseDebugSmallModelInputsConfigFile(t *testing.T) {
	config := `{
		"model_name":"unit-small",
		"prompt":"red",
		"vocab":["red","blue"],
		"embedding":[[0.25,-0.5],[0.75,0.125]],
		"lm_head":[[1,-0.25],[-0.5,1]],
		"layers":[{
			"wq":[[1,0],[0,1]],
			"wk":[[1,0],[0,1]],
			"wv":[[1,0],[0,1]],
			"mlp_w1":[[0.5,-1],[1.5,0.25]],
			"mlp_w2":[[0.5,-0.25],[0.75,0.5]],
			"rms1_weight":[1,1],
			"rms2_weight":[1,1]
		}],
		"rms_epsilon":0.000001
	}`
	path := t.TempDir() + "/small-model.json"
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	inputs, err := parseDebugSmallModelInputs(path, "ignored", "blue", "blue,red", 2, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.ModelName != "unit-small" || len(inputs.Layers) != 1 {
		t.Fatalf("unexpected inputs: model=%q layers=%d", inputs.ModelName, len(inputs.Layers))
	}
	if !reflect.DeepEqual(inputs.PromptTokenIDs, []int{0}) {
		t.Fatalf("prompt token ids = %v, want [0]", inputs.PromptTokenIDs)
	}
}

func TestParseDebugSmallModelInputsRejectsBadLayerShape(t *testing.T) {
	config := `{
		"model_name":"bad-small",
		"prompt":"red",
		"vocab":["red","blue"],
		"embedding":[[0.25,-0.5],[0.75,0.125]],
		"lm_head":[[1,-0.25],[-0.5,1]],
		"layers":[{
			"wq":[[1],[0]],
			"wk":[[1,0],[0,1]],
			"wv":[[1,0],[0,1]],
			"mlp_w1":[[0.5,-1],[1.5,0.25]],
			"mlp_w2":[[0.5,-0.25],[0.75,0.5]],
			"rms1_weight":[1,1],
			"rms2_weight":[1,1]
		}],
		"rms_epsilon":0.000001
	}`
	path := t.TempDir() + "/bad-small-model.json"
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := parseDebugSmallModelInputs(path, "ignored", "red", "red,blue", 1, 0, 10)
	if err == nil {
		t.Fatal("parseDebugSmallModelInputs accepted bad residual layer shape")
	}
}
