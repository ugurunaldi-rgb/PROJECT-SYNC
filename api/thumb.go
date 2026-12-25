package api

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // decoders
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
)

const (
	thumbSide   = 192
	thumbBytes  = 12 << 20   // pictures larger than this get no thumbnail
	thumbPixels = 24_000_000 // nor do those that would take too much memory
)

// thumbs limits how many pictures are decoded at one time.
var thumbs = make(chan struct{}, 1)

// thumb sends a small JPEG of a picture in a cloud. It is made in memory from
// the file and not kept anywhere.
func (s *Server) thumb(w http.ResponseWriter, r *http.Request) {
	if !s.conns(w) {
		return
	}
	conn, p := r.PathValue("name"), strings.Trim(r.URL.Query().Get("path"), "/")
	if _, ok := s.allowed(w, r, conn, p, pgstate.AccessRead); !ok {
		return
	}
	src, key, err := s.Conns.OpenAt(r.Context(), conn, p)
	if !s.openOK(w, err) {
		return
	}
	select {
	case thumbs <- struct{}{}:
		defer func() { <-thumbs }()
	case <-r.Context().Done():
		return
	}
	rc, o, err := src.Get(r.Context(), key, nil)
	if err != nil {
		fail(w, http.StatusNotFound, "no such picture")
		return
	}
	defer rc.Close()
	var data []byte
	if o.Size <= thumbBytes {
		data, err = io.ReadAll(io.LimitReader(rc, thumbBytes+1))
	}
	if err == nil && (len(data) == 0 || len(data) > thumbBytes) {
		err = errors.New("too large")
	}
	var out []byte
	if err == nil {
		out, err = shrink(data, thumbSide)
	}
	if err != nil {
		fail(w, http.StatusUnsupportedMediaType, "no thumbnail for "+path.Base(p))
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(out)
}

// shrink returns the picture as a JPEG no wider or taller than side.
func shrink(data []byte, side int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > thumbPixels {
		return nil, errors.New("too many pixels")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if big := max(w, h); big > side {
		w, h = max(w*side/big, 1), max(h*side/big, 1)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			out.Set(x, y, average(img, image.Rect(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h, b.Min.X+(x+1)*b.Dx()/w, b.Min.Y+(y+1)*b.Dy()/h)))
		}
	}
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, upright(out, orientation(data)), &jpeg.Options{Quality: 80})
	return buf.Bytes(), err
}

// average mixes up to 4×4 points of the area, enough not to look jagged.
func average(img image.Image, a image.Rectangle) color.Color {
	var r, g, b, n uint32
	for y := a.Min.Y; y < a.Max.Y; y += max(a.Dy()/4, 1) {
		for x := a.Min.X; x < a.Max.X; x += max(a.Dx()/4, 1) {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			r, g, b, n = r+cr>>8, g+cg>>8, b+cb>>8, n+1
		}
	}
	n = max(n, 1)
	return color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255}
}

// orientation reads how a camera held the picture from a JPEG's EXIF data;
// 1 is upright.
func orientation(data []byte) int {
	i := bytes.Index(data[:min(len(data), 1<<17)], []byte("Exif\x00\x00"))
	if i < 0 || i+14 > len(data) {
		return 1
	}
	tiff := data[i+6:]
	var order binary.ByteOrder = binary.BigEndian
	if string(tiff[:2]) == "II" {
		order = binary.LittleEndian
	}
	at := int(order.Uint32(tiff[4:8]))
	if at < 8 || at+2 > len(tiff) {
		return 1
	}
	for n := range int(order.Uint16(tiff[at:])) {
		e := at + 2 + n*12
		if e+12 > len(tiff) {
			break
		}
		if order.Uint16(tiff[e:]) == 0x0112 {
			return int(order.Uint16(tiff[e+8:]))
		}
	}
	return 1
}

// upright turns a picture the way the camera was held.
func upright(img *image.RGBA, o int) image.Image {
	if o != 3 && o != 6 && o != 8 {
		return img
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	nw, nh := w, h
	if o != 3 {
		nw, nh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := range h {
		for x := range w {
			switch o {
			case 3:
				out.Set(w-1-x, h-1-y, img.At(x, y))
			case 6:
				out.Set(h-1-y, x, img.At(x, y))
			case 8:
				out.Set(y, w-1-x, img.At(x, y))
			}
		}
	}
	return out
}
