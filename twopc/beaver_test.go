package twopc

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestBeaverMulShare(t *testing.T) {
	x := Share(17)
	y := Share(19)
	x0 := Share(4)
	x1 := x - x0
	y0 := Share(33)
	y1 := y - y0

	a := Share(11)
	b := Share(7)
	c := a * b
	a0 := Share(3)
	a1 := a - a0
	b0 := Share(5)
	b1 := b - b0
	c0 := Share(101)
	c1 := c - c0

	d0, e0 := BeaverMaskShare(x0, y0, BeaverTripleShare{A: a0, B: b0, C: c0})
	d1, e1 := BeaverMaskShare(x1, y1, BeaverTripleShare{A: a1, B: b1, C: c1})
	openedD := d0 + d1
	openedE := e0 + e1

	z0 := BeaverMulShare(openedD, openedE, BeaverTripleShare{A: a0, B: b0, C: c0}, true)
	z1 := BeaverMulShare(openedD, openedE, BeaverTripleShare{A: a1, B: b1, C: c1}, false)
	if got, want := Reconstruct(z0, z1), uint64(x*y); got != want {
		t.Fatalf("reconstructed beaver product = %d, want %d", got, want)
	}
}

func TestBeaverMulVectorShareRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	for trial := 0; trial < 100; trial++ {
		n := 1 + rng.Intn(16)
		x0 := make([]Share, n)
		x1 := make([]Share, n)
		y0 := make([]Share, n)
		y1 := make([]Share, n)
		t0 := make([]BeaverTripleShare, n)
		t1 := make([]BeaverTripleShare, n)
		want := make([]uint64, n)

		for i := 0; i < n; i++ {
			x := rng.Uint64()
			y := rng.Uint64()
			xShare0 := rng.Uint64()
			yShare0 := rng.Uint64()
			x0[i] = Share(xShare0)
			x1[i] = Share(x - xShare0)
			y0[i] = Share(yShare0)
			y1[i] = Share(y - yShare0)
			want[i] = x * y

			a := rng.Uint64()
			b := rng.Uint64()
			c := a * b
			aShare0 := rng.Uint64()
			bShare0 := rng.Uint64()
			cShare0 := rng.Uint64()
			t0[i] = BeaverTripleShare{A: Share(aShare0), B: Share(bShare0), C: Share(cShare0)}
			t1[i] = BeaverTripleShare{A: Share(a - aShare0), B: Share(b - bShare0), C: Share(c - cShare0)}
		}

		d0, e0, err := BeaverMaskVectorShare(x0, y0, t0)
		if err != nil {
			t.Fatal(err)
		}
		d1, e1, err := BeaverMaskVectorShare(x1, y1, t1)
		if err != nil {
			t.Fatal(err)
		}
		openedD := make([]Share, n)
		openedE := make([]Share, n)
		for i := range openedD {
			openedD[i] = d0[i] + d1[i]
			openedE[i] = e0[i] + e1[i]
		}

		z0, err := BeaverMulVectorShare(openedD, openedE, t0, true)
		if err != nil {
			t.Fatal(err)
		}
		z1, err := BeaverMulVectorShare(openedD, openedE, t1, false)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]uint64, n)
		for i := range got {
			got[i] = Reconstruct(z0[i], z1[i])
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("trial %d beaver vector product = %v, want %v", trial, got, want)
		}
	}
}

func TestBeaverMatMulShare(t *testing.T) {
	x := []uint64{1, 2, 3, 4, 5, 6}
	y := []uint64{7, 8, 9, 10, 11, 12}
	xRows, inner, yCols := 2, 3, 2
	want, err := PublicMatMulFromFlatPlain(x, xRows, inner, y, yCols)
	if err != nil {
		t.Fatal(err)
	}

	mulCount := xRows * inner * yCols
	openedD0 := make([]Share, mulCount)
	openedE0 := make([]Share, mulCount)
	openedD1 := make([]Share, mulCount)
	openedE1 := make([]Share, mulCount)
	t0 := make([]BeaverTripleShare, mulCount)
	t1 := make([]BeaverTripleShare, mulCount)

	idx := 0
	for row := 0; row < xRows; row++ {
		for col := 0; col < yCols; col++ {
			for k := 0; k < inner; k++ {
				xPlain := x[row*inner+k]
				yPlain := y[k*yCols+col]
				xShare0 := uint64(10 + idx)
				yShare0 := uint64(20 + idx)
				a := uint64(30 + idx)
				b := uint64(40 + idx)
				c := a * b
				aShare0 := uint64(50 + idx)
				bShare0 := uint64(60 + idx)
				cShare0 := uint64(70 + idx)
				t0[idx] = BeaverTripleShare{A: Share(aShare0), B: Share(bShare0), C: Share(cShare0)}
				t1[idx] = BeaverTripleShare{A: Share(a - aShare0), B: Share(b - bShare0), C: Share(c - cShare0)}

				d0, e0 := BeaverMaskShare(Share(xShare0), Share(yShare0), t0[idx])
				d1, e1 := BeaverMaskShare(Share(xPlain-xShare0), Share(yPlain-yShare0), t1[idx])
				openedD0[idx] = d0 + d1
				openedE0[idx] = e0 + e1
				openedD1[idx] = openedD0[idx]
				openedE1[idx] = openedE0[idx]
				idx++
			}
		}
	}

	z0, err := BeaverMatMulShare(xRows, inner, yCols, openedD0, openedE0, t0, true)
	if err != nil {
		t.Fatal(err)
	}
	z1, err := BeaverMatMulShare(xRows, inner, yCols, openedD1, openedE1, t1, false)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]uint64, len(z0))
	for i := range got {
		got[i] = Reconstruct(z0[i], z1[i])
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("beaver matrix product = %v, want %v", got, want)
	}
}

func TestBeaverRejectsBadShapes(t *testing.T) {
	if _, _, err := BeaverMaskVectorShare([]Share{1}, []Share{1, 2}, nil); err == nil {
		t.Fatal("BeaverMaskVectorShare accepted mismatched inputs")
	}
	if _, err := BeaverMulVectorShare([]Share{1}, []Share{1}, nil, true); err == nil {
		t.Fatal("BeaverMulVectorShare accepted missing triple")
	}
	if _, err := BeaverMatMulShare(1, 2, 1, []Share{1}, []Share{1}, nil, true); err == nil {
		t.Fatal("BeaverMatMulShare accepted bad scalar multiplication count")
	}
	if _, err := PublicMatMulFromFlatPlain([]uint64{1}, 1, 2, []uint64{1}, 1); err == nil {
		t.Fatal("PublicMatMulFromFlatPlain accepted bad x shape")
	}
}
