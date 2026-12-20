// ipc-experiment-helper feeds the experimental copy or local test client.
// It is not an Upwork-supported bridge.
// Its stdout contains a screenshot: only connect it to a trusted local pipe.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
)

func main() {
	maxAge := flag.Duration("max-age", 90*time.Second, "maximum capture-operation age")
	timeout := flag.Duration("timeout", 2*time.Minute, "total request timeout")
	flag.Parse()
	if flag.NArg() != 1 || *timeout <= 0 {
		fmt.Fprintln(os.Stderr, "usage: ipc-experiment-helper [-max-age DURATION] [-timeout DURATION] SOCKET")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	response, err := frameipc.Capture(ctx, flag.Arg(0), *maxAge)
	if err != nil {
		fmt.Fprintln(os.Stderr, "frame IPC error:", err)
		os.Exit(1)
	}
	if err = json.NewEncoder(os.Stdout).Encode(response.Snapshot); err != nil {
		fmt.Fprintln(os.Stderr, "output error:", err)
		os.Exit(1)
	}
}
