//go:build windows

package devcert

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestWindowsIssuerRequiresPrivatePermissions(t *testing.T) {
	dir := t.TempDir()
	for _, reset := range []bool{false, true} {
		files, err := Prepare(dir, map[string]string{"seed": "localhost"}, reset, time.Now())
		if err == nil || !strings.Contains(err.Error(), "POSIX") || files != nil {
			t.Fatal("issuer must reject unsupported file permissions")
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("issuer must fail before touching the project")
	}
}
