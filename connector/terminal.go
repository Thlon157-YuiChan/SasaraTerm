package connector

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/term"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

func EnableRawMode() (*term.State, error) {
	return term.MakeRaw(int(os.Stdin.Fd()))
}

func RestoreRawMode(state *term.State) {
	_ = term.Restore(int(os.Stdin.Fd()), state)
}

func GetWindowSize() (int, int, error) {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		return 80, 24, err
	}
	return w, h, nil
}

func recvLoop(dec io.Reader, pause *atomic.Bool) {
	buf := make([]byte, 4096)
	for {
		if pause.Load() {
			time.Sleep(10 * time.Millisecond)
			continue
		}

		n, err := dec.Read(buf)
		if n > 0 {
			os.Stdout.Write(buf[:n])
		}

		if err != nil {
			// ここが重要
			return
		}
	}
}

func buildSendWriter(conn net.Conn, currentEnc *atomic.Value) io.Writer {
	enc := currentEnc.Load().(string)
	switch enc {
	case "sjis":
		return transform.NewWriter(conn, japanese.ShiftJIS.NewEncoder())
	default:
		return conn
	}
}

func handleCommandMode(reader *bufio.Reader, currentEnc *atomic.Value) {
	fmt.Print("\r\n[command mode] > ")
	var buf []byte

	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}
		if b == '\r' {
			break
		}
		if b == 0x7f || b == 0x08 {
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
				fmt.Print("\b \b")
			}
			continue
		}
		buf = append(buf, b)
		fmt.Printf("%c", b)
	}

	line := strings.TrimSpace(string(buf))
	fmt.Print("\r\n")

	if strings.HasPrefix(line, ":encoding ") {
		enc := strings.TrimSpace(strings.TrimPrefix(line, ":encoding "))
		if enc == "utf8" || enc == "sjis" {
			currentEnc.Store(enc)
			fmt.Printf("encoding changed to %s\r\n", enc)
		} else {
			fmt.Printf("unknown encoding: %s\r\n", enc)
		}
		return
	}

	if line == ":status" {
		fmt.Printf("current encoding: %s\r\n", currentEnc.Load().(string))
		return
	}

	if line == ":size" {
		cols, rows, _ := GetWindowSize()
		fmt.Println("width: ", cols, " height: ", rows)
	}

	if line == ":quit" {
		fmt.Print("bye\r\n")
		os.Exit(0)
	}

	if line != "" {
		fmt.Printf("unknown command: %s\r\n", line)
	}
}

func firstNonASCII(b []byte) int {
	for i, c := range b {
		if c >= 0x80 {
			return i
		}
	}
	return -1
}

func isUTF8LeadByte(b byte) bool {
	return b >= 0xC2 && b <= 0xF4
}

func readEscapeSequence(r *bufio.Reader) ([]byte, error) {
	seq := []byte{0x1b}

	// 次のバイトを読む
	b, err := r.ReadByte()
	if err != nil {
		return seq, err
	}
	seq = append(seq, b)

	// Alt+Shift の場合 ESC ESC ... になる
	if b == 0x1b {
		// もう一つ ESC が来たので、その後を通常の ESC として読む
		sub, err := readEscapeSequence(r)
		if err == nil {
			return append(seq, sub...), nil
		}
		return seq, nil
	}

	// Alt+key → ESC + 単一バイト
	if b != '[' && b != 'O' {
		return seq, nil
	}

	// ESC [ ... の場合（矢印キー・Shift/Alt/Ctrl 拡張）
	if b == '[' {
		for {
			b2, err := r.ReadByte()
			if err != nil {
				return seq, err
			}
			seq = append(seq, b2)

			// 終端（A〜Z, ~）で終了
			if (b2 >= 'A' && b2 <= 'Z') || b2 == '~' {
				break
			}
		}
		return seq, nil
	}

	// ESC O ... の場合（F1〜F4）
	if b == 'O' {
		b2, err := r.ReadByte()
		if err != nil {
			return seq, err
		}
		seq = append(seq, b2)
		return seq, nil
	}

	return seq, nil
}
