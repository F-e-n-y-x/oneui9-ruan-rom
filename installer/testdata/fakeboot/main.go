// A pretend fastboot/adb for trying the finished installer without a tablet. It writes what it was asked to do to $FAKE_LOG.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	a := os.Args[1:]
	if strings.HasPrefix(filepath.Base(os.Args[0]), "adb") {
		fmt.Println("List of devices attached")
		if restarted() {
			fmt.Println("FAKE123\tunauthorized")
		}
		return
	}
	if len(a) == 1 && a[0] == "--version" {
		fmt.Println("fastboot version " + env("FAKE_VERSION", "35.0.2") + "-1")
		return
	}
	if a[0] == "devices" {
		if !restarted() {
			fmt.Println("FAKE123\t fastboot")
		}
		return
	}
	a = a[2:]
	if a[0] == "getvar" {
		v := map[string]string{"product": env("FAKE_PRODUCT", "ruan"), "is-userspace": "no", "unlocked": "yes", "current-slot": "a", "anti": "1",
			"snapshot-update-status": "none", "battery-voltage": "4100", "battery-soc-ok": "yes", "partition-size:super": "0x220000000"}[a[1]]
		if v == "" {
			v = "0x8000000"
		}
		fmt.Fprintf(os.Stderr, "%s: %s\nFinished. Total time: 0.001s\n", a[1], v)
		return
	}
	f, _ := os.OpenFile(os.Getenv("FAKE_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	fmt.Fprintln(f, strings.Join(a[:min(2, len(a))], " "))
	f.Close()
	if n, _ := strconv.Atoi(os.Getenv("FAKE_PIECES")); a[0] == "flash" && a[1] == "super" { // the real output, in slow motion
		for i := 1; i <= n; i++ {
			fmt.Fprintf(os.Stderr, "Sending sparse 'super' %d/%d (%d KB)            ", i, n, 307200/n)
			time.Sleep(time.Second)
			fmt.Fprint(os.Stderr, "OKAY [  1.000s]\nWriting 'super'                                    OKAY [  0.005s]\n")
		}
	}
	if a[0] == "flash" {
		if _, err := os.Stat(a[2]); err != nil {
			fmt.Fprintln(os.Stderr, "cannot load", a[2])
			os.Exit(1)
		}
	}
	if len(a) > 1 && a[1] == os.Getenv("FAKE_FAIL") {
		fmt.Fprintln(os.Stderr, "FAILED (remote: 'pretend error')")
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "Sending '"+strings.Join(a[:min(2, len(a))], " ")+"'  OKAY")
}

func restarted() bool {
	b, _ := os.ReadFile(os.Getenv("FAKE_LOG"))
	return strings.HasSuffix(strings.TrimSpace(string(b)), "reboot")
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
