package media

import (
	"runtime"
	"strconv"
)

// encodeThreads is how many cores one encode may use: half the machine, so the
// admin and the devices stay responsive while a video converts or renders.
// The tools also run at a lowered priority (see command).
var encodeThreads = max(1, runtime.NumCPU()/2)

// threadArgs caps the encoder threads; they go among the output options.
func threadArgs() []string {
	return []string{"-threads", strconv.Itoa(encodeThreads)}
}
