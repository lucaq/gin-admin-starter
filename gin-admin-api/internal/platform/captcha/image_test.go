package captcha

import (
	"bytes"
	"image/png"
	"testing"
)

func TestRenderArithmeticPNG(t *testing.T) {
	imageBytes, err := Render("7 × 8 = ?", bytes.NewReader(bytes.Repeat([]byte{1, 3, 5, 7, 9}, 1024)))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(imageBytes))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != imageWidth || decoded.Bounds().Dy() != imageHeight {
		t.Fatalf("image bounds = %v", decoded.Bounds())
	}
}
