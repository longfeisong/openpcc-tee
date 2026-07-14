package twopc

import (
	"math"
	"testing"
)

func TestDebugCubicActivationPlain(t *testing.T) {
	encoded, err := EncodeFixedVector([]float64{-1, 0.5, 2}, 10)
	if err != nil {
		t.Fatal(err)
	}

	activated, err := DebugCubicActivationPlain(encoded, 10)
	if err != nil {
		t.Fatal(err)
	}
	decoded := DecodeFixedVector(activated, 10)
	want := DebugCubicActivationFloatPlain([]float64{-1, 0.5, 2})

	for i := range want {
		if math.Abs(decoded[i]-want[i]) > 1.0/512.0 {
			t.Fatalf("decoded activation[%d] = %f, want near %f", i, decoded[i], want[i])
		}
	}
}

func TestDebugPublicWeightMLPFloatPlain(t *testing.T) {
	got, err := DebugPublicWeightMLPFloatPlain(
		[]float64{0.5, -1},
		[][]float64{{1, -0.5}, {0.25, 0.75}},
		[][]float64{{0.5, -1}, {1.5, 0.25}},
	)
	if err != nil {
		t.Fatal(err)
	}

	hidden0 := 0.5*1 + -1*0.25
	hidden1 := 0.5*-0.5 + -1*0.75
	act0 := DebugCubicActivationLinearCoeff*hidden0 + DebugCubicActivationCubicCoeff*hidden0*hidden0*hidden0
	act1 := DebugCubicActivationLinearCoeff*hidden1 + DebugCubicActivationCubicCoeff*hidden1*hidden1*hidden1
	want := []float64{
		act0*0.5 + act1*1.5 + 0.5,
		act0*-1 + act1*0.25 - 1,
	}

	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-12 {
			t.Fatalf("mlp[%d] = %f, want %f", i, got[i], want[i])
		}
	}
}

func TestDebugPublicWeightMLPRejectsBadResidualShape(t *testing.T) {
	_, err := DebugPublicWeightMLPFloatPlain(
		[]float64{1, 2},
		[][]float64{{1}, {1}},
		[][]float64{{1, 2, 3}},
	)
	if err == nil {
		t.Fatal("DebugPublicWeightMLPFloatPlain accepted mismatched residual shape")
	}
}
