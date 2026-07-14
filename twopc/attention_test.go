package twopc

import (
	"math"
	"testing"
)

func TestDebugSoftmaxFloatPlain(t *testing.T) {
	got, err := DebugSoftmaxFloatPlain([]float64{1, 2, 3, -1, -1, -1}, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	for row := 0; row < 2; row++ {
		var sum float64
		for col := 0; col < 3; col++ {
			sum += got[row*3+col]
		}
		if math.Abs(sum-1) > 1e-12 {
			t.Fatalf("row %d sum = %.16f, want 1", row, sum)
		}
	}
	if math.Abs(got[3]-1.0/3.0) > 1e-12 || math.Abs(got[4]-1.0/3.0) > 1e-12 || math.Abs(got[5]-1.0/3.0) > 1e-12 {
		t.Fatalf("uniform row = %v, want thirds", got[3:])
	}
}

func TestDebugToyAttentionFloatPlain(t *testing.T) {
	x := [][]float64{
		{0.25, -0.5},
		{0.75, 0.125},
	}
	identity := [][]float64{
		{1, 0},
		{0, 1},
	}

	got, err := DebugToyAttentionFloatPlain(x, identity, identity, identity)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0]) != 2 || len(got[1]) != 2 {
		t.Fatalf("output shape = %v", got)
	}

	s00 := (0.25*0.25 + (-0.5)*(-0.5)) / math.Sqrt(2)
	s01 := (0.25*0.75 + (-0.5)*0.125) / math.Sqrt(2)
	denom := math.Exp(s00) + math.Exp(s01)
	p00 := math.Exp(s00) / denom
	p01 := math.Exp(s01) / denom
	want00 := p00*0.25 + p01*0.75
	want01 := p00*(-0.5) + p01*0.125
	if math.Abs(got[0][0]-want00) > 1e-12 || math.Abs(got[0][1]-want01) > 1e-12 {
		t.Fatalf("first output row = %v, want [%v %v]", got[0], want00, want01)
	}
}

func TestDebugToyAttentionRejectsBadShapes(t *testing.T) {
	_, err := DebugToyAttentionFloatPlain(
		[][]float64{{1, 2}},
		[][]float64{{1}},
		[][]float64{{1}, {1}},
		[][]float64{{1}, {1}},
	)
	if err == nil {
		t.Fatal("DebugToyAttentionFloatPlain accepted bad wq shape")
	}
}
