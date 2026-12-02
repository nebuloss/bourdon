package odf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	_ "golang.org/x/image/bmp"

	"github.com/nebuloss/bourdon/ui/internal/jpeg"
)

// BitmapPrefix starts the names of GrandOrgue's built-in images.
const BitmapPrefix = "../GO:"

// BuiltinFile is the source file (in GrandOrgue's src/images) of a
// built-in image name from GOGuiImageCache's BITMAP_LIST, and whether it is
// rotated (DECLARE_IMAGE_ROT: the even woods are the odd ones turned 90
// degrees clockwise). ok is false when GrandOrgue has no such image.
func BuiltinFile(name string) (file string, isRotated, ok bool) {
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	if m := regexp.MustCompile(`^wood(\d\d)$`).FindStringSubmatch(name); m != nil {
		n := num(m[1])
		if n < 1 || n > 64 {
			return "", false, false
		}
		if n%2 == 0 {
			return fmt.Sprintf("Wood%02d.jpg", n-1), true, true
		}
		return fmt.Sprintf("Wood%02d.jpg", n), false, true
	}
	if m := regexp.MustCompile(`^(drawstop|piston)(\d\d)_(on|off)$`).FindStringSubmatch(name); m != nil {
		top := 5
		if m[1] == "drawstop" {
			top = 7
		}
		if n := num(m[2]); n < 1 || n > top {
			return "", false, false
		}
		return m[1] + m[2] + m[3] + ".png", false, true
	}
	if m := regexp.MustCompile(`^label(\d\d)$`).FindStringSubmatch(name); m != nil {
		// LABEL(09) is missing from BITMAP_LIST
		if n := num(m[1]); n < 1 || n > 15 || n == 9 {
			return "", false, false
		}
		return "label" + m[1] + ".png", false, true
	}
	if m := regexp.MustCompile(`^enclosure([A-D])(\d\d)$`).FindStringSubmatch(name); m != nil {
		if num(m[2]) > 15 {
			return "", false, false
		}
		return "Enclosure" + m[1] + m[2] + ".png", false, true
	}
	// PEDAL(A, B, C, D) and MANUAL(A, B, C, D)
	m := regexp.MustCompile(`^(Pedal|Manual)(Inverted|Wood|InvertedWood|)(0[12])(On|Off)_(C|D|E|Natural|Sharp)$`).FindStringSubmatch(name)
	if m == nil {
		return "", false, false
	}
	kind, variant, n, onOff, shape := m[1], m[2], m[3], m[4], m[5]
	var colours map[string][2]string
	if kind == "Pedal" {
		if shape != "Natural" && shape != "Sharp" {
			return "", false, false
		}
		colours = map[string][2]string{"": {"Wood", "Black"}, "Inverted": {"Black", "Wood"}}
	} else {
		colours = map[string][2]string{"": {"White", "Black"}, "Inverted": {"Black", "White"},
			"Wood": {"Wood", "Black"}, "InvertedWood": {"Black", "Wood"}}
	}
	pair, found := colours[variant]
	if !found {
		return "", false, false
	}
	colour := pair[0]
	if shape == "Sharp" {
		colour = pair[1]
	}
	upDown := "Up"
	if onOff == "On" {
		upDown = "Down"
	}
	return kind + shape + colour + upDown + n + ".png", false, true
}

// Image is an image as GOGuiImageCache holds it, masks applied.
type Image struct {
	Source, Mask string
	Image        *image.NRGBA
	HasAlpha     bool
}

// ImageCache is GOGuiImageCache: images by (file, mask), loaded once.
type ImageCache struct {
	files     *Files
	imagesDir string
	Images    []*Image
	index     map[[2]string]int
}

func NewImageCache(files *Files, imagesDir string) *ImageCache {
	return &ImageCache{files: files, imagesDir: imagesDir, index: map[[2]string]int{}}
}

func decode(data []byte) (*image.NRGBA, bool, error) {
	if bytes.HasPrefix(data, []byte("\xff\xd8")) {
		img, err := jpeg.DecodeNRGBA(bytes.NewReader(data))
		return img, false, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}
	hasAlpha := isPNGWithAlpha(data)
	if p, ok := img.(*image.Paletted); ok {
		for _, c := range p.Palette {
			if _, _, _, a := c.RGBA(); a != 0xffff {
				hasAlpha = true
			}
		}
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, hasAlpha, nil
}

// isPNGWithAlpha tells an RGBA/GA PNG (wx gives it an alpha channel even
// when every pixel is opaque) from an RGB one.
func isPNGWithAlpha(data []byte) bool {
	if len(data) < 26 || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		return false
	}
	colourType := data[25]
	return colourType == 4 || colourType == 6
}

func (c *ImageCache) loadFile(name string) (*image.NRGBA, bool) {
	var data []byte
	var err error
	isRotated := false
	if len(name) > len(BitmapPrefix) && name[:len(BitmapPrefix)] == BitmapPrefix {
		file, rot, ok := BuiltinFile(name[len(BitmapPrefix):])
		if !ok {
			fail("Failed to open the graphic '%s'", name)
		}
		isRotated = rot
		data, err = os.ReadFile(filepath.Join(c.imagesDir, file))
	} else {
		data, err = c.files.Read(name)
	}
	if err != nil {
		fail("Failed to open the graphic '%s': %v", name, err)
	}
	img, hasAlpha, err := decode(data)
	if err != nil {
		fail("Failed to open the graphic '%s': %v", name, err)
	}
	if isRotated {
		img = rotate90(img)
	}
	return img, hasAlpha
}

// rotate90 is wxImage::Rotate90(clockwise = true).
func rotate90(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.SetNRGBA(b.Dy()-1-y, x, src.NRGBAAt(x, y))
		}
	}
	return out
}

// Load is GOGuiImageCache::LoadImage: an image id.
func (c *ImageCache) Load(name, mask string) int {
	key := [2]string{name, mask}
	if id, ok := c.index[key]; ok {
		return id
	}
	img, hasAlpha := c.loadFile(name)
	if mask != "" {
		maskImg, _ := c.loadFile(mask)
		if maskImg.Bounds().Size() != img.Bounds().Size() {
			fail("bitmap size of '%s' does not match mask '%s'", name, mask)
		}
		// SetMaskFromImage(mask, 0xFF, 0xFF, 0xFF), then alpha 0 where
		// the mask is white
		for y := 0; y < img.Rect.Dy(); y++ {
			for x := 0; x < img.Rect.Dx(); x++ {
				if m := maskImg.NRGBAAt(x, y); m.R == 255 && m.G == 255 && m.B == 255 {
					p := img.NRGBAAt(x, y)
					p.A = 0
					img.SetNRGBA(x, y, p)
				}
			}
		}
		hasAlpha = true
	}
	id := len(c.Images)
	c.Images = append(c.Images, &Image{Source: name, Mask: mask, Image: img, HasAlpha: hasAlpha})
	c.index[key] = id
	return id
}

func (c *ImageCache) Size(id int) (int, int) {
	b := c.Images[id].Image.Bounds()
	return b.Dx(), b.Dy()
}

// SavePNG writes an image (without its alpha channel if it has none).
func (img *Image) SavePNG(path string) error {
	var out image.Image = img.Image
	if !img.HasAlpha {
		rgb := image.NewRGBA(img.Image.Bounds())
		draw.Draw(rgb, rgb.Bounds(), &image.Uniform{color.Black}, image.Point{}, draw.Src)
		draw.Draw(rgb, rgb.Bounds(), img.Image, image.Point{}, draw.Over)
		out = rgb
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, out); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
