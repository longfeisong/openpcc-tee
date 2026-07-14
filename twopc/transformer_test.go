package twopc

import (
	"math"
	"testing"
)

func TestDebugRMSNormFloatPlain(t *testing.T) {
	got, err := DebugRMSNormFloatPlain(
		[][]float64{{3, 4}, {0, -2}},
		[]float64{1, 0.5},
		0,
	)
	if err != nil {
		t.Fatal(err)
	}

	scale0 := 1 / math.Sqrt((9+16)/2.0)
	want00 := 3 * scale0
	want01 := 4 * scale0 * 0.5
	if math.Abs(got[0][0]-want00) > 1e-12 || math.Abs(got[0][1]-want01) > 1e-12 {
		t.Fatalf("first RMSNorm row = %v, want [%v %v]", got[0], want00, want01)
	}

	scale1 := 1 / math.Sqrt(4/2.0)
	if math.Abs(got[1][0]) > 1e-12 || math.Abs(got[1][1]-(-2*scale1*0.5)) > 1e-12 {
		t.Fatalf("second RMSNorm row = %v", got[1])
	}
}

func TestDebugTinyTransformerBlockFloatPlain(t *testing.T) {
	x := [][]float64{
		{0.25, -0.5},
		{0.75, 0.125},
	}
	identity := [][]float64{
		{1, 0},
		{0, 1},
	}
	got, err := DebugTinyTransformerBlockFloatPlain(
		x,
		identity,
		identity,
		identity,
		[][]float64{{0.5, -1}, {1.5, 0.25}},
		[][]float64{{0.5, -0.25}, {0.75, 0.5}},
		[]float64{1, 1},
		[]float64{1, 1},
		DebugRMSNormDefaultEpsilon,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0]) != 2 || len(got[1]) != 2 {
		t.Fatalf("output shape = %v, want 2x2", got)
	}
	for row := range got {
		for col, value := range got[row] {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				t.Fatalf("output[%d][%d] is not finite: %v", row, col, value)
			}
		}
	}
}

func TestDebugTinyTransformerBlockRejectsBadResidualShape(t *testing.T) {
	_, err := DebugTinyTransformerBlockFloatPlain(
		[][]float64{{1, 2}},
		[][]float64{{1}, {1}},
		[][]float64{{1}, {1}},
		[][]float64{{1}, {1}},
		[][]float64{{1}},
		[][]float64{{1}},
		[]float64{1, 1},
		[]float64{1, 1},
		DebugRMSNormDefaultEpsilon,
	)
	if err == nil {
		t.Fatal("DebugTinyTransformerBlockFloatPlain accepted mismatched attention residual shape")
	}
}

func TestDebugTinyTokenGenerateFloatPlain(t *testing.T) {
	embedding := [][]float64{
		{0.25, -0.5},
		{0.75, 0.125},
		{-0.25, 0.5},
	}
	identity := [][]float64{
		{1, 0},
		{0, 1},
	}
	lmHead := [][]float64{
		{1.25, -0.25, 0.5},
		{-0.5, 1, 0.25},
	}
	generated, logitsByStep, err := DebugTinyTokenGenerateFloatPlain(
		[]int{0, 1},
		3,
		embedding,
		identity,
		identity,
		identity,
		[][]float64{{0.5, -1}, {1.5, 0.25}},
		[][]float64{{0.5, -0.25}, {0.75, 0.5}},
		lmHead,
		[]float64{1, 1},
		[]float64{1, 1},
		DebugRMSNormDefaultEpsilon,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 3 || len(logitsByStep) != 3 {
		t.Fatalf("generated/logits lengths = %d/%d, want 3/3", len(generated), len(logitsByStep))
	}
	for step, logits := range logitsByStep {
		if len(logits) != 3 {
			t.Fatalf("step %d logits length = %d, want 3", step, len(logits))
		}
		if generated[step] != ArgmaxFloat64(logits) {
			t.Fatalf("step %d generated token = %d, want argmax %d", step, generated[step], ArgmaxFloat64(logits))
		}
	}
}

func TestDebugSmallModelSingleTokenFloatPlain(t *testing.T) {
	embedding := [][]float64{
		{0.25, -0.5},
		{0.75, 0.125},
		{-0.25, 0.5},
	}
	identity := [][]float64{
		{1, 0},
		{0, 1},
	}
	layer := DebugTransformerLayerFloat{
		Wq:         identity,
		Wk:         identity,
		Wv:         identity,
		MLPW1:      [][]float64{{0.5, -1}, {1.5, 0.25}},
		MLPW2:      [][]float64{{0.5, -0.25}, {0.75, 0.5}},
		RMS1Weight: []float64{1, 1},
		RMS2Weight: []float64{1, 1},
	}
	lmHead := [][]float64{
		{1.25, -0.25, 0.5},
		{-0.5, 1, 0.25},
	}

	next, logits, err := DebugSmallModelSingleTokenFloatPlain(
		[]int{0, 1},
		embedding,
		lmHead,
		[]DebugTransformerLayerFloat{layer, layer},
		DebugRMSNormDefaultEpsilon,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(logits) != 3 {
		t.Fatalf("logits length = %d, want 3", len(logits))
	}
	if next != ArgmaxFloat64(logits) {
		t.Fatalf("next token = %d, want argmax %d", next, ArgmaxFloat64(logits))
	}
}
