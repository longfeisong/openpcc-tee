package twopc

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
)

func TestRingShareLinearOps(t *testing.T) {
	x0 := Share(10)
	x1 := Share(^uint64(0))

	if got := Reconstruct(x0, x1); got != 9 {
		t.Fatalf("Reconstruct(10, -1 mod 2^64) = %d, want 9", got)
	}
	if got := Add(x0, x1); got != Share(9) {
		t.Fatalf("Add = %d, want 9", got)
	}
	if got := Sub(x0, Share(11)); got != Share(^uint64(0)) {
		t.Fatalf("Sub = %d, want 2^64-1", got)
	}
	if got := PublicScalarMul(Share(7), 6); got != Share(42) {
		t.Fatalf("PublicScalarMul = %d, want 42", got)
	}
}

func TestRingVectorOps(t *testing.T) {
	x := []Share{1, 2, 3}
	y := []Share{3, 2, 1}

	added, err := AddVector(x, y)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(added, []Share{4, 4, 4}) {
		t.Fatalf("AddVector = %v, want [4 4 4]", added)
	}

	subbed, err := SubVector(x, y)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(subbed, []Share{Share(^uint64(1)), 0, 2}) {
		t.Fatalf("SubVector = %v, want [2^64-2 0 2]", subbed)
	}

	scaled := PublicScalarMulVector(x, 5)
	if !reflect.DeepEqual(scaled, []Share{5, 10, 15}) {
		t.Fatalf("PublicScalarMulVector = %v, want [5 10 15]", scaled)
	}

	reconstructed, err := ReconstructVector(x, y)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reconstructed, []uint64{4, 4, 4}) {
		t.Fatalf("ReconstructVector = %v, want [4 4 4]", reconstructed)
	}
}

func TestRingOverflowBehavior(t *testing.T) {
	if got := Add(Share(^uint64(0)), Share(1)); got != 0 {
		t.Fatalf("Add overflow = %d, want 0", got)
	}
	if got := PublicScalarMul(Share(1<<63), 2); got != 0 {
		t.Fatalf("PublicScalarMul overflow = %d, want 0", got)
	}
	if got := Reconstruct(Share(^uint64(0)), Share(2)); got != 1 {
		t.Fatalf("Reconstruct overflow = %d, want 1", got)
	}
}

func TestPublicMatMulShareLinearity(t *testing.T) {
	weights := [][]uint64{
		{2, 3, 5},
		{7, 11, 13},
	}
	xPlain := []uint64{17, 19}
	x0 := []Share{4, 30}
	x1 := []Share{Share(xPlain[0] - 4), Share(xPlain[1] - 30)}

	y0, err := PublicMatMul(x0, weights)
	if err != nil {
		t.Fatal(err)
	}
	y1, err := PublicMatMul(x1, weights)
	if err != nil {
		t.Fatal(err)
	}
	yPlain, err := PublicMatMulPlain(xPlain, weights)
	if err != nil {
		t.Fatal(err)
	}

	got := make([]uint64, len(yPlain))
	for i := range got {
		got[i] = Reconstruct(y0[i], y1[i])
	}
	if !reflect.DeepEqual(got, yPlain) {
		t.Fatalf("reconstructed public matmul = %v, want %v", got, yPlain)
	}
}

func TestPublicMatMulRandomShareLinearity(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for trial := 0; trial < 100; trial++ {
		in := 1 + rng.Intn(8)
		out := 1 + rng.Intn(8)

		xPlain := make([]uint64, in)
		x0 := make([]Share, in)
		x1 := make([]Share, in)
		weights := make([][]uint64, in)
		for i := 0; i < in; i++ {
			xPlain[i] = rng.Uint64()
			share0 := rng.Uint64()
			x0[i] = Share(share0)
			x1[i] = Share(xPlain[i] - share0)
			weights[i] = make([]uint64, out)
			for j := 0; j < out; j++ {
				weights[i][j] = rng.Uint64()
			}
		}

		y0, err := PublicMatMul(x0, weights)
		if err != nil {
			t.Fatal(err)
		}
		y1, err := PublicMatMul(x1, weights)
		if err != nil {
			t.Fatal(err)
		}
		yPlain, err := PublicMatMulPlain(xPlain, weights)
		if err != nil {
			t.Fatal(err)
		}

		got := make([]uint64, len(yPlain))
		for i := range got {
			got[i] = Reconstruct(y0[i], y1[i])
		}
		if !reflect.DeepEqual(got, yPlain) {
			t.Fatalf("trial %d reconstructed public matmul = %v, want %v", trial, got, yPlain)
		}
	}
}

func TestPublicMatMulRejectsBadShapes(t *testing.T) {
	if _, err := PublicMatMul([]Share{1, 2}, [][]uint64{{1}}); err == nil {
		t.Fatal("PublicMatMul accepted mismatched input length")
	}
	if _, err := PublicMatMul([]Share{1, 2}, [][]uint64{{1}, {1, 2}}); err == nil {
		t.Fatal("PublicMatMul accepted ragged weights")
	}
}

func TestFixedPointEncodeDecode(t *testing.T) {
	values := []float64{0, 1.25, -2.5, 3.0 / 16.0}
	encoded, err := EncodeFixedVector(values, 8)
	if err != nil {
		t.Fatal(err)
	}
	decoded := DecodeFixedVector(encoded, 8)
	for i := range values {
		if math.Abs(decoded[i]-values[i]) > 1.0/256.0 {
			t.Fatalf("decoded[%d] = %f, want near %f", i, decoded[i], values[i])
		}
	}

	negative, err := EncodeFixed(-1.5, 8)
	if err != nil {
		t.Fatal(err)
	}
	if got := int64(negative); got != -384 {
		t.Fatalf("encoded -1.5 = %d, want -384 as int64", got)
	}
	if got := DecodeFixed(negative, 8); math.Abs(got+1.5) > 1.0/256.0 {
		t.Fatalf("decoded negative = %f, want -1.5", got)
	}
}

func TestFixedPointRejectsInvalidInputs(t *testing.T) {
	if _, err := EncodeFixed(math.NaN(), 8); err == nil {
		t.Fatal("EncodeFixed accepted NaN")
	}
	if _, err := EncodeFixed(math.Inf(1), 8); err == nil {
		t.Fatal("EncodeFixed accepted Inf")
	}
	if _, err := EncodeFixed(1, 63); err == nil {
		t.Fatal("EncodeFixed accepted scale >= 63")
	}
	if _, err := EncodeFixed(math.Ldexp(1, 62), 8); err == nil {
		t.Fatal("EncodeFixed accepted overflowing value")
	}
}

func TestDebugTruncate(t *testing.T) {
	encoded, err := EncodeFixed(3.75, 8)
	if err != nil {
		t.Fatal(err)
	}
	x0 := Share(123)
	x1 := Share(encoded - 123)
	truncated := DebugTruncate(x0, x1, 8)
	if int64(truncated) != 3 {
		t.Fatalf("DebugTruncate(3.75, 8) = %d, want 3", int64(truncated))
	}

	negative, err := EncodeFixed(-3.75, 8)
	if err != nil {
		t.Fatal(err)
	}
	y0, y1 := DebugTruncateToShares(Share(77), Share(negative-77), 8)
	if got := int64(Reconstruct(y0, y1)); got != -4 {
		t.Fatalf("DebugTruncateToShares(-3.75, 8) reconstructs %d, want -4", got)
	}
}
