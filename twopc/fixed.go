package twopc

import (
	"fmt"
	"math"
)

const (
	maxExclusiveInt64Float = 9223372036854775808.0
	minInclusiveInt64Float = -9223372036854775808.0
)

// EncodeFixed converts a float into a signed fixed-point ring element.
//
// The returned uint64 is the two's-complement representation of the scaled
// int64, so negative values can be secret-shared in Z/2^64Z.
func EncodeFixed(value float64, scaleBits uint) (uint64, error) {
	if scaleBits >= 63 {
		return 0, fmt.Errorf("scale bits must be less than 63, got %d", scaleBits)
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("cannot encode non-finite value %v", value)
	}

	scale := math.Ldexp(1, int(scaleBits))
	scaled := math.Round(value * scale)
	if scaled < minInclusiveInt64Float || scaled >= maxExclusiveInt64Float {
		return 0, fmt.Errorf("fixed-point value %v overflows int64 at scale 2^%d", value, scaleBits)
	}

	return uint64(int64(scaled)), nil
}

// DecodeFixed converts a two's-complement fixed-point ring element to float64.
func DecodeFixed(encoded uint64, scaleBits uint) float64 {
	scale := math.Ldexp(1, int(scaleBits))
	return float64(int64(encoded)) / scale
}

// EncodeFixedVector encodes a float vector with EncodeFixed.
func EncodeFixedVector(values []float64, scaleBits uint) ([]uint64, error) {
	out := make([]uint64, len(values))
	for i, value := range values {
		encoded, err := EncodeFixed(value, scaleBits)
		if err != nil {
			return nil, fmt.Errorf("encode fixed vector index %d: %w", i, err)
		}
		out[i] = encoded
	}
	return out, nil
}

// DecodeFixedVector decodes a fixed-point vector with DecodeFixed.
func DecodeFixedVector(values []uint64, scaleBits uint) []float64 {
	out := make([]float64, len(values))
	for i, value := range values {
		out[i] = DecodeFixed(value, scaleBits)
	}
	return out
}

// DebugTruncate reconstructs two shares and arithmetically shifts the signed
// plaintext right by shiftBits. It is intentionally insecure and exists only
// to keep early fixed-point experiments moving before secure truncation exists.
func DebugTruncate(x0, x1 Share, shiftBits uint) Share {
	if shiftBits >= 64 {
		if int64(Reconstruct(x0, x1)) < 0 {
			return Share(^uint64(0))
		}
		return 0
	}
	reconstructed := int64(Reconstruct(x0, x1))
	return Share(uint64(reconstructed >> shiftBits))
}

// DebugTruncateToShares returns a degenerate share pair for DebugTruncate.
// This leaks the truncated plaintext to the party that receives the second
// share and must not be used as a secure protocol.
func DebugTruncateToShares(x0, x1 Share, shiftBits uint) (Share, Share) {
	return 0, DebugTruncate(x0, x1, shiftBits)
}

// DebugTruncateVector applies DebugTruncate element-wise.
func DebugTruncateVector(x0, x1 []Share, shiftBits uint) ([]Share, error) {
	if len(x0) != len(x1) {
		return nil, fmt.Errorf("vector lengths differ: %d vs %d", len(x0), len(x1))
	}
	out := make([]Share, len(x0))
	for i := range x0 {
		out[i] = DebugTruncate(x0[i], x1[i], shiftBits)
	}
	return out, nil
}
