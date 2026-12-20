package labrun

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConnectedOrchestration(t *testing.T) {
	for _, mode := range []string{"exit", "cancel", "app_error", "diagnostic_refused", "unmarked_refused", "capture_error", "active_record"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			runtime := filepath.Join(dir, "runtime")
			if e := os.Mkdir(runtime, 0700); e != nil {
				t.Fatal(e)
			}
			lab := filepath.Join(dir, "copy")
			if e := os.Mkdir(lab, 0700); e != nil {
				t.Fatal(e)
			}
			write := func(name, text string) {
				t.Helper()
				if e := os.WriteFile(filepath.Join(dir, name), []byte(text), 0700); e != nil {
					t.Fatal(e)
				}
			}
			manifest := `{"connected":true,"diagnostic":false}`
			if mode == "diagnostic_refused" {
				manifest = `{"connected":true,"diagnostic":true}`
			}
			if mode == "unmarked_refused" {
				manifest = `{"diagnostic":false}`
			}
			write("copy/manifest.json", manifest)
			if mode == "active_record" {
				write("copy/active-desktop.json", `{"fixture":true}`)
			}
			write("copy/helper", "#!/bin/sh\nexit 0\n")
			write("node", "#!/bin/sh\nexit 0\n")
			bin, e := os.Executable()
			if e != nil {
				t.Fatal(e)
			}
			t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			t.Setenv("WAYUP_FIXTURE_BINARY", bin)
			t.Setenv("WAYUP_FIXTURE_RUNTIME", runtime)
			t.Setenv("WAYUP_RUN_FIXTURE", "1")
			t.Setenv("WAYUP_LAB_DIAGNOSTIC", "1")
			t.Setenv("WAYUP_LAB_DIAGNOSTIC_MODULE", "/must/not/load.js")
			server := "#!/bin/sh\nexec \"$WAYUP_FIXTURE_BINARY\" -test.run=^TestLabRunChild$\n"
			if mode == "capture_error" {
				server = "#!/bin/sh\nexit 9\n"
			}
			write("wayup", server)
			// Fixture only; never launches Upwork or the real connected shell script.
			script := `#!/bin/sh
set -eu
[ "$#" -eq 3 ]
[ -S "$3" ]
[ -z "${WAYUP_LAB_DIAGNOSTIC-}" ]
[ -z "${WAYUP_LAB_DIAGNOSTIC_MODULE-}" ]
printf 'fixture copy started\n'
`
			switch mode {
			case "cancel":
				script += "sleep 60 & wait\n"
			case "app_error":
				script += "exit 7\n"
			}
			write("run-connected.sh", script)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if mode == "cancel" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 500*time.Millisecond)
			}
			defer cancel()
			var out bytes.Buffer
			e = RunConnected(ctx, Options{Lab: lab, Tools: dir, Wayup: filepath.Join(dir, "wayup"), ConsentTimeout: time.Second, Out: &out, Err: io.Discard})
			if mode == "exit" {
				if e != nil || !strings.Contains(out.String(), "fixture copy started") {
					t.Fatalf("normal copy failed: %v %s", e, &out)
				}
			} else if e == nil {
				t.Fatal("expected refusal/failure")
			}
			if mode == "active_record" && !strings.Contains(e.Error(), "session record already exists") {
				t.Fatalf("missing early session refusal: %v", e)
			}
			paths, err := os.ReadDir(runtime)
			if err != nil || len(paths) != 0 {
				t.Fatalf("capture cleanup failed: %v %v", paths, err)
			}
		})
	}
}
