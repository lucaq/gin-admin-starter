package captcha

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
)

const (
	imageWidth  = 184
	imageHeight = 56
	glyphScale  = 4
)

var glyphs = map[rune][7]string{
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	'3': {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "10000", "11110", "00001", "00001", "11110"},
	'6': {"01110", "10000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00001", "01110"},
	'+': {"00000", "00100", "00100", "11111", "00100", "00100", "00000"},
	'-': {"00000", "00000", "00000", "11111", "00000", "00000", "00000"},
	'×': {"00000", "10001", "01010", "00100", "01010", "10001", "00000"},
	'=': {"00000", "00000", "11111", "00000", "11111", "00000", "00000"},
	'?': {"01110", "10001", "00001", "00010", "00100", "00000", "00100"},
}

var inkPalette = []color.RGBA{
	{R: 18, G: 74, B: 50, A: 255},
	{R: 8, G: 119, B: 62, A: 255},
	{R: 36, G: 67, B: 92, A: 255},
	{R: 112, G: 65, B: 22, A: 255},
}

func Render(expression string, random io.Reader) ([]byte, error) {
	if random == nil {
		random = rand.Reader
	}
	randomBytes := bufio.NewReader(random)
	canvas := image.NewRGBA(image.Rect(0, 0, imageWidth, imageHeight))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.RGBA{R: 244, G: 249, B: 246, A: 255}}, image.Point{}, draw.Src)

	for i := 0; i < 110; i++ {
		x, err := randomValue(randomBytes, imageWidth)
		if err != nil {
			return nil, err
		}
		y, err := randomValue(randomBytes, imageHeight)
		if err != nil {
			return nil, err
		}
		shade, err := randomValue(randomBytes, 80)
		if err != nil {
			return nil, err
		}
		canvas.Set(x, y, color.RGBA{R: uint8(150 + shade), G: uint8(165 + shade/2), B: uint8(155 + shade/3), A: 255})
	}
	for i := 0; i < 5; i++ {
		if err := randomLine(canvas, randomBytes, color.RGBA{R: 84, G: 151, B: 112, A: 95}); err != nil {
			return nil, err
		}
	}

	x := 10
	for _, character := range expression {
		if character == ' ' {
			x += 7
			continue
		}
		glyph, exists := glyphs[character]
		if !exists {
			continue
		}
		jitter, err := randomValue(randomBytes, 7)
		if err != nil {
			return nil, err
		}
		paletteIndex, err := randomValue(randomBytes, len(inkPalette))
		if err != nil {
			return nil, err
		}
		drawGlyph(canvas, glyph, x, 11+jitter-3, inkPalette[paletteIndex])
		x += 5*glyphScale + 5
	}

	for i := 0; i < 2; i++ {
		if err := randomLine(canvas, randomBytes, color.RGBA{R: 58, G: 120, B: 86, A: 125}); err != nil {
			return nil, err
		}
	}
	var output bytes.Buffer
	if err := png.Encode(&output, canvas); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func drawGlyph(canvas *image.RGBA, glyph [7]string, startX, startY int, ink color.RGBA) {
	for row, pattern := range glyph {
		for column, pixel := range pattern {
			if pixel != '1' {
				continue
			}
			rectangle := image.Rect(
				startX+column*glyphScale,
				startY+row*glyphScale,
				startX+(column+1)*glyphScale-1,
				startY+(row+1)*glyphScale-1,
			)
			draw.Draw(canvas, rectangle, &image.Uniform{C: ink}, image.Point{}, draw.Src)
		}
	}
}

func randomLine(canvas *image.RGBA, random *bufio.Reader, ink color.RGBA) error {
	x0, err := randomValue(random, imageWidth)
	if err != nil {
		return err
	}
	y0, err := randomValue(random, imageHeight)
	if err != nil {
		return err
	}
	x1, err := randomValue(random, imageWidth)
	if err != nil {
		return err
	}
	y1, err := randomValue(random, imageHeight)
	if err != nil {
		return err
	}
	drawLine(canvas, x0, y0, x1, y1, ink)
	return nil
}

func drawLine(canvas *image.RGBA, x0, y0, x1, y1 int, ink color.RGBA) {
	dx, sx := absolute(x1-x0), -1
	if x0 < x1 {
		sx = 1
	}
	dy, sy := -absolute(y1-y0), -1
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		if image.Pt(x0, y0).In(canvas.Bounds()) {
			canvas.Set(x0, y0, ink)
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		doubleError := 2 * err
		if doubleError >= dy {
			err += dy
			x0 += sx
		}
		if doubleError <= dx {
			err += dx
			y0 += sy
		}
	}
}

func randomValue(random *bufio.Reader, maximum int) (int, error) {
	limit := 256 - 256%maximum
	for {
		value, err := random.ReadByte()
		if err != nil {
			return 0, err
		}
		if int(value) < limit {
			return int(value) % maximum, nil
		}
	}
}

func absolute(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
