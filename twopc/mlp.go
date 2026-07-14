package twopc

import "fmt"

const (
	// DebugCubicActivationLinearCoeff and DebugCubicActivationCubicCoeff define
	// the first phase-3 debug activation: f(x) = a*x + b*x^3.
	DebugCubicActivationLinearCoeff = 0.5
	DebugCubicActivationCubicCoeff  = 0.125
)

// DebugCubicActivationPlain decodes fixed-point values, applies a low-order
// polynomial activation in plaintext, and encodes the result again. This is not
// a secure activation protocol; it exists to validate the phase-3 MLP pipeline
// before secret-secret multiplication is implemented.
func DebugCubicActivationPlain(values []uint64, scaleBits uint) ([]uint64, error) {
	decoded := DecodeFixedVector(values, scaleBits)
	activated := DebugCubicActivationFloatPlain(decoded)
	return EncodeFixedVector(activated, scaleBits)
}

// DebugCubicActivationFloatPlain is the plaintext float baseline for
// DebugCubicActivationPlain.
func DebugCubicActivationFloatPlain(values []float64) []float64 {
	out := make([]float64, len(values))
	for i, value := range values {
		out[i] = DebugCubicActivationLinearCoeff*value + DebugCubicActivationCubicCoeff*value*value*value
	}
	return out
}

// DebugPublicWeightMLPFloatPlain computes the plaintext baseline for the
// phase-3 public-weight MLP block:
//
//	x -> W1 -> debug cubic activation -> W2 -> residual add.
func DebugPublicWeightMLPFloatPlain(vector []float64, w1, w2 [][]float64) ([]float64, error) {
	hidden, err := publicMatMulFloatPlain(vector, w1)
	if err != nil {
		return nil, fmt.Errorf("w1: %w", err)
	}
	activated := DebugCubicActivationFloatPlain(hidden)
	projected, err := publicMatMulFloatPlain(activated, w2)
	if err != nil {
		return nil, fmt.Errorf("w2: %w", err)
	}
	if len(projected) != len(vector) {
		return nil, fmt.Errorf("projected length %d does not match residual length %d", len(projected), len(vector))
	}
	out := make([]float64, len(vector))
	for i := range out {
		out[i] = projected[i] + vector[i]
	}
	return out, nil
}

func publicMatMulFloatPlain(vector []float64, weights [][]float64) ([]float64, error) {
	if len(vector) != len(weights) {
		return nil, fmt.Errorf("vector length %d does not match weight rows %d", len(vector), len(weights))
	}
	if len(weights) == 0 {
		return []float64{}, nil
	}

	outLen := len(weights[0])
	if outLen == 0 {
		return nil, fmt.Errorf("weights must have at least one output column")
	}
	out := make([]float64, outLen)
	for i, value := range vector {
		if len(weights[i]) != outLen {
			return nil, fmt.Errorf("weight row %d has length %d, want %d", i, len(weights[i]), outLen)
		}
		for j, weight := range weights[i] {
			out[j] += value * weight
		}
	}
	return out, nil
}
