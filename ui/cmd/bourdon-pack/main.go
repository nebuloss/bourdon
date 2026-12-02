// Command bourdon-pack makes a GrandOrgue organ package (.orgue) from a
// directory of organ definitions and samples, the way GrandOrgueTool -c
// does, but with every core: WAV samples are compressed losslessly to
// WavPack in parallel (the wavpack command), what is already WavPack, the
// images and the definitions are stored as they are.
//
//	bourdon-pack -o out.orgue -title "Title" [-j N] [-odf a.organ]... <dir>
//
// Without -odf, every .organ at the top of dir is listed in the package.
// A package is a zip (stored, zip64) with an organindex.ini naming its
// organs (GOArchiveCreator::writePackageIndex).
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type odfList []string

func (l *odfList) String() string     { return strings.Join(*l, ",") }
func (l *odfList) Set(v string) error { *l = append(*l, v); return nil }

func main() {
	out := flag.String("o", "", "the organ package to write")
	title := flag.String("title", "", "the package title")
	jobs := flag.Int("j", runtime.NumCPU(), "samples compressed at once")
	var odfs odfList
	flag.Var(&odfs, "odf", "an organ definition of the package, relative to dir (repeatable)")
	flag.Parse()
	if *out == "" || *title == "" || flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: bourdon-pack -o out.orgue -title T [-j N] [-odf a.organ]... <dir>")
		os.Exit(2)
	}
	if err := pack(flag.Arg(0), *out, *title, odfs, *jobs); err != nil {
		fmt.Fprintln(os.Stderr, "bourdon-pack:", err)
		os.Exit(1)
	}
}

// junk are files of other systems that do not belong in a package.
func isJunk(name string) bool {
	base := filepath.Base(name)
	return base == ".DS_Store" || base == "Thumbs.db" || base == "desktop.ini" ||
		strings.HasPrefix(base, "._")
}

// entry is a file of the package: its name in the zip, and its content
// once ready (a compressed sample goes to a temporary file).
type entry struct {
	name    string
	src     string
	tmp     string
	isReady chan struct{}
	err     error
}

func pack(dir, out, title string, odfs []string, jobs int) error {
	if _, err := exec.LookPath("wavpack"); err != nil {
		return errors.New("the wavpack command is needed (apt install wavpack)")
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || isJunk(path) {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(odfs) == 0 {
		for _, f := range files {
			if !strings.Contains(f, "/") && strings.HasSuffix(strings.ToLower(f), ".organ") {
				odfs = append(odfs, f)
			}
		}
	}
	if len(odfs) == 0 {
		return errors.New("no organ definition (.organ) in " + dir)
	}

	tmpDir, err := os.MkdirTemp(filepath.Dir(out), ".bourdon-pack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	// compress in parallel, write in order as each is ready
	entries := make([]*entry, len(files))
	work := make(chan *entry)
	for i, f := range files {
		entries[i] = &entry{name: f, src: filepath.Join(dir, filepath.FromSlash(f)), isReady: make(chan struct{})}
	}
	var compressed, stored, kept atomic.Int64
	var wg sync.WaitGroup
	for range max(1, jobs) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for e := range work {
				isWav, err := isPlainWave(e.src)
				if err == nil && isWav {
					e.tmp = filepath.Join(tmpDir, fmt.Sprintf("%d.wv", compressed.Add(1)))
					cmd := exec.Command("wavpack", "-q", "-y", "-hh", "-x", e.src, "-o", e.tmp)
					if msg, cerr := cmd.CombinedOutput(); cerr != nil {
						// a WAV wavpack does not take (an unusual header):
						// GrandOrgue reads it as it is
						os.Remove(e.tmp)
						e.tmp = ""
						kept.Add(1)
						if kept.Load() <= 3 {
							fmt.Fprintf(os.Stderr, "\nkept as WAV: %s (%s)\n", e.name,
								strings.TrimSpace(strings.Split(string(bytes.TrimSpace(msg)), "\n")[0]))
						}
					}
				} else if err == nil {
					stored.Add(1)
				}
				e.err = err
				close(e.isReady)
			}
		}()
	}
	go func() {
		for _, e := range entries {
			work <- e
		}
		close(work)
	}()

	f, err := os.Create(out + ".part")
	if err != nil {
		return err
	}
	defer os.Remove(out + ".part")
	w := zip.NewWriter(f)
	start := time.Now()
	var written int64
	for i, e := range entries {
		<-e.isReady
		if e.err != nil {
			f.Close()
			return e.err
		}
		path := e.src
		if e.tmp != "" {
			path = e.tmp
		}
		n, err := store(w, e.name, path)
		if err != nil {
			f.Close()
			return err
		}
		written += n
		if e.tmp != "" {
			os.Remove(e.tmp)
		}
		if i%200 == 0 || i == len(entries)-1 {
			fmt.Fprintf(os.Stderr, "\r%d/%d files, %d MB, %v", i+1, len(entries), written>>20,
				time.Since(start).Round(time.Second))
		}
	}
	fmt.Fprintln(os.Stderr)
	wg.Wait()

	index, err := packageIndex(dir, title, odfs)
	if err != nil {
		f.Close()
		return err
	}
	if err := storeBytes(w, "organindex.ini", index); err != nil {
		f.Close()
		return err
	}
	if err := w.Close(); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%d samples compressed, %d kept as WAV, %d other files stored\n",
		compressed.Load()-kept.Load(), kept.Load(), stored.Load())
	return os.Rename(out+".part", out)
}

// isPlainWave tells a RIFF WAVE file (to compress) from anything else.
func isPlainWave(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return false, nil
	}
	return string(head[0:4]) == "RIFF" && string(head[8:12]) == "WAVE", nil
}

// storeBytes writes an entry as GrandOrgue reads it (GOArchiveReader):
// stored, with its CRC and sizes in the local header as in the central
// directory (no data descriptor), no time.
func storeBytes(w *zip.Writer, name string, data []byte) error {
	dst, err := w.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store,
		CRC32: crc32.ChecksumIEEE(data), CompressedSize64: uint64(len(data)),
		UncompressedSize64: uint64(len(data))})
	if err != nil {
		return err
	}
	_, err = dst.Write(data)
	return err
}

func store(w *zip.Writer, name, path string) (int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return int64(len(data)), storeBytes(w, name, data)
}

// packageIndex is organindex.ini: the title and each organ with what the
// organ list shows of it, from the [Organ] group of its definition.
func packageIndex(dir, title string, odfs []string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\uFEFF")
	fmt.Fprintf(&b, "[General]\nDependencyCount=0\nOrganCount=%d\nTitle=%s\n", len(odfs), title)
	for i, odf := range odfs {
		values, err := organGroup(filepath.Join(dir, filepath.FromSlash(odf)))
		if err != nil {
			return nil, err
		}
		if values["ChurchName"] == "" {
			return nil, fmt.Errorf("%s: no ChurchName in [Organ]", odf)
		}
		fmt.Fprintf(&b, "[Organ%03d]\nChurchName=%s\nFilename=%s\nOrganBuilder=%s\nRecordingDetails=%s\n",
			i+1, values["ChurchName"], strings.ReplaceAll(odf, "/", "\\"),
			values["OrganBuilder"], values["RecordingDetails"])
	}
	return b.Bytes(), nil
}

func organGroup(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	values := map[string]string{}
	inOrgan := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\uFEFF"))
		if strings.HasPrefix(line, "[") {
			inOrgan = line == "[Organ]"
			continue
		}
		if k, v, ok := strings.Cut(line, "="); inOrgan && ok {
			values[k] = v
		}
	}
	return values, sc.Err()
}
