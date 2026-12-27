package main

import (
	"runtime"

	s "github.com/egoist/mygo/style"
)

func isMobile() bool {
	return runtime.GOOS == "android" || runtime.GOOS == "ios"
}

// dialogWidth keeps modal panels inside narrow phone screens.
func dialogWidth() s.Attr {
	if isMobile() {
		return s.Width(s.Fill)
	}
	return s.Width(380)
}

func wideDialogWidth() s.Attr {
	if isMobile() {
		return s.Width(s.Fill)
	}
	return s.Width(440)
}
