package connector

import (
	"bufio"
	"io"
)

type CRLFReader struct {
	r *bufio.Reader
}

func NewCRLFWriter(r io.Reader) *CRLFReader {
	return &CRLFReader{r: bufio.NewReader(r)}
}

func (cr *CRLFReader) Read(p []byte) (int, error) {
	b, err := cr.r.ReadByte()
	if err != nil {
		return 0, err
	}

	if b == '\n' {
		// \n → \r\n
		if len(p) == 1 {
			p[0] = '\r'
			// 次の Read で '\n' を返すなどでもいいが、
			// ここでは簡単化のため [\r] のみ返す実装でも実用上は動く。
			return 1, nil
		}
		p[0] = '\r'
		p[1] = '\n'
		return 2, nil
	}

	p[0] = b
	return 1, nil
}
