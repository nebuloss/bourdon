package jpeg

import (
	"image"
	"image/draw"
	"io"
)

func fix(x float64) int { return int(x*65536 + 0.5) }

var (
	crR = fix(1.40200)
	cbB = fix(1.77200)
	crG = fix(0.71414)
	cbG = fix(0.34414)
)

// upsample is jdsample.c's fancy upsampling of one chroma plane to w x h:
// a triangle filter (3/4 nearer sample, 1/4 further one) in each
// subsampled direction, with libjpeg's alternating rounding.
func upsample(plane []uint8, stride, cw, ch, w, h int, isH2, isV2 bool) []int {
	out := make([]int, w*h)
	at := func(r, c int) int { return int(plane[min(max(r, 0), ch-1)*stride+c]) }
	col := make([]int, cw)
	for oy := 0; oy < h; oy++ {
		// vertical: h2v2 sums 3 * this row + the nearer neighbour row,
		// h2v1 uses the row as is (scaled by 4 to share the code below)
		if isV2 {
			in, near := oy/2, oy/2-1
			if oy%2 == 1 {
				near = oy/2 + 1
			}
			for c := range col {
				col[c] = at(in, c)*3 + at(near, c)
			}
		} else {
			for c := range col {
				col[c] = at(oy, c) * 4
			}
		}
		if !isH2 {
			for c := 0; c < w; c++ {
				out[oy*w+c] = (col[c] + 2) >> 2
			}
			continue
		}
		// h2v2 rounds with +8/+7 on a 16x scale; h2v1 with +1/+2 on 4x
		bias0, bias1, scale := 8, 7, uint(4)
		if !isV2 {
			bias0, bias1, scale = 1, 2, 2
			for c := range col {
				col[c] >>= 2
			}
		}
		for c := 0; c < cw; c++ {
			this := col[c]
			left, right := this, this
			if c > 0 {
				left = col[c-1]
			}
			if c+1 < cw {
				right = col[c+1]
			}
			a := (this*3 + left + bias0) >> scale
			b := (this*3 + right + bias1) >> scale
			if 2*c < w {
				out[oy*w+2*c] = a
			}
			if 2*c+1 < w {
				out[oy*w+2*c+1] = b
			}
		}
	}
	return out
}

// ToNRGBA converts a decoded image like libjpeg-turbo's default
// decompression does (fancy upsampling, jdcolor.c's ycc_rgb_convert).
func ToNRGBA(img image.Image) *image.NRGBA {
	ycc, ok := img.(*image.YCbCr)
	if !ok {
		out := image.NewNRGBA(img.Bounds())
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
		return out
	}
	w, h := ycc.Rect.Dx(), ycc.Rect.Dy()
	isH2, isV2 := false, false
	switch ycc.SubsampleRatio {
	case image.YCbCrSubsampleRatio420:
		isH2, isV2 = true, true
	case image.YCbCrSubsampleRatio422:
		isH2 = true
	case image.YCbCrSubsampleRatio444:
	default:
		out := image.NewNRGBA(img.Bounds())
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
		return out
	}
	cw, ch := w, h
	if isH2 {
		cw = (w + 1) / 2
	}
	if isV2 {
		ch = (h + 1) / 2
	}
	cb := upsample(ycc.Cb, ycc.CStride, cw, ch, w, h, isH2, isV2)
	cr := upsample(ycc.Cr, ycc.CStride, cw, ch, w, h, isH2, isV2)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	clamp := func(v int) uint8 { return uint8(min(max(v, 0), 255)) }
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			l := int(ycc.Y[j*ycc.YStride+i])
			b, r := cb[j*w+i]-128, cr[j*w+i]-128
			o := out.PixOffset(i, j)
			out.Pix[o] = clamp(l + (crR*r+32768)>>16)
			out.Pix[o+1] = clamp(l + (-cbG*b+32768-crG*r)>>16)
			out.Pix[o+2] = clamp(l + (cbB*b+32768)>>16)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// DecodeNRGBA decodes a JPEG like libjpeg-turbo does by default.
func DecodeNRGBA(r io.Reader) (*image.NRGBA, error) {
	img, err := Decode(r)
	if err != nil {
		return nil, err
	}
	return ToNRGBA(img), nil
}
