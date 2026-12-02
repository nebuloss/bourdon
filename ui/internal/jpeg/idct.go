// This package is Go's image/jpeg decoder (see LICENSE) with the inverse
// DCT and the colour conversion of libjpeg-turbo's default decompression,
// which is what GrandOrgue gets through wxImage, so that JPEG images (the
// built-in woods) decode to the same pixels:
//   - idct is jpeg_idct_islow (jidctint.c), not the MPEG reference IDCT;
//   - ToNRGBA upsamples chroma with the "fancy" triangle filter
//     (jdsample.c h2v1/h2v2_fancy_upsample) and converts with jdcolor.c's
//     fixed-point tables, where image.YCbCr replicates chroma and uses
//     another rounding.
// Changes from the Go sources: this file and fancy.go replace idct.go; in
// reader.go, image/internal/imageutil is replaced by image/draw and the
// format is not registered.

package jpeg

const blockSize = 64 // A DCT block is 8x8.

type block [blockSize]int32

const (
	constBits = 13
	pass1Bits = 2

	fix0298631336 = 2446
	fix0390180644 = 3196
	fix0541196100 = 4433
	fix0765366865 = 6270
	fix0899976223 = 7373
	fix1175875602 = 9633
	fix1501321110 = 12299
	fix1847759065 = 15137
	fix1961570560 = 16069
	fix2053119869 = 16819
	fix2562915447 = 20995
	fix3072711026 = 25172
)

func descale(x int64, n uint) int64 { return (x + 1<<(n-1)) >> n }

// idct1D is one pass of jpeg_idct_islow on 8 values in s[0], s[step], ...
func idct1D(in func(i int) int64, out func(i int, v int64), shift uint) {
	z2, z3 := in(2), in(6)
	z1 := (z2 + z3) * fix0541196100
	tmp2 := z1 + z3*-fix1847759065
	tmp3 := z1 + z2*fix0765366865
	z2, z3 = in(0), in(4)
	tmp0 := (z2 + z3) << constBits
	tmp1 := (z2 - z3) << constBits
	tmp10, tmp13 := tmp0+tmp3, tmp0-tmp3
	tmp11, tmp12 := tmp1+tmp2, tmp1-tmp2

	tmp0, tmp1, tmp2, tmp3 = in(7), in(5), in(3), in(1)
	z1, z2, z3 = tmp0+tmp3, tmp1+tmp2, tmp0+tmp2
	z4 := tmp1 + tmp3
	z5 := (z3 + z4) * fix1175875602
	tmp0 *= fix0298631336
	tmp1 *= fix2053119869
	tmp2 *= fix3072711026
	tmp3 *= fix1501321110
	z1 *= -fix0899976223
	z2 *= -fix2562915447
	z3 *= -fix1961570560
	z4 *= -fix0390180644
	z3 += z5
	z4 += z5
	tmp0 += z1 + z3
	tmp1 += z2 + z4
	tmp2 += z2 + z3
	tmp3 += z1 + z4

	out(0, descale(tmp10+tmp3, shift))
	out(7, descale(tmp10-tmp3, shift))
	out(1, descale(tmp11+tmp2, shift))
	out(6, descale(tmp11-tmp2, shift))
	out(2, descale(tmp12+tmp1, shift))
	out(5, descale(tmp12-tmp1, shift))
	out(3, descale(tmp13+tmp0, shift))
	out(4, descale(tmp13-tmp0, shift))
}

// idct is jpeg_idct_islow on dequantized coefficients in natural order;
// it leaves values centred on 0 (reconstructBlock adds 128 and clamps, as
// libjpeg's range_limit does).
func idct(src *block) {
	var ws [64]int64
	for c := 0; c < 8; c++ {
		isDCOnly := true
		for r := 1; r < 8; r++ {
			if src[r*8+c] != 0 {
				isDCOnly = false
			}
		}
		if isDCOnly {
			dc := int64(src[c]) << pass1Bits
			for r := 0; r < 8; r++ {
				ws[r*8+c] = dc
			}
			continue
		}
		idct1D(func(i int) int64 { return int64(src[i*8+c]) },
			func(i int, v int64) { ws[i*8+c] = v }, constBits-pass1Bits)
	}
	for r := 0; r < 8; r++ {
		idct1D(func(i int) int64 { return ws[r*8+i] },
			func(i int, v int64) { src[r*8+i] = int32(v) }, constBits+pass1Bits+3)
	}
}
