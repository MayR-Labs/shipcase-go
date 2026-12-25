// Package bundle is the format of a packed app: a launcher program with the
// app's files behind it. shipcase writes it and the launcher reads it.
//
//	launcher | payload (tar, zstd) | manifest (JSON) | footer
//
// On a Mac the added parts are inside the program's last segment, followed by
// a signature. See macho.go.
package bundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// Folders inside the payload
const (
	AppDir     = "app"      // the built app
	NodeDir    = "node"     // the Node program, if it was included
	SupportDir = "shipcase" // our own scripts
	WindowDir  = "window"   // the program that shows the app in a window, if it has one
	Bootstrap  = SupportDir + "/bootstrap.cjs"
)

// Manifest says what is in a packed app and how to start it
type Manifest struct {
	Name      string            `json:"name"`
	Title     string            `json:"title,omitempty"` // what people see, if that is not the name
	Version   string            `json:"version"`
	Target    string            `json:"target"`
	Framework string            `json:"framework"`
	Shipcase  string            `json:"shipcase"`
	Hash      string            `json:"hash"`              // SHA-256 of the payload
	Server    string            `json:"server,omitempty"`  // the script to run, inside AppDir
	Dir       string            `json:"dir"`               // where it runs, inside AppDir
	Static    *Static           `json:"static,omitempty"`  // set if there is no script, only files for the browser
	Node      string            `json:"node,omitempty"`    // version of the Node inside, if any
	NodeMin   string            `json:"nodeMin,omitempty"` // oldest Node that works, if none is inside
	Bytecode  bool              `json:"bytecode,omitempty"`
	Host      string            `json:"host"`
	Port      int               `json:"port"`
	Open      bool              `json:"open,omitempty"`   // open the browser once it runs
	Window    string            `json:"window,omitempty"` // the program in the payload that shows the app in a window
	Env       map[string]string `json:"env,omitempty"`
	Persist   []string          `json:"persist,omitempty"` // folders in the app that outlive an update
	Install   *Install          `json:"install,omitempty"` // set if the program makes itself an app
}

// Static says how to serve an app that has no server of its own
type Static struct {
	Fallback string `json:"fallback,omitempty"` // the page for addresses without a file, which the browser then handles
}

// Install is what a program needs to make itself an app on somebody's computer
type Install struct {
	ID   string `json:"id"`
	Icon []byte `json:"icon,omitempty"` // in the format of the system
}

// ID names this exact build
func (m *Manifest) ID() string { return m.Hash[:min(12, len(m.Hash))] }

const footerSize = 32

var magic = []byte("SHIPCASE\x00\x00\x00\x00\x00\x00\x00\x01") // 16 bytes, and the last is the format

// Write makes a packed app at path. It fills in m.Hash. seal is nil, unless the
// program goes in the folder of a Mac app.
func Write(path string, launcher []byte, m *Manifest, payload io.ReadSeeker, seal *Seal) (err error) {
	h := sha256.New()
	size, err := io.Copy(h, payload)
	if err != nil {
		return err
	}
	if _, err := payload.Seek(0, io.SeekStart); err != nil {
		return err
	}
	m.Hash = hex.EncodeToString(h.Sum(nil))
	info, err := json.Marshal(m)
	if err != nil {
		return err
	}
	// Signatures start at a multiple of 16
	info = append(info, bytes.Repeat([]byte(" "), int(-(size+int64(len(info)))&15))...)
	footer := binary.LittleEndian.AppendUint64(nil, uint64(size))
	footer = binary.LittleEndian.AppendUint64(footer, uint64(len(info)))
	footer = append(footer, magic...)
	extra := size + int64(len(info)) + footerSize

	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	var out io.Writer = f
	finish := func() error { return nil }
	if isMachO(launcher) {
		s, head, err := newSigner(f, launcher, extra, m.Name, seal)
		if err != nil {
			return err
		}
		launcher, out, finish = head, s, s.finish
	}
	if _, err := out.Write(launcher); err != nil {
		return err
	}
	if _, err := io.Copy(out, payload); err != nil {
		return err
	}
	if _, err := out.Write(append(info, footer...)); err != nil {
		return err
	}
	return finish()
}

// Bundle is a packed app opened for reading
type Bundle struct {
	Manifest
	file *os.File
	at   int64
	size int64
}

// ErrNone means that a program has no app in it
var ErrNone = errors.New("there is no app in this program")

// Open reads the manifest of a packed app
func Open(path string) (*Bundle, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	b, err := read(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return b, nil
}

func read(f *os.File) (*Bundle, error) {
	end, err := contentEnd(f)
	if err != nil {
		return nil, err
	}
	// A Windows signature may have added a few zeros
	tail := make([]byte, min(end, footerSize+8))
	if _, err := f.ReadAt(tail, end-int64(len(tail))); err != nil {
		return nil, err
	}
	i := bytes.LastIndex(tail, magic)
	if i < 16 {
		return nil, ErrNone
	}
	size := int64(binary.LittleEndian.Uint64(tail[i-16:]))
	infoSize := int64(binary.LittleEndian.Uint64(tail[i-8:]))
	infoAt := end - int64(len(tail)) + int64(i) - 16 - infoSize
	if size < 0 || infoSize < 0 || infoSize > 16<<20 || infoAt-size < 0 {
		return nil, errors.New("this program is damaged. Get a new copy")
	}
	info := make([]byte, infoSize)
	if _, err := f.ReadAt(info, infoAt); err != nil {
		return nil, err
	}
	b := &Bundle{file: f, at: infoAt - size, size: size}
	if err := json.Unmarshal(info, &b.Manifest); err != nil {
		return nil, fmt.Errorf("this program is damaged. Get a new copy: %w", err)
	}
	return b, nil
}

// contentEnd is where the file ends, leaving out a signature
func contentEnd(f *os.File) (int64, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	head := make([]byte, min(st.Size(), 32<<10))
	if _, err := io.ReadFull(io.NewSectionReader(f, 0, st.Size()), head); err != nil {
		return 0, err
	}
	end := int64(0)
	if isMachO(head) {
		if h, err := parseMachO(head); err == nil && h.sig != 0 {
			end = int64(binary.LittleEndian.Uint32(head[h.sig+8:]))
		}
	} else {
		end = peSignature(head)
	}
	if end > 0 && end < st.Size() {
		return end, nil
	}
	return st.Size(), nil
}

// peSignature is where the signature of a Windows program starts, or 0
func peSignature(head []byte) int64 {
	le := binary.LittleEndian
	if len(head) < 64 || string(head[:2]) != "MZ" {
		return 0
	}
	opt := int64(le.Uint32(head[60:])) + 24
	// The fifth data directory of a 64-bit program
	if at := opt + 112 + 4*8; at+8 <= int64(len(head)) && le.Uint16(head[opt:]) == 0x20b {
		return int64(le.Uint32(head[at:]))
	}
	return 0
}

// Payload reads the packed files
func (b *Bundle) Payload() io.Reader { return io.NewSectionReader(b.file, b.at, b.size) }

func (b *Bundle) Close() error { return b.file.Close() }
