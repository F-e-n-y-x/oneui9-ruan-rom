package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestUnzipStaysInItsFolder(t *testing.T) {
	for name, ok := range map[string]bool{"platform-tools/fastboot": true, "../evil": false, "platform-tools/../../evil": false,
		"/etc/evil": false, `platform-tools\..\..\evil`: false, "other/file": false} {
		dir := t.TempDir()
		z := filepath.Join(dir, "a.zip")
		f, _ := os.Create(z)
		w := zip.NewWriter(f)
		e, _ := w.Create(name)
		e.Write([]byte("x"))
		w.Close()
		f.Close()
		out := filepath.Join(dir, "in", "side")
		os.MkdirAll(out, 0o755)
		if err := unzip(z, out); (err == nil) != ok {
			t.Errorf("%q: %v", name, err)
		}
	}
}
