package traffic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestForward(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	kubectl := filepath.Join(dir, "kubectl")
	if err := os.WriteFile(kubectl, []byte(`#!/bin/sh
[ "$*" = "--context kind-chaos-lab -n lab port-forward --address 127.0.0.1 svc/gateway :8080" ] || exit 1
echo "Forwarding from 127.0.0.1:32100 -> 8080"
exec sleep 30
`), 0700); err != nil {
		t.Fatal(err)
	}
	addr, stop, err := Forward(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	stop()
	stop()
	if addr != "http://127.0.0.1:32100" {
		t.Fatal(addr)
	}
	if err := os.WriteFile(kubectl, []byte("#!/bin/sh\necho unavailable >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Forward(t.Context()); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatal(err)
	}
}
