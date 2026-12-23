package demo

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
	"net/http"
)

const (
	identiconCells = 5
	identiconSize  = 60
)

// identicon draws the kind of picture GitHub gives to users without a photo.
func identicon(login string) []byte {
	sum := sha256.Sum256([]byte(login))
	ink := color.RGBA{R: 64 + sum[0]/2, G: 64 + sum[1]/2, B: 64 + sum[2]/2, A: 255}
	img := image.NewRGBA(image.Rect(0, 0, identiconSize, identiconSize))
	cell := identiconSize / identiconCells
	for y := range identiconSize {
		for x := range identiconSize {
			column := min(x/cell, identiconCells-1-x/cell)
			if sum[3+column*identiconCells+y/cell]%2 == 0 {
				img.Set(x, y, ink)
			} else {
				img.Set(x, y, color.RGBA{R: 236, G: 238, B: 241, A: 255})
			}
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}

func avatar(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write(identicon(r.PathValue("login")))
}
