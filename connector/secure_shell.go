package connector

import (
	"bufio"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

func ConnectSSH(t *Target) error {
	// --- Raw モード ---
	rawState, err := EnableRawMode()
	if err != nil {
		return err
	}
	defer RestoreRawMode(rawState)

	// --- SSH 接続 ---
	config := &ssh.ClientConfig{
		User: t.User,
		Auth: []ssh.AuthMethod{
			ssh.Password(t.Password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	addr := net.JoinHostPort(t.Host, t.Port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return err
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	// --- PTY 要求 ---
	cols, rows, _ := GetWindowSize()
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}

	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		return err
	}

	// --- パイプ取得 ---
	stdout, _ := session.StdoutPipe()
	stderr, _ := session.StderrPipe()
	stdin, _ := session.StdinPipe()

	// --- リサイズ追従 ---
	go func() {
		prevCols, prevRows := cols, rows
		for {
			time.Sleep(200 * time.Millisecond)
			c, r, _ := GetWindowSize()
			if c != prevCols || r != prevRows {
				session.WindowChange(r, c)
				prevCols, prevRows = c, r
			}
		}
	}()

	var pauseRecv atomic.Bool

	var currentEnc atomic.Value
	currentEnc.Store("utf8")

	// --- 受信 goroutine（だけを待つ） ---
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		io.Copy(os.Stdout, stdout)
	}()

	// stderr も流す
	go io.Copy(os.Stdout, stderr)

	go func() {
		reader := bufio.NewReader(os.Stdin)

		for {
			b, err := reader.ReadByte()
			if err != nil {
				return
			}

			// Ctrl+T → コマンドモード
			if b == 0x1D {
				pauseRecv.Store(true)
				handleCommandMode(reader, &currentEnc)
				pauseRecv.Store(false)
				continue
			}

			// Enter は \r のまま送る（SSH）
			if b == '\r' {
				if _, err := stdin.Write([]byte{'\r'}); err != nil {
					return
				}
				continue
			}

			if b == 0x1b {
				seq, err := readEscapeSequence(reader)
				if err == nil {
					stdin.Write(seq)
					continue
				}
				// 読み取り失敗したら ESC だけ送る
				stdin.Write([]byte{0x1b})
				continue
			}

			// 通常のキー
			if _, err := stdin.Write([]byte{b}); err != nil {
				return
			}
		}
	}()

	// --- シェル開始 ---
	if err := session.Shell(); err != nil {
		return err
	}

	// --- 受信が終わったら終了 ---
	wg.Wait()
	return nil
}
