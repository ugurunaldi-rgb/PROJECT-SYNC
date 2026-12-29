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
	// a phone photo taken upright: stored sideways, with a note saying so
	var jp bytes.Buffer
	if err := jpeg.Encode(&jp, src, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	turned := append(append(append([]byte{}, jp.Bytes()[:2]...), exif...), jp.Bytes()[2:]...)
	if out, err = shrink(turned, 160); err != nil {
		t.Fatal(err)
	}
	if got, err = jpeg.Decode(bytes.NewReader(out)); err != nil || got.Bounds().Dx() != 80 || got.Bounds().Dy() != 160 {
		t.Fatalf("turned: %v %v", got.Bounds(), err)
	}
	if _, err := shrink([]byte("not a picture"), 160); err == nil {
		t.Fatal("accepted")
	}
}
