package connector

import (
	"io"
)

const (
	IAC  = 255
	DONT = 254
	DO   = 253
	WONT = 252
	WILL = 251
	SB   = 250
	SE   = 240

	ECHO  = 1
	SGA   = 3
	TTYPE = 24
	NAWS  = 31
)

type IACReader struct {
	r   io.Reader
	w   io.Writer
	buf []byte

	cols int
	rows int
}

func NewIACReader(r io.Reader, w io.Writer) *IACReader {
	return &IACReader{
		r:    r,
		w:    w,
		cols: 80,
		rows: 24,
	}
}

func (ir *IACReader) SetWindowSize(cols, rows int) {
	ir.cols = cols
	ir.rows = rows
}

func (ir *IACReader) Read(p []byte) (int, error) {
	tmp := make([]byte, len(p))
	n, err := ir.r.Read(tmp)
	if n == 0 {
		return 0, err
	}

	ir.buf = append(ir.buf, tmp[:n]...)

	out := make([]byte, 0, len(p))
	i := 0

	for i < len(ir.buf) {
		b := ir.buf[i]

		if b != IAC {
			out = append(out, b)
			i++
			continue
		}

		if i+1 >= len(ir.buf) {
			break
		}

		cmd := ir.buf[i+1]

		if cmd == IAC {
			out = append(out, IAC)
			i += 2
			continue
		}

		if cmd == WILL {
			if i+2 >= len(ir.buf) {
				break
			}
			opt := ir.buf[i+2]

			switch opt {
			case ECHO, SGA, TTYPE, NAWS:
				ir.w.Write([]byte{IAC, DO, opt})
			default:
				ir.w.Write([]byte{IAC, DONT, opt})
			}

			i += 3
			continue
		}

		if cmd == DO {
			if i+2 >= len(ir.buf) {
				break
			}
			opt := ir.buf[i+2]

			switch opt {
			case NAWS:
				// サーバが DO NAWS を送ってきた → こちらは WILL NAWS を返す
				ir.w.Write([]byte{IAC, WILL, NAWS})

				// そしてここで SB NAWS を送る（正しいタイミング）
				reply := []byte{
					IAC, SB, NAWS,
					byte(ir.cols >> 8), byte(ir.cols & 0xFF),
					byte(ir.rows >> 8), byte(ir.rows & 0xFF),
					IAC, SE,
				}
				ir.w.Write(reply)

			case ECHO, SGA, TTYPE:
				ir.w.Write([]byte{IAC, WILL, opt})

			default:
				ir.w.Write([]byte{IAC, WONT, opt})
			}

			i += 3
			continue
		}

		if cmd == SB {
			j := i + 2
			found := false
			for j+1 < len(ir.buf) {
				if ir.buf[j] == IAC && ir.buf[j+1] == SE {
					found = true
					break
				}
				j++
			}
			if !found {
				break
			}

			opt := ir.buf[i+2]

			switch opt {
			case TTYPE:
				reply := []byte{
					IAC, SB, TTYPE, 0,
					'x', 't', 'e', 'r', 'm', '-', '2', '5', '6', 'c', 'o', 'l', 'o', 'r',
					IAC, SE,
				}
				ir.w.Write(reply)

			case NAWS:
				reply := []byte{
					IAC, SB, NAWS,
					byte(ir.cols >> 8), byte(ir.cols & 0xFF),
					byte(ir.rows >> 8), byte(ir.rows & 0xFF),
					IAC, SE,
				}
				ir.w.Write(reply)
			}

			i = j + 2
			continue
		}

		i += 2
	}

	ir.buf = ir.buf[i:]
	copy(p, out)
	return len(out), nil
}

func (ir *IACReader) SendNAWS() {
	reply := []byte{
		IAC, SB, NAWS,
		byte(ir.cols >> 8), byte(ir.cols & 0xFF),
		byte(ir.rows >> 8), byte(ir.rows & 0xFF),
		IAC, SE,
	}
	ir.w.Write(reply)
}
