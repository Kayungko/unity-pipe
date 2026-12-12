package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestPlayerLaunchReservation(t *testing.T) {
	dir := t.TempDir()
	take := func(path string) func() {
		t.Helper()
		release, err := reservePlayerDirectory(path)
		if err != nil {
			t.Fatal(err)
		}
		return release
	}
	busy := func(path string) {
		t.Helper()
		unlock, err := reservePlayerDirectory(path)
		if err == nil {
			unlock()
			t.Fatal("accepted a second launch")
		}
		if protocol.AsUpipeError(err).Code != protocol.ExitBusy {
			t.Fatal(err)
		}
	}
	// Another launch must be refused even before Unity publishes its port.
	release := take(dir)
	busy(strings.ToUpper(dir))
	take(t.TempDir())()
	release()
	take(dir)()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("build directory changed: %v %v", entries, err)
	}

	file := filepath.Join(dir, ".unity-pipeline-runtime-port")
	write := func(pid int) string {
		body := fmt.Sprintf("\ufeff"+`{"pid":%d,"port":7900,"evalToken":"fixture"}`, pid)
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return body
	}
	live := write(os.Getpid())
	busy(dir)
	if body, err := os.ReadFile(file); err != nil || string(body) != live {
		t.Fatal("live descriptor changed")
	}
	write(2147483647)
	take(dir)()
}
