package media

import (
	"runtime"
	"strconv"
)

// encodeThreads is how many cores one encode may use: all of them. Only one
// encode runs at a time, and the tools run at a lowered priority (see
// command), so the admin and the devices still come first.
var encodeThreads = max(1, runtime.NumCPU())

// threadArgs caps the encoder threads; they go among the output options.
func threadArgs() []string {
	return []string{"-threads", strconv.Itoa(encodeThreads)}
}
