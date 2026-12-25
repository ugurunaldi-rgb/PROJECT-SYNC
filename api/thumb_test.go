package api

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestShrink(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := range 400 {
		for x := range 800 {
			src.Set(x, y, color.RGBA{200, 10, 10, 255})
		}
	}
	var in bytes.Buffer
	if err := png.Encode(&in, src); err != nil {
		t.Fatal(err)
	}
	out, err := shrink(in.Bytes(), 160)
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Bounds(); b.Dx() != 160 || b.Dy() != 80 {
		t.Fatalf("size %v", b)
	}
	if r, g, _, _ := got.At(80, 40).RGBA(); r>>8 < 180 || g>>8 > 40 {
		t.Fatalf("colour %d %d", r>>8, g>>8)
	}
	if _, err := shrink([]byte("not a picture"), 160); err == nil {
		t.Fatal("accepted")
	}
}
