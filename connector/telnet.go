package connector

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func ConnectTelnet(t *Target) error {
	// --- Raw モード ---
	rawState, err := EnableRawMode()
	if err != nil {
		return err
	}
	defer RestoreRawMode(rawState)

	// --- 接続 ---
	addr := net.JoinHostPort(t.Host, t.Port)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	// --- 1. 接続直後に WILL NAWS を送る ---
	conn.Write([]byte{IAC, WILL, NAWS})

	// --- 2. IACReader（受信専用） ---
	iac := NewIACReader(conn, conn)

	// --- 3. 初期サイズ設定＆NAWS 送信 ---
	cols, rows, _ := GetWindowSize()
	iac.SetWindowSize(cols, rows)
	iac.SendNAWS()

	// --- 4. リサイズポーリング ---
	go func() {
		prevCols, prevRows := cols, rows
		for {
			time.Sleep(200 * time.Millisecond)
			c, r, _ := GetWindowSize()
			if c != prevCols || r != prevRows {
				iac.SetWindowSize(c, r)
				iac.SendNAWS()
				prevCols, prevRows = c, r
			}
		}
	}()

	// --- 5. エンコーディング設定 ---
	var currentEnc atomic.Value
	if t.Encoding == "" {
		currentEnc.Store("auto")
	} else {
		currentEnc.Store(strings.ToLower(t.Encoding))
	}

	var pauseRecv atomic.Bool

	// --- 6. 自動判別用に最初のバッファを読む ---
	var firstBuf bytes.Buffer
	tmp := make([]byte, 512)
	n, _ := iac.Read(tmp)
	if n > 0 {
		firstBuf.Write(tmp[:n])
	}

	enc := currentEnc.Load().(string)
	if enc == "auto" {
		buf := firstBuf.Bytes()
		idx := firstNonASCII(buf)

		if idx >= 0 {
			if isUTF8LeadByte(buf[idx]) {
				enc = "utf8"
			} else {
				enc = "sjis"
			}
		} else {
			enc = "utf8"
			host := strings.ToLower(t.Host)
			if strings.Contains(host, ".ad.jp") ||
				strings.Contains(host, "yamaha") ||
				strings.Contains(host, "nvr") ||
				strings.Contains(host, "rtx") {
				enc = "sjis"
			}
		}
		currentEnc.Store(enc)
	}

	// --- 7. 受信ストリーム構築 ---
	var baseRecv io.Reader = iac
	if firstBuf.Len() > 0 {
		baseRecv = io.MultiReader(bytes.NewReader(firstBuf.Bytes()), iac)
	}

	decoder := NewDynamicDecoder(baseRecv, &currentEnc)

	// --- 8. 受信 goroutine（だけを待つ） ---
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		recvLoop(decoder, &pauseRecv) // ここは EOF / エラーで必ず return する実装にしておく
	}()

	// --- 9. 送信 goroutine（待たない） ---
	go func() {
		sendReader := bufio.NewReader(os.Stdin)

		for {
			b, err := sendReader.ReadByte()
			if err != nil {
				// stdin が閉じた / エラー → ループ終了
				return
			}

			// Ctrl+T → コマンドモード
			if b == 0x1D {
				pauseRecv.Store(true)
				handleCommandMode(sendReader, &currentEnc)
				pauseRecv.Store(false)
				continue
			}

			// Enter → CRLF
			if b == '\r' {
				if _, err := conn.Write([]byte{'\r', '\n'}); err != nil {
					return
				}
				continue
			}

			// ESC → 特殊キーの可能性
			if b == 0x1b {
				seq, err := readEscapeSequence(sendReader)
				if err == nil {
					conn.Write(seq)
					continue
				}
				// 読み取り失敗したら ESC だけ送る
				conn.Write([]byte{0x1b})
				continue
			}

			sendWriter := buildSendWriter(conn, &currentEnc)
			if _, err := sendWriter.Write([]byte{b}); err != nil {
				// 接続が切れていればここでエラーになるので終了
				return
			}
		}
	}()

	// --- 10. 「受信が終わる」のだけを待つ → そこで終了 ---
	wg.Wait()
	return nil
}
