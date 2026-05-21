//go:build !windows

package connector

import (
	"os"
	"os/signal"

	"golang.org/x/sys/unix"
)

func WatchWindowChange(session interface {
	WindowChange(height, width int) error
}) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, unix.SIGWINCH)

	go func() {
		for range ch {
			w, h, err := GetWindowSize()
			if err == nil {
				session.WindowChange(h, w)
			}
		}
	}()
}
