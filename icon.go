package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

// makeIcon: renkli daire + beyaz şimşek, 32×32, ICO ve PNG olarak.
func makeIconPNG(c color.RGBA, size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	cx, cy, r := s/2, s/2, s/2-0.5
	bolt := [][2]float64{{0.56, 0.12}, {0.28, 0.56}, {0.47, 0.56}, {0.40, 0.88}, {0.72, 0.42}, {0.53, 0.42}, {0.62, 0.12}}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// 4×4 süperörnekleme
			var cov, bcov float64
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					px := float64(x) + (float64(sx)+0.5)/4
					py := float64(y) + (float64(sy)+0.5)/4
					if math.Hypot(px-cx, py-cy) <= r {
						cov++
						if inPoly(px/s, py/s, bolt) {
							bcov++
						}
					}
				}
			}
			if cov == 0 {
				continue
			}
			a := cov / 16
			b := bcov / cov
			R := float64(c.R)*(1-b) + 255*b
			G := float64(c.G)*(1-b) + 255*b
			B := float64(c.B)*(1-b) + 255*b
			img.SetRGBA(x, y, color.RGBA{uint8(R * a), uint8(G * a), uint8(B * a), uint8(255 * a)})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func inPoly(x, y float64, p [][2]float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		if (p[i][1] > y) != (p[j][1] > y) && x < (p[j][0]-p[i][0])*(y-p[i][1])/(p[j][1]-p[i][1])+p[i][0] {
			in = !in
		}
	}
	return in
}

func makeICO(c color.RGBA) []byte {
	pngb := makeIconPNG(c, 32)
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint16{0, 1, 1})
	b.Write([]byte{32, 32, 0, 0})
	binary.Write(&b, binary.LittleEndian, []uint16{1, 32})
	binary.Write(&b, binary.LittleEndian, []uint32{uint32(len(pngb)), 22})
	b.Write(pngb)
	return b.Bytes()
}

var (
	colGreen = color.RGBA{0x1f, 0xc7, 0x8a, 255}
	colAmber = color.RGBA{0xf5, 0xa5, 0x24, 255}
	colRed   = color.RGBA{0xef, 0x44, 0x44, 255}
	colGray  = color.RGBA{0x6b, 0x72, 0x80, 255}
	colCyan  = color.RGBA{0x22, 0xd3, 0xee, 255}
)
