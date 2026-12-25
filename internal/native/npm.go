package native

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var registry = "https://registry.npmjs.org"

var exact = regexp.MustCompile(`^\d+\.\d+\.\d+[\w.+-]*$`)

// fetch downloads a package from npm, or finds the copy from before
func (a *Adapter) fetch(ctx context.Context, name, version string) (string, *manifest, error) {
	if !exact.MatchString(version) {
		return "", nil, fmt.Errorf("%s has no exact version (%q)", name, version)
	}
	dir := a.dir(name, version)
	read := func() (string, *manifest, error) {
		b, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return "", nil, err
		}
		m := &manifest{}
		return dir, m, json.Unmarshal(b, m)
	}
	if _, err := os.Stat(dir); err == nil {
		return read()
	}
	m := &manifest{}
	err := get(ctx, registry+"/"+url.PathEscape(name)+"/"+version, func(r io.Reader) error { return json.NewDecoder(r).Decode(m) })
	if err != nil {
		return "", nil, fmt.Errorf("%s %s could not be found on npm: %w", name, version, err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".download-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(tmp)
	archive, out := filepath.Join(tmp, "archive"), filepath.Join(tmp, "out")
	h := sha512.New()
	err = get(ctx, m.Dist.Tarball, func(r io.Reader) error {
		f, err := os.Create(archive)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := io.Copy(io.MultiWriter(f, h), r); err != nil {
			return err
		}
		return f.Close()
	})
	if err != nil {
		return "", nil, err
	}
	if want := "sha512-" + base64.StdEncoding.EncodeToString(h.Sum(nil)); !strings.Contains(m.Dist.Integrity, want) {
		return "", nil, fmt.Errorf("%s %s was damaged on the way. Try again", name, version)
	}
	if err := untar(archive, out); err != nil {
		return "", nil, fmt.Errorf("%s %s: %w", name, version, err)
	}
	if err := os.Rename(out, dir); err != nil {
		if _, e := os.Stat(dir); e != nil { // another shipcase may have been faster
			return "", nil, err
		}
	}
	return read()
}

func get(ctx context.Context, url string, use func(io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, res.Status)
	}
	return use(res.Body)
}

// untar unpacks a package without its outer folder
func untar(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		_, name, ok := strings.Cut(h.Name, "/")
		if h.Typeflag != tar.TypeReg || !ok || name == "" {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("%q is outside the package", h.Name)
		}
		to := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(h.Mode).Perm()|0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, r)
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
}
