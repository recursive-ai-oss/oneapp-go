package oneapp_test

import (
	"image"
	"image/png"
	"io"
)

func pngEncode(w io.Writer, img image.Image) { _ = png.Encode(w, img) }
