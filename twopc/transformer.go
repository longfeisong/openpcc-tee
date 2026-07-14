package twopc

import (
	"fmt"
	"math"
)

const DebugRMSNormDefaultEpsilon = 1e-6

type DebugTransformerLayerFloat struct {
	Wq         [][]float64
	Wk         [][]float64
	Wv         [][]float64
	MLPW1      [][]float64
	MLPW2      [][]float64
	RMS1Weight []float64
	RMS2Weight []float64
}

// DebugRMSNormFloatPlain applies plaintext RMSNorm row-by-row. This is a
// phase-6 debug helper, not a secure inverse-square-root protocol.
func DebugRMSNormFloatPlain(x [][]float64, weight []float64, epsilon float64) ([][]float64, error) {
	if err := validateFloatMatrix("rmsnorm input", x); err != nil {
		return nil, err
	}
	if epsilon < 0 || math.IsNaN(epsilon) || math.IsInf(epsilon, 0) {
		return nil, fmt.Errorf("rmsnorm epsilon must be finite and non-negative, got %v", epsilon)
	}
	hidden := len(x[0])
	if len(weight) != hidden {
		return nil, fmt.Errorf("rmsnorm weight length %d does not match hidden width %d", len(weight), hidden)
	}
	for i, value := range weight {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("rmsnorm weight[%d] is not finite: %v", i, value)
		}
	}

	out := make([][]float64, len(x))
	for row := range x {
		var meanSquare float64
		for _, value := range x[row] {
			meanSquare += value * value
		}
		meanSquare /= float64(hidden)
		scale := 1 / math.Sqrt(meanSquare+epsilon)
		out[row] = make([]float64, hidden)
		for col := 0; col < hidden; col++ {
			out[row][col] = x[row][col] * scale * weight[col]
		}
	}
	return out, nil
}

// DebugTinyTransformerBlockFloatPlain computes the plaintext baseline for the
// phase-6 one-layer transformer block:
//
//	x -> RMSNorm -> attention -> residual -> RMSNorm -> MLP -> residual.
func DebugTinyTransformerBlockFloatPlain(x, wq, wk, wv, mlpW1, mlpW2 [][]float64, rms1Weight, rms2Weight []float64, epsilon float64) ([][]float64, error) {
	norm1, err := DebugRMSNormFloatPlain(x, rms1Weight, epsilon)
	if err != nil {
		return nil, fmt.Errorf("norm1: %w", err)
	}
	attention, err := DebugToyAttentionFloatPlain(norm1, wq, wk, wv)
	if err != nil {
		return nil, fmt.Errorf("attention: %w", err)
	}
	residual1, err := addFloatMatrices(x, attention)
	if err != nil {
		return nil, fmt.Errorf("attention residual: %w", err)
	}

	norm2, err := DebugRMSNormFloatPlain(residual1, rms2Weight, epsilon)
	if err != nil {
		return nil, fmt.Errorf("norm2: %w", err)
	}
	mlpOut := make([][]float64, len(norm2))
	for row := range norm2 {
		hidden, err := publicMatMulFloatPlain(norm2[row], mlpW1)
		if err != nil {
			return nil, fmt.Errorf("mlp w1 row %d: %w", row, err)
		}
		activated := DebugCubicActivationFloatPlain(hidden)
		projected, err := publicMatMulFloatPlain(activated, mlpW2)
		if err != nil {
			return nil, fmt.Errorf("mlp w2 row %d: %w", row, err)
		}
		mlpOut[row] = projected
	}
	out, err := addFloatMatrices(residual1, mlpOut)
	if err != nil {
		return nil, fmt.Errorf("mlp residual: %w", err)
	}
	return out, nil
}

func DebugMultiLayerTransformerFloatPlain(x [][]float64, layers []DebugTransformerLayerFloat, epsilon float64) ([][]float64, error) {
	if len(layers) == 0 {
		return nil, fmt.Errorf("transformer layer list must not be empty")
	}
	hidden := x
	for i, layer := range layers {
		next, err := DebugTinyTransformerBlockFloatPlain(hidden, layer.Wq, layer.Wk, layer.Wv, layer.MLPW1, layer.MLPW2, layer.RMS1Weight, layer.RMS2Weight, epsilon)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		hidden = next
	}
	return hidden, nil
}

func DebugSmallModelLogitsFloatPlain(tokenIDs []int, embedding, lmHead [][]float64, layers []DebugTransformerLayerFloat, epsilon float64) ([]float64, error) {
	x, err := DebugTokenEmbeddingFloatPlain(tokenIDs, embedding)
	if err != nil {
		return nil, err
	}
	hidden, err := DebugMultiLayerTransformerFloatPlain(x, layers, epsilon)
	if err != nil {
		return nil, err
	}
	last := hidden[len(hidden)-1]
	logits, err := publicMatMulFloatPlain(last, lmHead)
	if err != nil {
		return nil, fmt.Errorf("lm head: %w", err)
	}
	return logits, nil
}

func DebugSmallModelSingleTokenFloatPlain(tokenIDs []int, embedding, lmHead [][]float64, layers []DebugTransformerLayerFloat, epsilon float64) (int, []float64, error) {
	logits, err := DebugSmallModelLogitsFloatPlain(tokenIDs, embedding, lmHead, layers, epsilon)
	if err != nil {
		return -1, nil, err
	}
	return ArgmaxFloat64(logits), logits, nil
}

// DebugTinyTokenLogitsFloatPlain computes one plaintext tiny language-model
// forward pass for the phase-7 token-generation baseline.
func DebugTinyTokenLogitsFloatPlain(tokenIDs []int, embedding, wq, wk, wv, mlpW1, mlpW2, lmHead [][]float64, rms1Weight, rms2Weight []float64, epsilon float64) ([]float64, error) {
	x, err := DebugTokenEmbeddingFloatPlain(tokenIDs, embedding)
	if err != nil {
		return nil, err
	}
	hidden, err := DebugTinyTransformerBlockFloatPlain(x, wq, wk, wv, mlpW1, mlpW2, rms1Weight, rms2Weight, epsilon)
	if err != nil {
		return nil, err
	}
	last := hidden[len(hidden)-1]
	logits, err := publicMatMulFloatPlain(last, lmHead)
	if err != nil {
		return nil, fmt.Errorf("lm head: %w", err)
	}
	return logits, nil
}

// DebugTinyTokenGenerateFloatPlain repeatedly runs the phase-7 plaintext tiny
// model baseline and applies greedy argmax in plaintext.
func DebugTinyTokenGenerateFloatPlain(promptTokenIDs []int, steps int, embedding, wq, wk, wv, mlpW1, mlpW2, lmHead [][]float64, rms1Weight, rms2Weight []float64, epsilon float64) ([]int, [][]float64, error) {
	if steps < 0 {
		return nil, nil, fmt.Errorf("generation steps must be non-negative, got %d", steps)
	}
	sequence := append([]int(nil), promptTokenIDs...)
	generated := make([]int, 0, steps)
	logitsByStep := make([][]float64, 0, steps)
	for step := 0; step < steps; step++ {
		logits, err := DebugTinyTokenLogitsFloatPlain(sequence, embedding, wq, wk, wv, mlpW1, mlpW2, lmHead, rms1Weight, rms2Weight, epsilon)
		if err != nil {
			return nil, nil, fmt.Errorf("step %d: %w", step, err)
		}
		next := ArgmaxFloat64(logits)
		sequence = append(sequence, next)
		generated = append(generated, next)
		logitsByStep = append(logitsByStep, logits)
	}
	return generated, logitsByStep, nil
}

// DebugTokenEmbeddingFloatPlain maps token ids to public embedding rows.
func DebugTokenEmbeddingFloatPlain(tokenIDs []int, embedding [][]float64) ([][]float64, error) {
	if len(tokenIDs) == 0 {
		return nil, fmt.Errorf("token id sequence must not be empty")
	}
	if err := validateFloatMatrix("embedding", embedding); err != nil {
		return nil, err
	}
	out := make([][]float64, len(tokenIDs))
	for i, tokenID := range tokenIDs {
		if tokenID < 0 || tokenID >= len(embedding) {
			return nil, fmt.Errorf("token id %d at position %d is outside vocabulary size %d", tokenID, i, len(embedding))
		}
		out[i] = append([]float64(nil), embedding[tokenID]...)
	}
	return out, nil
}

// ArgmaxFloat64 returns the first index with the largest value.
func ArgmaxFloat64(values []float64) int {
	if len(values) == 0 {
		return -1
	}
	best := 0
	for i := 1; i < len(values); i++ {
		if values[i] > values[best] {
			best = i
		}
	}
	return best
}

func addFloatMatrices(a, b [][]float64) ([][]float64, error) {
	if err := validateFloatMatrix("left matrix", a); err != nil {
		return nil, err
	}
	if err := validateFloatMatrix("right matrix", b); err != nil {
		return nil, err
	}
	if len(a) != len(b) || len(a[0]) != len(b[0]) {
		return nil, fmt.Errorf("matrix shapes differ: %dx%d vs %dx%d", len(a), len(a[0]), len(b), len(b[0]))
	}
	out := make([][]float64, len(a))
	for row := range a {
		out[row] = make([]float64, len(a[row]))
		for col := range a[row] {
			out[row][col] = a[row][col] + b[row][col]
		}
	}
	return out, nil
}
