package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math"
	"os"
)

// Jump list icons: each account shows its own player card, as a small
// rounded square. Windows wants an .ico file for that.

var iconSizes = []int{16, 20, 24, 32, 48} // 100 % to 300 % display scaling

func writeAccountIcon(pngPath, icoPath string) error {
	f, err := os.Open(pngPath)
	if err != nil {
		return err
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		return err
	}
	return writeFileAtomic(icoPath, encodeICO(img, iconSizes))
}

// encodeICO builds an .ico with one 32-bit frame per size (classic DIB
// frames with an alpha channel, which every Windows version reads).
func encodeICO(src image.Image, sizes []int) []byte {
	var head, body bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&head, le, [3]uint16{0, 1, uint16(len(sizes))}) // ICONDIR
	offset := 6 + 16*len(sizes)
	for _, n := range sizes {
		frame := iconFrame(src, n)
		_ = binary.Write(&head, le, struct {
			W, H, Colors, Reserved uint8
			Planes, Bits           uint16
			Size, Offset           uint32
		}{uint8(n), uint8(n), 0, 0, 1, 32, uint32(len(frame)), uint32(offset)}) // ICONDIRENTRY
		body.Write(frame)
		offset += len(frame)
	}
	return append(head.Bytes(), body.Bytes()...)
}

// iconFrame: BITMAPINFOHEADER, BGRA pixels (bottom row first), AND mask.
func iconFrame(src image.Image, n int) []byte {
	px := roundedThumb(src, n)
	maskRow := (n + 31) / 32 * 4
	var b bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&b, le, struct {
		Size          uint32
		Width, Height int32
		Planes, Bits  uint16
		Compression   uint32
		ImageSize     uint32
		XPPM, YPPM    int32
		Used, Imp     uint32
	}{40, int32(n), int32(2 * n), 1, 32, 0, uint32(n*n*4 + maskRow*n), 0, 0, 0, 0})
	for y := n - 1; y >= 0; y-- {
		b.Write(px[y*n*4 : (y+1)*n*4])
	}
	mask := make([]byte, maskRow*n)
	for y := 0; y < n; y++ {
		row := mask[(n-1-y)*maskRow:]
		for x := 0; x < n; x++ {
			if px[(y*n+x)*4+3] == 0 {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	b.Write(mask)
	return b.Bytes()
}

// roundedThumb scales the centre square of src down to n×n (area average)
// and rounds its corners. Returns BGRA rows, top row first, straight alpha.
func roundedThumb(src image.Image, n int) []byte {
	r := src.Bounds()
	side := min(r.Dx(), r.Dy())
	x0, y0 := r.Min.X+(r.Dx()-side)/2, r.Min.Y+(r.Dy()-side)/2
	scale := float64(side) / float64(n)
	radius := float64(n) * 0.22
	out := make([]byte, n*n*4)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var sr, sg, sb, sa, w float64
			fy0, fy1 := float64(y)*scale, float64(y+1)*scale
			fx0, fx1 := float64(x)*scale, float64(x+1)*scale
			for sy := int(fy0); sy < int(math.Ceil(fy1)) && sy < side; sy++ {
				wy := math.Min(fy1, float64(sy+1)) - math.Max(fy0, float64(sy))
				for sx := int(fx0); sx < int(math.Ceil(fx1)) && sx < side; sx++ {
					wx := math.Min(fx1, float64(sx+1)) - math.Max(fx0, float64(sx))
					cr, cg, cb, ca := src.At(x0+sx, y0+sy).RGBA() // premultiplied, 16-bit
					k := wx * wy
					sr, sg, sb, sa, w = sr+k*float64(cr), sg+k*float64(cg), sb+k*float64(cb), sa+k*float64(ca), w+k
				}
			}
			if w == 0 || sa == 0 {
				continue
			}
			cover := cornerCoverage(x, y, n, radius)
			a := sa / w / 65535 * cover
			if a <= 0 {
				continue
			}
			i := (y*n + x) * 4
			// back to straight alpha: divide the premultiplied average by its alpha
			out[i+0] = uint8(math.Round(sb / sa * 255))
			out[i+1] = uint8(math.Round(sg / sa * 255))
			out[i+2] = uint8(math.Round(sr / sa * 255))
			out[i+3] = uint8(math.Round(a * 255))
		}
	}
	return out
}

// cornerCoverage: how much of pixel (x, y) lies inside a rounded square of
// side n (4×4 samples per pixel, for smooth edges).
func cornerCoverage(x, y, n int, radius float64) float64 {
	inside := 0
	for j := 0; j < 4; j++ {
		for i := 0; i < 4; i++ {
			px, py := float64(x)+(float64(i)+0.5)/4, float64(y)+(float64(j)+0.5)/4
			cx := math.Max(radius, math.Min(float64(n)-radius, px))
			cy := math.Max(radius, math.Min(float64(n)-radius, py))
			if (px-cx)*(px-cx)+(py-cy)*(py-cy) <= radius*radius {
				inside++
			}
		}
	}
	return float64(inside) / 16
}
