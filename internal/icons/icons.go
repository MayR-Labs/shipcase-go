// Package icons turns a picture into the icon that each system wants
package icons

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"

	"golang.org/x/image/draw"
)

// For makes the icon of an app for a system: ICNS for Macs, ICO for Windows and
// PNG for Linux. The picture is a square PNG file.
func For(system, file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	from, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	switch system {
	case "darwin":
		return icns(from)
	case "windows":
		return ico(from)
	}
	return scaled(from, 256)
}

func scaled(from image.Image, size int) ([]byte, error) {
	to := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(to, to.Bounds(), from, from.Bounds(), draw.Src, nil)
	var b bytes.Buffer
	err := png.Encode(&b, to)
	return b.Bytes(), err
}

// icns has the sizes that the picture is large enough for
func icns(from image.Image) ([]byte, error) {
	var list []byte
	for _, s := range []struct {
		kind string
		size int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}} {
		if s.size > from.Bounds().Dx() {
			break
		}
		b, err := scaled(from, s.size)
		if err != nil {
			return nil, err
		}
		list = binary.BigEndian.AppendUint32(append(list, s.kind...), uint32(8+len(b)))
		list = append(list, b...)
	}
	return append(binary.BigEndian.AppendUint32([]byte("icns"), uint32(8+len(list))), list...), nil
}

// ico has PNG pictures inside, which Windows reads since Vista
func ico(from image.Image) ([]byte, error) {
	sizes := []int{16, 32, 48, 256}
	le := binary.LittleEndian
	head := le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), uint16(len(sizes)))
	var list []byte
	for _, size := range sizes {
		b, err := scaled(from, size)
		if err != nil {
			return nil, err
		}
		head = append(head, byte(size), byte(size), 0, 0) // 256 is written as 0
		head = le.AppendUint16(le.AppendUint16(head, 1), 32)
		head = le.AppendUint32(le.AppendUint32(head, uint32(len(b))), uint32(6+16*len(sizes)+len(list)))
		list = append(list, b...)
	}
	return append(head, list...), nil
}
