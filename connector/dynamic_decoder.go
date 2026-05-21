package connector

import (
	"io"
	"sync/atomic"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

// DynamicDecoder は currentEnc の値に応じて UTF-8 / SJIS を切り替えてデコードする Reader。
// Telnet / SSH の両方で利用可能。
type DynamicDecoder struct {
	src        io.Reader
	currentEnc *atomic.Value
	buf        []byte
}

func NewDynamicDecoder(src io.Reader, currentEnc *atomic.Value) *DynamicDecoder {
	return &DynamicDecoder{
		src:        src,
		currentEnc: currentEnc,
		buf:        make([]byte, 4096),
	}
}

func (d *DynamicDecoder) Read(p []byte) (int, error) {
	n, err := d.src.Read(d.buf)
	if n == 0 {
		return 0, err
	}

	enc := d.currentEnc.Load().(string)

	switch enc {
	case "sjis":
		decoded, _, decErr := transform.Bytes(japanese.ShiftJIS.NewDecoder(), d.buf[:n])
		if decErr != nil {
			return copy(p, d.buf[:n]), err
		}
		return copy(p, decoded), err

	default: // utf8
		return copy(p, d.buf[:n]), err
	}
}
