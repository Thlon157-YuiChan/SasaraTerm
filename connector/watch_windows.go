//go:build windows

package connector

func WatchWindowChange(session interface {
	WindowChange(height, width int) error
}) {

}
