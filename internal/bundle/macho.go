package bundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

// Macs with Apple's own processors refuse programs without a signature. This
// writes an "ad hoc" one, which needs no Apple account: it names nobody, and
// only proves the file is whole. The app has to be covered by the signature,
// so it goes at the end of the __LINKEDIT segment, just before it.
//
// The layout follows Go's cmd/internal/codesign and Apple's cs_blobs.h.

const (
	lcSegment64     = 0x19
	lcCodeSignature = 0x1d
	pageSize        = 4096
	directorySize   = 88 // a CodeDirectory, version 0x20400
	blobHeaderSize  = 12 + 8
	sealSize        = 8 + 12          // one more blob, with no requirements
	sealHashes      = 3 * sha256.Size // the requirements, and the two files
)

func isMachO(b []byte) bool {
	return len(b) > 32 && binary.LittleEndian.Uint32(b) == 0xfeedfacf
}

// machO holds where things are in a program's header
type machO struct {
	linkedit, sig      int // load commands; sig is 0 if it is not signed
	textAt, textSize   uint64
	commandsEnd, first int // the end of the load commands, and of the room for them
}

func parseMachO(b []byte) (machO, error) {
	le := binary.LittleEndian
	h := machO{first: len(b)}
	bad := errors.New("this Mac program can't be read")
	at := 32
	for range le.Uint32(b[16:]) {
		if at+8 > len(b) {
			return h, bad
		}
		size := int(le.Uint32(b[at+4:]))
		if size < 8 || at+size > len(b) {
			return h, bad
		}
		switch le.Uint32(b[at:]) {
		case lcSegment64:
			if size < 72 {
				return h, bad
			}
			switch string(bytes.TrimRight(b[at+8:at+24], "\x00")) {
			case "__LINKEDIT":
				h.linkedit = at
			case "__TEXT":
				h.textAt, h.textSize = le.Uint64(b[at+40:]), le.Uint64(b[at+48:])
				for s := at + 72; s+80 <= at+size; s += 80 {
					if off := int(le.Uint32(b[s+48:])); off > 0 {
						h.first = min(h.first, off)
					}
				}
			}
		case lcCodeSignature:
			h.sig = at
		}
		at += size
	}
	h.commandsEnd = at
	if h.linkedit == 0 {
		return h, bad
	}
	return h, nil
}

// Seal is what the signature of a program in an app's folder covers besides
// the program: two files of that folder
type Seal struct {
	ID              string
	Info, Resources []byte // Info.plist and CodeResources
}

// signer writes a program and collects the hash of each page for the signature
type signer struct {
	out    io.Writer
	page   []byte
	hashes []byte
	size   int64 // where the signature goes
	wrote  int64
	id     string
	seal   *Seal // nil for a program by itself
	head   machO
}

// newSigner prepares a launcher that will be followed by extra bytes. It
// returns the launcher to write, with its header changed to match.
func newSigner(out io.Writer, launcher []byte, extra int64, id string, seal *Seal) (*signer, []byte, error) {
	le := binary.LittleEndian
	h, err := parseMachO(launcher)
	if err != nil {
		return nil, nil, err
	}
	b := bytes.Clone(launcher)
	if h.sig != 0 {
		b = b[:le.Uint32(b[h.sig+8:])] // the old signature is at the end
	} else {
		h.sig = h.commandsEnd
		if h.sig+16 > h.first {
			return nil, nil, errors.New("the launcher has no room for a signature")
		}
		le.PutUint32(b[h.sig:], lcCodeSignature)
		le.PutUint32(b[h.sig+4:], 16)
		le.PutUint32(b[16:], le.Uint32(b[16:])+1)
		le.PutUint32(b[20:], le.Uint32(b[20:])+16)
	}
	b = append(b, make([]byte, -len(b)&15)...)

	if seal != nil {
		id = seal.ID
	}
	s := &signer{out: out, id: id, seal: seal, head: h, size: int64(len(b)) + extra}
	if s.size > 1<<32-1<<26 {
		return nil, nil, errors.New("the app is too large for a Mac program. The most is 4 GB")
	}
	total := uint64(s.size) + uint64(s.signatureSize())
	linkedit := total - le.Uint64(b[h.linkedit+40:])
	le.PutUint64(b[h.linkedit+32:], (linkedit+0x3fff)&^0x3fff)
	le.PutUint64(b[h.linkedit+48:], linkedit)
	le.PutUint32(b[h.sig+8:], uint32(s.size))
	le.PutUint32(b[h.sig+12:], uint32(s.signatureSize()))
	return s, b, nil
}

func (s *signer) pages() int64 { return (s.size + pageSize - 1) / pageSize }

func (s *signer) signatureSize() int64 {
	n := blobHeaderSize + directorySize + int64(len(s.id)) + 1 + s.pages()*sha256.Size
	if s.seal != nil {
		n += sealSize + sealHashes
	}
	return n
}

func (s *signer) Write(p []byte) (int, error) {
	n, err := s.out.Write(p)
	s.wrote += int64(n)
	for q := p[:n]; len(q) > 0; {
		k := min(len(q), pageSize-len(s.page))
		s.page = append(s.page, q[:k]...)
		if q = q[k:]; len(s.page) == pageSize {
			s.hashPage()
		}
	}
	return n, err
}

func (s *signer) hashPage() {
	sum := sha256.Sum256(s.page)
	s.hashes = append(s.hashes, sum[:]...)
	s.page = s.page[:0]
}

// finish writes the signature
func (s *signer) finish() error {
	if s.wrote != s.size {
		return errors.New("the app changed while it was being packed")
	}
	if len(s.page) > 0 {
		s.hashPage()
	}
	be := binary.BigEndian
	hashesAt := directorySize + len(s.id) + 1
	total := uint32(s.signatureSize())
	directory, special := total-blobHeaderSize, []byte(nil)
	needs := be.AppendUint32(be.AppendUint32(be.AppendUint32(nil, 0xfade0c01), 12), 0) // requirements: none
	if s.seal != nil {
		directory -= sealSize
		for _, x := range [][]byte{s.seal.Resources, needs, s.seal.Info} {
			sum := sha256.Sum256(x)
			special = append(special, sum[:]...)
		}
		hashesAt += len(special)
	}
	var b []byte
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			b = be.AppendUint32(b, v)
		}
	}
	if s.seal == nil {
		u32(0xfade0cc0, total, 1) // one blob
		u32(0, blobHeaderSize)    // which is a code directory
	} else {
		u32(0xfade0cc0, total, 2)
		u32(0, blobHeaderSize+8)
		u32(2, blobHeaderSize+8+directory) // and the requirements
	}
	u32(0xfade0c02, directory, 0x20400, 2)                                                    // flags: ad hoc
	u32(uint32(hashesAt), directorySize, uint32(len(special)/sha256.Size), uint32(s.pages())) // hashes, name, special hashes, pages
	u32(uint32(s.size))                                                                       // how much is signed
	b = append(b, sha256.Size, 2, 0, 12)                                                      // SHA-256, pages of 1<<12
	u32(0, 0, 0, 0)                                                                           // nothing for spare, scatter, team and spare
	b = be.AppendUint64(b, 0)                                                                 // 64-bit size, not needed
	b = be.AppendUint64(b, s.head.textAt)                                                     // the part that is code
	b = be.AppendUint64(b, s.head.textSize)                                                   //
	b = be.AppendUint64(b, 1)                                                                 // a main program
	b = append(append(b, s.id...), 0)
	b = append(append(b, special...), s.hashes...)
	if s.seal != nil {
		b = append(b, needs...)
	}
	_, err := s.out.Write(b)
	return err
}

// SignMac signs a Mac program that belongs to an app's folder
func SignMac(program []byte, seal *Seal) ([]byte, error) {
	var b bytes.Buffer
	s, head, err := newSigner(&b, program, 0, "", seal)
	if err != nil {
		return nil, err
	}
	if _, err := s.Write(head); err != nil {
		return nil, err
	}
	err = s.finish()
	return b.Bytes(), err
}
