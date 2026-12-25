package launch

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/klauspost/compress/zstd"
)

const doneFile = ".complete"

// unpack puts the app's files in their folder, unless they are there already.
// The lock it returns keeps the folder from being removed while the app runs.
func unpack(b *bundle.Bundle, home string, log io.Writer) (dir string, held *os.File, err error) {
	versions := filepath.Join(home, "versions")
	if err := os.MkdirAll(versions, 0o700); err != nil {
		return "", nil, err
	}
	dir = filepath.Join(versions, b.ID())
	file, err := os.OpenFile(dir+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", nil, err
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	done := filepath.Join(dir, doneFile)
	for {
		if err = lock(file, false, true); err != nil {
			return "", nil, err
		}
		if _, e := os.Stat(done); e == nil {
			return dir, file, nil
		}
		// Unpack alone, then look again with the shared lock
		if err = unlock(file); err != nil {
			return "", nil, err
		}
		if err = lock(file, true, true); err != nil {
			return "", nil, err
		}
		if _, e := os.Stat(done); e != nil {
			fmt.Fprintf(log, "Setting up %s %s. This happens once for each version.\n", b.Name, b.Version)
			if err = os.RemoveAll(dir); err == nil {
				err = extract(b, dir)
			}
			if err != nil {
				return "", nil, fmt.Errorf("the app could not be set up in %s: %w", dir, err)
			}
			if err = os.WriteFile(done, nil, 0o600); err != nil {
				return "", nil, err
			}
		}
		if err = unlock(file); err != nil {
			return "", nil, err
		}
	}
}

func extract(b *bundle.Bundle, dir string) error {
	h := sha256.New()
	packed := io.TeeReader(b.Payload(), h)
	z, err := zstd.NewReader(packed, zstd.WithDecoderMaxMemory(1<<30))
	if err != nil {
		return err
	}
	defer z.Close()
	type link struct{ at, to string }
	var links []link
	for r := tar.NewReader(z); ; {
		e, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if !filepath.IsLocal(filepath.FromSlash(e.Name)) {
			return fmt.Errorf("%q is outside the app", e.Name)
		}
		at := filepath.Join(dir, filepath.FromSlash(e.Name))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			return err
		}
		if e.Typeflag == tar.TypeSymlink {
			to := path.Join(path.Dir(e.Name), e.Linkname)
			if path.IsAbs(e.Linkname) || !filepath.IsLocal(filepath.FromSlash(to)) {
				return fmt.Errorf("%q points outside the app", e.Name)
			}
			links = append(links, link{at, filepath.Join(dir, filepath.FromSlash(to))})
			continue
		}
		f, err := os.OpenFile(at, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(e.Mode).Perm()&0o700|0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
	if _, err := io.Copy(io.Discard, packed); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != b.Hash {
		return errors.New("this program is damaged. Get a new copy")
	}
	for _, l := range links {
		if err := linkDir(l.to, l.at); err != nil {
			return err
		}
	}
	return nil
}

// persist links folders of the app to the data folder, so that what the app
// writes there is still there after an update
func persist(app, data string, names []string) error {
	for _, name := range names {
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("%q is outside the app", name)
		}
		keep := filepath.Join(data, filepath.FromSlash(name))
		at := filepath.Join(app, filepath.FromSlash(name))
		if err := os.MkdirAll(keep, 0o700); err != nil {
			return err
		}
		if to, err := filepath.EvalSymlinks(at); err == nil {
			if want, err := filepath.EvalSymlinks(keep); err == nil && to == want {
				continue
			}
		}
		if err := os.RemoveAll(at); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			return err
		}
		if err := linkDir(keep, at); err != nil {
			return err
		}
	}
	return nil
}

// removeOld deletes the files of other versions that are not running
func removeOld(home, current string) {
	locks, _ := filepath.Glob(filepath.Join(home, "versions", "*.lock"))
	for _, name := range locks {
		dir := strings.TrimSuffix(name, ".lock")
		if dir == current {
			continue
		}
		f, err := os.OpenFile(name, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		idle := lock(f, true, false) == nil
		if idle {
			// Without this, a removal that stops halfway would look complete
			os.Remove(filepath.Join(dir, doneFile))
			idle = os.RemoveAll(dir) == nil
		}
		f.Close()
		if idle {
			os.Remove(name)
		}
	}
}
