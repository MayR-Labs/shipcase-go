package icons

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestFor(t *testing.T) {
	file := filepath.Join(t.TempDir(), "icon.png")
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 600, 600)))
	os.WriteFile(file, b.Bytes(), 0o600)

	ico, err := For("windows", file)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	n := int(le.Uint16(ico[4:]))
	for i := range n {
		e := ico[6+16*i:]
		at, size := le.Uint32(e[12:]), le.Uint32(e[8:])
		c, err := png.DecodeConfig(bytes.NewReader(ico[at : at+size]))
		if err != nil || byte(c.Width) != e[0] {
			t.Errorf("picture %d: %+v, %v", i, c, err)
		}
	}
	if n != 4 {
		t.Errorf("%d pictures", n)
	}
	if b, err := For("linux", file); err != nil {
		t.Error(err)
	} else if c, err := png.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width != 256 {
		t.Errorf("%+v, %v", c, err)
	}
	if b, err := For("darwin", file); err != nil || string(b[:4]) != "icns" || int(binary.BigEndian.Uint32(b[4:])) != len(b) {
		t.Errorf("the Mac icon is wrong: %v", err)
	}
	os.WriteFile(file, []byte("text"), 0o600)
	if _, err := For("linux", file); err == nil {
		t.Error("text was fine as an icon")
	}
}
