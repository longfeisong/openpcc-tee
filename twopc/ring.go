package twopc

import "fmt"

// Share is one additive share in the ring Z/2^64Z.
type Share uint64

// Add returns x + y in Z/2^64Z.
func Add(x, y Share) Share {
	return x + y
}

// Sub returns x - y in Z/2^64Z.
func Sub(x, y Share) Share {
	return x - y
}

// PublicScalarMul returns x * scalar in Z/2^64Z.
func PublicScalarMul(x Share, scalar uint64) Share {
	return x * Share(scalar)
}

// Reconstruct adds two shares to recover the represented ring element.
func Reconstruct(x0, x1 Share) uint64 {
	return uint64(x0 + x1)
}

// AddVector adds two same-shaped share vectors in Z/2^64Z.
func AddVector(x, y []Share) ([]Share, error) {
	if len(x) != len(y) {
		return nil, fmt.Errorf("vector lengths differ: %d vs %d", len(x), len(y))
	}
	out := make([]Share, len(x))
	for i := range x {
		out[i] = Add(x[i], y[i])
	}
	return out, nil
}

// SubVector subtracts two same-shaped share vectors in Z/2^64Z.
func SubVector(x, y []Share) ([]Share, error) {
	if len(x) != len(y) {
		return nil, fmt.Errorf("vector lengths differ: %d vs %d", len(x), len(y))
	}
	out := make([]Share, len(x))
	for i := range x {
		out[i] = Sub(x[i], y[i])
	}
	return out, nil
}

// PublicScalarMulVector multiplies every vector element by a public scalar.
func PublicScalarMulVector(x []Share, scalar uint64) []Share {
	out := make([]Share, len(x))
	for i := range x {
		out[i] = PublicScalarMul(x[i], scalar)
	}
	return out
}

// ReconstructVector reconstructs a vector from two same-shaped share vectors.
func ReconstructVector(x0, x1 []Share) ([]uint64, error) {
	if len(x0) != len(x1) {
		return nil, fmt.Errorf("vector lengths differ: %d vs %d", len(x0), len(x1))
	}
	out := make([]uint64, len(x0))
	for i := range x0 {
		out[i] = Reconstruct(x0[i], x1[i])
	}
	return out, nil
}

// PublicMatMul multiplies a secret-shared row vector by a public matrix.
//
// x has shape [in]. weights has shape [in][out]. The returned vector has
// shape [out] and remains a share because all operations are linear.
func PublicMatMul(x []Share, weights [][]uint64) ([]Share, error) {
	if len(x) != len(weights) {
		return nil, fmt.Errorf("input length %d does not match weight rows %d", len(x), len(weights))
	}
	if len(weights) == 0 {
		return []Share{}, nil
	}

	outLen := len(weights[0])
	for row := range weights {
		if len(weights[row]) != outLen {
			return nil, fmt.Errorf("weight row %d has length %d, want %d", row, len(weights[row]), outLen)
		}
	}

	out := make([]Share, outLen)
	for i, share := range x {
		for j, weight := range weights[i] {
			out[j] += share * Share(weight)
		}
	}
	return out, nil
}

// PublicMatMulPlain is the plaintext baseline for PublicMatMul.
func PublicMatMulPlain(x []uint64, weights [][]uint64) ([]uint64, error) {
	shares := make([]Share, len(x))
	for i, value := range x {
		shares[i] = Share(value)
	}
	out, err := PublicMatMul(shares, weights)
	if err != nil {
		return nil, err
	}

	plain := make([]uint64, len(out))
	for i, value := range out {
		plain[i] = uint64(value)
	}
	return plain, nil
}
