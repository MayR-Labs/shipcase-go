// Package noderuntime gets the Node program for any target from nodejs.org
package noderuntime

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/fetch"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

var dist = "https://nodejs.org/dist"

// Runtime is a Node program on disk, with its licence, which has to go with it
type Runtime struct{ Node, License string }

// Local is the version of Node on this computer, such as v24.1.0
func Local(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "node", "--version").Output()
	if err != nil {
		return "", errors.New("Node.js was not found on this computer. It is needed to build the app")
	}
	return strings.TrimSpace(string(out)), nil
}

var full = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// Resolve turns 24 or 24.1 into the newest release that starts with it
func Resolve(ctx context.Context, want string) (string, error) {
	want = "v" + strings.TrimPrefix(want, "v")
	if full.MatchString(want) {
		return want, nil
	}
	body, err := fetch.Open(ctx, dist+"/index.json")
	if err != nil {
		return "", err
	}
	defer body.Close()
	var all []struct{ Version string }
	if err := json.NewDecoder(body).Decode(&all); err != nil {
		return "", err
	}
	for _, r := range all { // newest first
		if strings.HasPrefix(r.Version, want+".") {
			return r.Version, nil
		}
	}
	return "", fmt.Errorf("there is no Node %s", want)
}

// Get downloads Node for a target, or finds the copy it downloaded before
func Get(ctx context.Context, cache, version string, t target.Target) (*Runtime, error) {
	dir := filepath.Join(cache, "node", version, t.String())
	r := &Runtime{Node: filepath.Join(dir, "node"+t.Ext()), License: filepath.Join(dir, "LICENSE")}
	if _, err := os.Stat(dir); err == nil {
		return r, nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".download-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	system, ext, inside := t.OS, ".tar.gz", "bin/node"
	if t.OS == "windows" {
		system, ext, inside = "win", ".zip", "node.exe"
	}
	name := "node-" + version + "-" + system + "-" + t.NodeArch()
	want, err := fetch.Checksum(ctx, dist+"/"+version+"/SHASUMS256.txt", name+ext)
	if err != nil {
		return nil, fmt.Errorf("Node %s could not be found: %w", version, err)
	}
	if want == "" {
		return nil, fmt.Errorf("Node %s has no %s", version, name+ext)
	}
	archive := filepath.Join(tmp, "archive")
	if err := fetch.File(ctx, dist+"/"+version+"/"+name+ext, archive, want); err != nil {
		return nil, err
	}
	out := filepath.Join(tmp, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		return nil, err
	}
	files := map[string]string{
		name + "/" + inside:    filepath.Join(out, filepath.Base(r.Node)),
		name + "/" + "LICENSE": filepath.Join(out, "LICENSE"),
	}
	extract := untar
	if ext == ".zip" {
		extract = unzip
	}
	if err := extract(archive, files); err != nil {
		return nil, fmt.Errorf("Node %s for %s: %w", version, t, err)
	}
	if err := os.Rename(out, dir); err != nil {
		if _, e := os.Stat(dir); e != nil { // another shipcase may have been faster
			return nil, err
		}
	}
	return r, nil
}

func save(to string, from io.Reader) error {
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, from); err != nil {
		return err
	}
	return f.Close()
}

// untar takes the named files out of an archive
func untar(archive string, files map[string]string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	left := len(files)
	for r := tar.NewReader(z); left > 0; {
		h, err := r.Next()
		if err != nil {
			return fmt.Errorf("the archive is missing a file: %w", err)
		}
		if to, ok := files[path.Clean(h.Name)]; ok {
			if err := save(to, r); err != nil {
				return err
			}
			left--
		}
	}
	return nil
}

func unzip(archive string, files map[string]string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for name, to := range files {
		f, err := z.Open(name)
		if err != nil {
			return err
		}
		err = save(to, f)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
