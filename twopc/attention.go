package twopc

import (
	"fmt"
	"math"
)

// DebugSoftmaxFloatPlain applies a numerically stable plaintext softmax to a
// flat row-major matrix. It is a debug helper for phase-5 toy attention, not a
// secure softmax protocol.
func DebugSoftmaxFloatPlain(scores []float64, rows, cols int) ([]float64, error) {
	if rows < 0 || cols < 0 {
		return nil, fmt.Errorf("softmax dimensions must be non-negative")
	}
	if cols == 0 {
		return nil, fmt.Errorf("softmax must have at least one column")
	}
	if len(scores) != rows*cols {
		return nil, fmt.Errorf("score length %d does not match shape %dx%d", len(scores), rows, cols)
	}

	out := make([]float64, len(scores))
	for row := 0; row < rows; row++ {
		base := row * cols
		maxScore := scores[base]
		for col := 1; col < cols; col++ {
			if scores[base+col] > maxScore {
				maxScore = scores[base+col]
			}
		}

		var sum float64
		for col := 0; col < cols; col++ {
			value := math.Exp(scores[base+col] - maxScore)
			out[base+col] = value
			sum += value
		}
		if sum == 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
			return nil, fmt.Errorf("softmax row %d produced invalid normalizer %v", row, sum)
		}
		for col := 0; col < cols; col++ {
			out[base+col] /= sum
		}
	}
	return out, nil
}

// DebugToyAttentionFloatPlain computes a plaintext single-head attention
// baseline:
//
//	Q = XWq, K = XWk, V = XWv
//	P = softmax(QK^T / sqrt(d))
//	O = PV
func DebugToyAttentionFloatPlain(x, wq, wk, wv [][]float64) ([][]float64, error) {
	if err := validateFloatMatrix("x", x); err != nil {
		return nil, err
	}
	seqLen := len(x)
	hidden := len(x[0])
	if err := validateProjectionWeights("wq", wq, hidden); err != nil {
		return nil, err
	}
	if err := validateProjectionWeights("wk", wk, hidden); err != nil {
		return nil, err
	}
	if err := validateProjectionWeights("wv", wv, hidden); err != nil {
		return nil, err
	}

	q, err := publicMatMulMatrixFloatPlain(x, wq)
	if err != nil {
		return nil, fmt.Errorf("q projection: %w", err)
	}
	k, err := publicMatMulMatrixFloatPlain(x, wk)
	if err != nil {
		return nil, fmt.Errorf("k projection: %w", err)
	}
	v, err := publicMatMulMatrixFloatPlain(x, wv)
	if err != nil {
		return nil, fmt.Errorf("v projection: %w", err)
	}
	if len(q[0]) != len(k[0]) {
		return nil, fmt.Errorf("q width %d does not match k width %d", len(q[0]), len(k[0]))
	}

	headDim := len(q[0])
	scale := math.Sqrt(float64(headDim))
	scores := make([]float64, seqLen*seqLen)
	for row := 0; row < seqLen; row++ {
		for col := 0; col < seqLen; col++ {
			var dot float64
			for inner := 0; inner < headDim; inner++ {
				dot += q[row][inner] * k[col][inner]
			}
			scores[row*seqLen+col] = dot / scale
		}
	}

	probs, err := DebugSoftmaxFloatPlain(scores, seqLen, seqLen)
	if err != nil {
		return nil, err
	}

	outWidth := len(v[0])
	out := make([][]float64, seqLen)
	for row := 0; row < seqLen; row++ {
		out[row] = make([]float64, outWidth)
		for col := 0; col < outWidth; col++ {
			for inner := 0; inner < seqLen; inner++ {
				out[row][col] += probs[row*seqLen+inner] * v[inner][col]
			}
		}
	}
	return out, nil
}

func publicMatMulMatrixFloatPlain(x, weights [][]float64) ([][]float64, error) {
	out := make([][]float64, len(x))
	for row := range x {
		projected, err := publicMatMulFloatPlain(x[row], weights)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", row, err)
		}
		out[row] = projected
	}
	return out, nil
}

func validateProjectionWeights(name string, weights [][]float64, inputWidth int) error {
	if err := validateFloatMatrix(name, weights); err != nil {
		return err
	}
	if len(weights) != inputWidth {
		return fmt.Errorf("%s rows %d do not match input width %d", name, len(weights), inputWidth)
	}
	return nil
}

func validateFloatMatrix(name string, matrix [][]float64) error {
	if len(matrix) == 0 {
		return fmt.Errorf("%s must not be empty", name)
	}
	width := len(matrix[0])
	if width == 0 {
		return fmt.Errorf("%s must have at least one column", name)
	}
	for row := range matrix {
		if len(matrix[row]) != width {
			return fmt.Errorf("%s row %d has length %d, want %d", name, row, len(matrix[row]), width)
		}
		for col, value := range matrix[row] {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return fmt.Errorf("%s[%d][%d] is not finite: %v", name, row, col, value)
			}
		}
	}
	return nil
}
