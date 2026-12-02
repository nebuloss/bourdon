// Package odf builds the panel scene of an organ from its organ definition
// file (ODF), the way GrandOrgue 3.17.3 does: GOConfigFileReader and
// GOConfigReader for values and defaults, GOGUIHW1DisplayMetrics and
// GOGUILayoutEngine for the HW1 layout, GOGUIPanel::Load for which
// elements a panel has and in which order, and each GOGUI* control's
// Load/Layout for rects, images and texts. Comments name the C++ each part
// follows.
package odf

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// Error is an ODF error, as GrandOrgue would report it when loading.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func fail(format string, args ...any) {
	panic(&Error{fmt.Sprintf(format, args...)})
}

// Files opens the organ's files: the directory of a .organ, or the inside
// of a .orgue archive (GOLoaderFilename resolves names relative to the
// ODF, with backslashes, case-insensitively here).
type Files struct {
	zip   *zip.ReadCloser
	names map[string]*zip.File
	base  string
	Organ string
}

func OpenFiles(organPath string) (*Files, error) {
	if z, err := zip.OpenReader(organPath); err == nil {
		f := &Files{zip: z, names: map[string]*zip.File{}}
		for _, zf := range z.File {
			f.names[strings.ToLower(zf.Name)] = zf
			if strings.HasSuffix(strings.ToLower(zf.Name), ".organ") {
				if f.Organ != "" {
					return nil, fmt.Errorf("%s: more than one .organ", organPath)
				}
				f.Organ = zf.Name
			}
		}
		if f.Organ == "" {
			return nil, fmt.Errorf("%s: no .organ inside", organPath)
		}
		f.base = path.Dir(f.Organ)
		return f, nil
	}
	abs, err := filepath.Abs(organPath)
	if err != nil {
		return nil, err
	}
	return &Files{base: filepath.Dir(abs), Organ: filepath.Base(abs)}, nil
}

func (f *Files) Close() {
	if f.zip != nil {
		f.zip.Close()
	}
}

// Read returns a file relative to the ODF.
func (f *Files) Read(name string) ([]byte, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if f.zip != nil {
		zf := f.names[strings.ToLower(path.Clean(path.Join(f.base, name)))]
		if zf == nil {
			return nil, fmt.Errorf("no file '%s' in the package", name)
		}
		r, err := zf.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	full := filepath.Join(f.base, filepath.FromSlash(name))
	if _, err := os.Stat(full); err != nil {
		full = f.base
		for _, part := range strings.Split(name, "/") {
			entries, err := os.ReadDir(full)
			if err != nil {
				return nil, err
			}
			found := ""
			for _, e := range entries {
				if strings.EqualFold(e.Name(), part) {
					found = e.Name()
					break
				}
			}
			if found == "" {
				return nil, fmt.Errorf("no file '%s'", name)
			}
			full = filepath.Join(full, found)
		}
	}
	return os.ReadFile(full)
}

// Reader holds the ODF values (GOConfigFileReader::Read) and reads them
// with GOConfigReader's rules. Read errors panic with *Error.
type Reader struct {
	groups map[string]map[string]string
	lower  map[string]string
}

func ParseODF(data []byte) *Reader {
	var text string
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		text = string(data[3:])
	} else {
		decoded, _ := charmap.ISO8859_1.NewDecoder().Bytes(data)
		text = string(decoded)
	}
	r := &Reader{groups: map[string]map[string]string{}, lower: map[string]string{}}
	var grp map[string]string
	for _, line := range regexp.MustCompile(`\r\n|\n|\r`).Split(text, -1) {
		if pos := strings.Index(line, ";"); pos >= 0 {
			line = strings.TrimRight(line[:pos], " \t")
		}
		if line == "" {
			continue
		}
		if len(line) > 1 && line[0] == '[' {
			line = strings.TrimRight(line, " \t")
			if line[len(line)-1] != ']' {
				continue
			}
			name := line[1 : len(line)-1]
			if r.groups[name] == nil {
				r.groups[name] = map[string]string{}
			}
			grp = r.groups[name]
			continue
		}
		if grp == nil {
			continue
		}
		pos := strings.Index(line, "=")
		if pos <= 0 {
			continue
		}
		grp[line[:pos]] = line[pos+1:]
	}
	for g, entries := range r.groups {
		for k, v := range entries {
			r.lower[strings.ToLower(g+"/"+k)] = v
		}
	}
	return r
}

func (r *Reader) raw(group, key string) (string, bool) {
	if v, ok := r.groups[group][key]; ok {
		return v, true
	}
	v, ok := r.lower[strings.ToLower(group+"/"+key)]
	return v, ok
}

// read is GOConfigReader::Read: setter groups are never required; a
// trimmed value that ends up empty counts as missing.
func (r *Reader) read(group, key string, required, trim bool) (string, bool) {
	if required && (strings.HasPrefix(group, "Setter") ||
		(strings.HasPrefix(group, "Panel") && len(group) >= 14 && group[8:14] == "Setter")) {
		required = false
	}
	v, ok := r.raw(group, key)
	if ok && trim {
		v = strings.TrimSpace(v)
		ok = v != ""
	}
	if !ok && required {
		fail("Missing required value section '%s' entry '%s'", group, key)
	}
	return v, ok
}

func (r *Reader) String(group, key string, required bool, def string) string {
	if v, ok := r.read(group, key, required, false); ok {
		return v
	}
	return def
}

func (r *Reader) StringTrim(group, key string, required bool, def string) string {
	if v, ok := r.read(group, key, required, true); ok {
		return v
	}
	return def
}

// StringNotEmpty is ReadStringNotEmpty, whose wxString::Trim() trims the
// right side of the value in place.
func (r *Reader) StringNotEmpty(group, key string, required bool) string {
	return strings.TrimRight(r.String(group, key, required, ""), " \t\r\n")
}

func (r *Reader) Bool(group, key string, required, def bool) bool {
	v, ok := r.read(group, key, required, true)
	if !ok {
		return def
	}
	switch strings.ToUpper(v)[:1] {
	case "Y":
		return true
	case "N":
		return false
	}
	fail("Invalid boolean value at section '%s' entry '%s': %s", group, key, v)
	return false
}

var leadingInt = regexp.MustCompile(`^\s*([+-]?\d+)`)

func (r *Reader) Int(group, key string, nmin, nmax int, required bool, def int) int {
	v, ok := r.read(group, key, required, true)
	if !ok {
		return def
	}
	m := leadingInt.FindStringSubmatch(v)
	if m == nil {
		fail("Invalid integer value '%s' at section '%s' entry '%s'", v, group, key)
	}
	n, _ := strconv.Atoi(m[1])
	if n < nmin || n > nmax {
		fail("Out of range value at section '%s' entry '%s': %d", group, key, n)
	}
	return n
}

// IntReq is ReadInteger with required set and nmin as default.
func (r *Reader) IntReq(group, key string, nmin, nmax int) int {
	return r.Int(group, key, nmin, nmax, true, nmin)
}

// Colour is an RGB colour.
type Colour [3]uint8

func (c Colour) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

var colours = map[string]Colour{
	"BLACK": {0x00, 0x00, 0x00}, "BLUE": {0x00, 0x00, 0xFF},
	"DARK BLUE": {0x00, 0x00, 0x80}, "GREEN": {0x00, 0xFF, 0x00},
	"DARK GREEN": {0x00, 0x80, 0x00}, "CYAN": {0x00, 0xFF, 0xFF},
	"DARK CYAN": {0x00, 0x80, 0x80}, "RED": {0xFF, 0x00, 0x00},
	"DARK RED": {0x80, 0x00, 0x00}, "MAGENTA": {0xFF, 0x00, 0xFF},
	"DARK MAGENTA": {0x80, 0x00, 0x80}, "YELLOW": {0xFF, 0xFF, 0x00},
	"DARK YELLOW": {0x80, 0x80, 0x00}, "LIGHT GREY": {0xC0, 0xC0, 0xC0},
	"DARK GREY": {0x80, 0x80, 0x80}, "WHITE": {0xFF, 0xFF, 0xFF},
	"BROWN": {0xA5, 0x2A, 0x2A},
}

// Colour is ReadColor. parseColor multiplies each hex digit pair by 10,
// not 16 (sic): "#FF0000" is (165, 0, 0) in GrandOrgue 3.17.3.
func (r *Reader) Colour(group, key string, required bool, def string) Colour {
	v, ok := r.read(group, key, required, true)
	if !ok {
		v = def
	}
	v = strings.ToUpper(v)
	if c, ok := colours[v]; ok {
		return c
	}
	if len(v) == 7 && v[0] == '#' {
		var d [6]int
		valid := true
		for i := 0; i < 6; i++ {
			c := v[i+1]
			switch {
			case c >= '0' && c <= '9':
				d[i] = int(c - '0')
			case c >= 'A' && c <= 'F':
				d[i] = int(c-'A') + 10
			default:
				valid = false
			}
		}
		if valid {
			return Colour{uint8(d[0]*10 + d[1]), uint8(d[2]*10 + d[3]), uint8(d[4]*10 + d[5])}
		}
	}
	fail("Invalid color at section '%s' entry '%s': %s", group, key, v)
	return Colour{}
}

var sizes = map[string][2]int{"SMALL": {800, 500}, "MEDIUM": {1007, 663},
	"MEDIUM LARGE": {1263, 855}, "LARGE": {1583, 1095}}

// Size is ReadSize (sizeType 0: width, 1: height).
func (r *Reader) Size(group, key string, sizeType int) int {
	v, ok := r.read(group, key, true, true)
	if !ok {
		v = "SMALL"
	}
	v = strings.ToUpper(v)
	if s, ok := sizes[v]; ok {
		return s[sizeType]
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		fail("Invalid size '%s' at section '%s' entry '%s'", v, group, key)
	}
	return n
}

var fontSizes = map[string]int{"SMALL": 6, "NORMAL": 7, "LARGE": 10}

func (r *Reader) FontSize(group, key string, def string) int {
	v, ok := r.read(group, key, false, true)
	if !ok {
		v = def
	}
	v = strings.ToUpper(v)
	if s, ok := fontSizes[v]; ok {
		return s
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		fail("Invalid font size '%s' at section '%s' entry '%s'", v, group, key)
	}
	return n
}

func (r *Reader) Enum(group, key string, names []string, def string) string {
	v, ok := r.read(group, key, false, true)
	if !ok {
		return def
	}
	for _, n := range names {
		if n == v {
			return v
		}
	}
	fail("Invalid enum value at section '%s' entry '%s': %s", group, key, v)
	return ""
}
