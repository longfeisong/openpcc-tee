package twopc

import "fmt"

// BeaverTripleShare is one party's additive share of a Beaver triple
// (a, b, c) where c = a*b in Z/2^64Z.
type BeaverTripleShare struct {
	A Share
	B Share
	C Share
}

// BeaverMaskShare computes this party's shares of the values opened in the
// online Beaver multiplication protocol:
//
//	d = x - a
//	e = y - b
//
// The reconstructed d and e are safe to open when a and b are fresh masks.
func BeaverMaskShare(xShare, yShare Share, triple BeaverTripleShare) (Share, Share) {
	return Sub(xShare, triple.A), Sub(yShare, triple.B)
}

// BeaverMulShare computes one party's output share for z=x*y after d and e
// have been opened. Exactly one party must add the public d*e term.
func BeaverMulShare(openedD, openedE Share, triple BeaverTripleShare, addPublicTerm bool) Share {
	out := triple.C
	out = Add(out, Share(uint64(openedD)*uint64(triple.B)))
	out = Add(out, Share(uint64(openedE)*uint64(triple.A)))
	if addPublicTerm {
		out = Add(out, Share(uint64(openedD)*uint64(openedE)))
	}
	return out
}

// BeaverMaskVectorShare applies BeaverMaskShare element-wise.
func BeaverMaskVectorShare(xShare, yShare []Share, triples []BeaverTripleShare) ([]Share, []Share, error) {
	if len(xShare) != len(yShare) {
		return nil, nil, fmt.Errorf("x and y share lengths differ: %d vs %d", len(xShare), len(yShare))
	}
	if len(xShare) != len(triples) {
		return nil, nil, fmt.Errorf("input length %d does not match triple count %d", len(xShare), len(triples))
	}

	d := make([]Share, len(xShare))
	e := make([]Share, len(xShare))
	for i := range xShare {
		d[i], e[i] = BeaverMaskShare(xShare[i], yShare[i], triples[i])
	}
	return d, e, nil
}

// BeaverMulVectorShare applies BeaverMulShare element-wise.
func BeaverMulVectorShare(openedD, openedE []Share, triples []BeaverTripleShare, addPublicTerm bool) ([]Share, error) {
	if len(openedD) != len(openedE) {
		return nil, fmt.Errorf("opened d and e lengths differ: %d vs %d", len(openedD), len(openedE))
	}
	if len(openedD) != len(triples) {
		return nil, fmt.Errorf("opened length %d does not match triple count %d", len(openedD), len(triples))
	}

	out := make([]Share, len(openedD))
	for i := range openedD {
		out[i] = BeaverMulShare(openedD[i], openedE[i], triples[i], addPublicTerm)
	}
	return out, nil
}

// BeaverMatMulShare computes one party's share of X*Y using one Beaver
// multiplication per scalar product. x has shape [xRows][inner], y has shape
// [inner][yCols], and triples/openedD/openedE are flattened in
// row-major output order: ((row*yCols + col)*inner + k).
func BeaverMatMulShare(xRows, inner, yCols int, openedD, openedE []Share, triples []BeaverTripleShare, addPublicTerm bool) ([]Share, error) {
	if xRows < 0 || inner < 0 || yCols < 0 {
		return nil, fmt.Errorf("matrix dimensions must be non-negative")
	}
	mulCount := xRows * inner * yCols
	if len(openedD) != mulCount {
		return nil, fmt.Errorf("opened d length %d does not match scalar multiplication count %d", len(openedD), mulCount)
	}
	if len(openedE) != mulCount {
		return nil, fmt.Errorf("opened e length %d does not match scalar multiplication count %d", len(openedE), mulCount)
	}
	if len(triples) != mulCount {
		return nil, fmt.Errorf("triple count %d does not match scalar multiplication count %d", len(triples), mulCount)
	}

	out := make([]Share, xRows*yCols)
	for row := 0; row < xRows; row++ {
		for col := 0; col < yCols; col++ {
			var sum Share
			for k := 0; k < inner; k++ {
				idx := ((row*yCols)+col)*inner + k
				sum = Add(sum, BeaverMulShare(openedD[idx], openedE[idx], triples[idx], addPublicTerm))
			}
			out[row*yCols+col] = sum
		}
	}
	return out, nil
}

// PublicMatMulFromFlatPlain is a plaintext Z/2^64Z baseline for flat matrices.
func PublicMatMulFromFlatPlain(x []uint64, xRows, inner int, y []uint64, yCols int) ([]uint64, error) {
	if xRows < 0 || inner < 0 || yCols < 0 {
		return nil, fmt.Errorf("matrix dimensions must be non-negative")
	}
	if len(x) != xRows*inner {
		return nil, fmt.Errorf("x length %d does not match shape %dx%d", len(x), xRows, inner)
	}
	if len(y) != inner*yCols {
		return nil, fmt.Errorf("y length %d does not match shape %dx%d", len(y), inner, yCols)
	}

	out := make([]uint64, xRows*yCols)
	for row := 0; row < xRows; row++ {
		for col := 0; col < yCols; col++ {
			var sum uint64
			for k := 0; k < inner; k++ {
				sum += x[row*inner+k] * y[k*yCols+col]
			}
			out[row*yCols+col] = sum
		}
	}
	return out, nil
}
