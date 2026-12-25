// Package files is the set of files that goes into a packed app. It points at
// files on disk, so an app is changed for a target without copying it.
package files

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// File is one entry: a file on disk, some bytes, or a link to a folder
type File struct {
	Path string // on disk
	Data []byte // used if Path is empty
	Link string // where a link points, from the folder it is in
	Exec bool
}

// Read returns what is in the file
func (f File) Read() ([]byte, error) {
	if f.Path != "" {
		return os.ReadFile(f.Path)
	}
	return f.Data, nil
}

// Set is files by their path in the app, with forward slashes
type Set map[string]File

// AddDir adds everything under a folder on disk. Links that stay inside
// become links to folders, and anything else they point at is copied.
func (s Set) AddDir(dir, at string) error {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	return s.add(root, root, at, nil)
}

func (s Set) add(root, dir, at string, seen []string) error {
	if slices.Contains(seen, dir) {
		return fmt.Errorf("%s has a link that leads back to itself", dir)
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := path.Join(at, filepath.ToSlash(rel))
		if d.IsDir() {
			return nil
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			s[name] = File{Path: p, Exec: info.Mode()&0o100 != 0}
			return nil
		}
		// On Windows a junction is not marked as a link
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			return nil
		}
		to, err := filepath.EvalSymlinks(p)
		if err != nil {
			return nil // it leads nowhere, so nothing can be using it
		}
		info, err := os.Stat(to)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			s[name] = File{Path: to, Exec: info.Mode()&0o100 != 0}
			return nil
		}
		if in, err := filepath.Rel(root, to); err == nil && filepath.IsLocal(in) && len(seen) == 0 {
			link, err := filepath.Rel(filepath.Dir(p), to)
			if err != nil {
				return err
			}
			s[name] = File{Link: filepath.ToSlash(link)}
			return nil
		}
		return s.add(root, to, name, append(seen, dir))
	})
}

// Resolve follows links in the folders of a path
func (s Set) Resolve(name string) string {
	for range 40 {
		again := false
		for i, c := range name + "/" {
			if c != '/' {
				continue
			}
			if f, ok := s[name[:i]]; ok && f.Link != "" {
				name = path.Join(path.Dir(name[:i]), f.Link, name[i:])
				again = true
				break
			}
		}
		if !again {
			break
		}
	}
	return name
}

// Remove takes out a file, or a folder with everything in it
func (s Set) Remove(name string) {
	maps.DeleteFunc(s, func(k string, _ File) bool { return k == name || strings.HasPrefix(k, name+"/") })
}

// Shorten gives the folders of pnpm, Yarn and Bun short names. Theirs can be
// over 100 letters, and Windows has trouble with paths over 260. Packages are
// only reached through links, which are changed to match.
func (s Set) Shorten() {
	short := func(name string) string {
		parts := strings.Split(name, "/")
		for i := 1; i < len(parts); i++ {
			if slices.Contains([]string{".pnpm", ".store", ".bun"}, parts[i-1]) && len(parts[i]) > 12 {
				parts[i] = fmt.Sprintf("%x", sha256.Sum256([]byte(parts[i])))[:12]
			}
		}
		return strings.Join(parts, "/")
	}
	for name, f := range maps.Clone(s) {
		delete(s, name)
		at := short(name)
		if f.Link != "" {
			to := short(path.Join(path.Dir(name), f.Link))
			link, err := filepath.Rel(filepath.FromSlash(path.Dir(at)), filepath.FromSlash(to))
			if err != nil {
				panic(err) // both start at the same folder
			}
			f.Link = filepath.ToSlash(link)
		}
		s[at] = f
	}
}

// Names lists the paths in order
func (s Set) Names() []string { return slices.Sorted(maps.Keys(s)) }

// Pack writes everything as a compressed archive. The same files always give
// the same bytes.
func (s Set) Pack(w io.Writer) error {
	z, err := zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return err
	}
	t := tar.NewWriter(z)
	for _, name := range s.Names() {
		if err := s.write(t, name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := t.Close(); err != nil {
		return err
	}
	return z.Close()
}

func (s Set) write(t *tar.Writer, name string) error {
	f := s[name]
	h := &tar.Header{Name: name, Mode: 0o600, Typeflag: tar.TypeReg}
	if f.Exec {
		h.Mode = 0o700
	}
	if f.Link != "" {
		h.Typeflag, h.Linkname = tar.TypeSymlink, f.Link
		return t.WriteHeader(h)
	}
	var from io.Reader = bytes.NewReader(f.Data)
	h.Size = int64(len(f.Data))
	if f.Path != "" {
		file, err := os.Open(f.Path)
		if err != nil {
			return err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return err
		}
		from, h.Size = file, info.Size()
	}
	if err := t.WriteHeader(h); err != nil {
		return err
	}
	_, err := io.Copy(t, from)
	return err
}
