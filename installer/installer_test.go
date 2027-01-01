package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeTablet answers like the ruan bootloader and records every command that changes something.
type fakeTablet struct {
	vars    map[string]string
	devices string
	writes  []string
	fail    map[string]int // "flash super" -> how many times it fails
	gone    bool           // the cable came out: no answers from the first failure on
	props   map[string]string
	noADB   bool
	garbled int // every n-th getvar gives a wrong answer
	calls   int

	awayAfterFail int               // so many "devices" questions without the tablet after a failure
	returnsAs     string            // what is connected after that
	awayFor       int               // the same after the restart
	afterReboot   func(*fakeTablet) // what the restart changes
	adbState      string            // "device" if empty
}

func goodTablet() *fakeTablet {
	return &fakeTablet{devices: "SER123\tfastboot\n", fail: map[string]int{}, noADB: true, vars: map[string]string{
		"product": "ruan", "is-userspace": "no", "unlocked": "yes", "current-slot": "a", "anti": "1",
		"snapshot-update-status": "none", "battery-voltage": "4100", "battery-soc-ok": "yes",
		"partition-size:super": "0x220000000", "partition-size:boot_a": "0x6000000",
		"partition-size:vendor_boot_a": "0x6000000", "partition-size:metadata": "0x4000000"}}
}

func (f *fakeTablet) Fastboot(_ time.Duration, _ func(string), args ...string) (string, error) {
	if args[0] == "devices" {
		if f.gone {
			return "", nil
		}
		if f.awayFor > 0 {
			f.awayFor--
			return "", nil
		}
		return f.devices, nil
	}
	if args[0] != "-s" {
		panic("every command must name the tablet: " + strings.Join(args, " "))
	}
	args = args[2:]
	if f.gone {
		return "", errors.New("no device")
	}
	if args[0] == "getvar" {
		f.calls++
		v, ok := f.vars[args[1]]
		if !ok {
			return "getvar:" + args[1] + " FAILED (remote: 'GetVar Variable Not found')", errors.New("exit 1")
		}
		if f.garbled > 0 && f.calls%f.garbled == 0 {
			v = "??"
		}
		return args[1] + ": " + v + "\nFinished. Total time: 0.001s\n", nil
	}
	cmd := strings.Join(args[:min(2, len(args))], " ")
	if f.fail[cmd] > 0 {
		f.fail[cmd]--
		if f.awayAfterFail > 0 {
			f.awayFor, f.awayAfterFail = f.awayAfterFail, 0
			if f.returnsAs != "" {
				f.devices = f.returnsAs
			}
		}
		return "FAILED (remote: 'write error')", errors.New("exit 1")
	}
	f.writes = append(f.writes, cmd)
	if cmd == "reboot" && f.afterReboot != nil {
		f.afterReboot(f)
	}
	return "OKAY", nil
}

func (f *fakeTablet) ADB(_ time.Duration, args ...string) (string, error) {
	if f.noADB {
		return "", errors.New("no adb")
	}
	switch {
	case args[0] == "devices":
		return "List of devices attached\nSER123\t" + cmp.Or(f.adbState, "device") + "\n", nil
	case slices.Contains(args, "getprop"):
		return f.props[args[len(args)-1]] + "\n", nil
	case slices.Contains(args, "reboot"):
		return "", nil
	}
	return "", errors.New("unexpected adb " + strings.Join(args, " "))
}

func testPackage(t *testing.T) *Package {
	t.Helper()
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "images"), 0o755)
	m := Manifest{Name: "One UI 9 test", Build: 110, Product: "ruan", MaxAnti: 1, MinUpdateBuild: 97,
		SuperSize: 0x220000000, Firmware: "OS3.0"}
	for _, p := range []struct{ part, file string }{{"super", "super.img"}, {"vendor_boot_a", "vendor_boot.img"},
		{"boot_a", "boot.img"}, {"metadata", "metadata.img"}} {
		data := []byte("content of " + p.file)
		os.WriteFile(filepath.Join(dir, "images", p.file), data, 0o644)
		sum := sha256.Sum256(data)
		m.Images = append(m.Images, Image{Partition: p.part, File: p.file, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]),
			WipeOnly: p.part == "metadata"})
	}
	b, _ := json.Marshal(m)
	os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644)
	p, err := LoadPackage(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type script struct {
	answers []string
	out     strings.Builder
}

func (s *script) Say(l string)      { s.out.WriteString(l + "\n") }
func (s *script) Progress(Progress) {}
func (s *script) Ask(q string) (string, error) {
	s.out.WriteString(q + "\n")
	if len(s.answers) == 0 {
		return "", errors.New("no more answers: " + q)
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	return a, nil
}

func run(t *testing.T, f *fakeTablet, mode Mode, answers ...string) (*script, error) {
	t.Helper()
	ui := &script{answers: answers}
	in := &Installer{Pkg: testPackage(t), Dev: f, UI: ui, Wait: 20 * time.Millisecond, Poll: time.Millisecond}
	return ui, in.Run(mode)
}

func TestInstallWritesInTheSafeOrder(t *testing.T) {
	f := goodTablet()
	ui, err := run(t, f, Install, "yes", "ERASE")
	if err != nil {
		t.Fatal(err, ui.out.String())
	}
	want := []string{"flash super", "flash vendor_boot_a", "flash boot_a", "erase metadata", "flash metadata",
		"erase userdata", "set_active a", "reboot"}
	if !slices.Equal(f.writes, want) {
		t.Fatalf("got  %v\nwant %v", f.writes, want)
	}
}

func TestNothingIsWrittenWhenACheckFails(t *testing.T) {
	cases := map[string]struct {
		change func(*fakeTablet)
		want   string
	}{
		"Wi-Fi model":         {func(f *fakeTablet) { f.vars["product"] = "dizi" }, "dizi"},
		"locked":              {func(f *fakeTablet) { f.vars["unlocked"] = "no" }, "locked"},
		"fastbootd":           {func(f *fakeTablet) { f.vars["is-userspace"] = "yes" }, "FASTBOOT"},
		"slot b":              {func(f *fakeTablet) { f.vars["current-slot"] = "b" }, "slot"},
		"newer anti-rollback": {func(f *fakeTablet) { f.vars["anti"] = "2" }, "anti-rollback"},
		"no anti answer":      {func(f *fakeTablet) { delete(f.vars, "anti") }, "anti-rollback"},
		"pending update":      {func(f *fakeTablet) { f.vars["snapshot-update-status"] = "merging" }, "update"},
		"low battery":         {func(f *fakeTablet) { f.vars["battery-voltage"] = "3500" }, "battery"},
		"battery not ok":      {func(f *fakeTablet) { f.vars["battery-soc-ok"] = "no" }, "battery"},
		"other storage":       {func(f *fakeTablet) { f.vars["partition-size:super"] = "0x1000" }, "super"},
		"boot too small":      {func(f *fakeTablet) { f.vars["partition-size:boot_a"] = "0x1" }, "boot_a"},
		"two tablets":         {func(f *fakeTablet) { f.devices = "A\tfastboot\nB\tfastboot\n" }, "one"},
		"nothing connected":   {func(f *fakeTablet) { f.devices = "" }, "not found"},
		"no USB rights":       {func(f *fakeTablet) { f.devices = "????????????\tno permissions; see [http://x]\n" }, "permission"},
		"bad cable":           {func(f *fakeTablet) { f.garbled = 15 }, "cable"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := goodTablet()
			c.change(f)
			_, err := run(t, f, Install, "yes", "ERASE")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want something about %q", err, c.want)
			}
			var w *WriteError
			if errors.As(err, &w) || len(f.writes) != 0 {
				t.Errorf("tablet was changed: %v", f.writes)
			}
		})
	}
}

func TestDamagedPackageStopsBeforeTheTablet(t *testing.T) {
	for name, damage := range map[string]func(string){
		"missing":   func(p string) { os.Remove(p) },
		"truncated": func(p string) { os.WriteFile(p, []byte("con"), 0o644) },
		"changed":   func(p string) { b, _ := os.ReadFile(p); b[0] ^= 1; os.WriteFile(p, b, 0o644) },
	} {
		t.Run(name, func(t *testing.T) {
			f, pkg := goodTablet(), testPackage(t)
			damage(filepath.Join(pkg.Dir, "images", "boot.img"))
			err := (&Installer{Pkg: pkg, Dev: f, UI: &script{answers: []string{"yes", "ERASE"}}, Wait: time.Millisecond, Poll: time.Millisecond}).Run(Install)
			if err == nil || !strings.Contains(err.Error(), "boot.img") || f.calls != 0 || len(f.writes) != 0 {
				t.Errorf("err %v, %d questions, writes %v", err, f.calls, f.writes)
			}
		})
	}
}

func TestForbiddenPartitionsAreRefused(t *testing.T) {
	for _, part := range []string{"xbl_a", "abl_b", "modem_a", "persist", "modemst1", "fsg", "partition:0", "tz_a", "misc", "userdata", "boot_b"} {
		m := Manifest{Product: "ruan", Images: []Image{{Partition: part, File: "x.img", Size: 1, SHA256: strings.Repeat("0", 64)}}}
		if m.validate() == nil {
			t.Errorf("%s was accepted", part)
		}
	}
	m := Manifest{Product: "ruan", Images: []Image{{Partition: "boot_a", File: "../../etc/passwd", Size: 1, SHA256: strings.Repeat("0", 64)}}}
	if m.validate() == nil {
		t.Error("a file outside images/ was accepted")
	}
}

func TestEraseNeedsTheExactWord(t *testing.T) {
	for _, a := range []string{"", "y", "yes", "no"} {
		f := goodTablet()
		if _, err := run(t, f, Install, "yes", a); !errors.Is(err, ErrCancelled) || len(f.writes) != 0 {
			t.Errorf("%q: %v %v", a, err, f.writes)
		}
	}
}

func TestAFailedWriteIsRepeatedThenExplained(t *testing.T) {
	f := goodTablet()
	f.fail["flash super"] = 2
	if ui, err := run(t, f, Install, "yes", "ERASE"); err != nil || f.writes[len(f.writes)-1] != "reboot" {
		t.Errorf("two failures must be survived: %v %s", err, ui.out.String())
	}
	f = goodTablet()
	f.fail["flash vendor_boot_a"] = 99
	_, err := run(t, f, Install, "yes", "ERASE")
	var w *WriteError
	if !errors.As(err, &w) || w.Partition != "vendor_boot_a" || !slices.Equal(f.writes, []string{"flash super"}) {
		t.Errorf("got %v, writes %v", err, f.writes)
	}
}

func onTablet(props map[string]string) *fakeTablet {
	f := goodTablet()
	f.noADB, f.props = false, props
	return f
}

func TestUpdateKeepsDataAndNeedsOneUI9(t *testing.T) {
	ok := map[string]string{"ro.product.vendor.device": "ruan", "ro.ruan.build": "109", "ro.build.version.sdk": "37"}
	f := onTablet(ok)
	if ui, err := run(t, f, Update, "UPDATE"); err != nil {
		t.Fatal(err, ui.out.String())
	}
	if want := []string{"flash super", "flash vendor_boot_a", "flash boot_a", "set_active a", "reboot"}; !slices.Equal(f.writes, want) {
		t.Errorf("got %v", f.writes)
	}
	for name, p := range map[string]map[string]string{
		"One UI 8.5": {"ro.product.vendor.device": "ruan", "ro.ruan.build": "40", "ro.build.version.sdk": "36"},
		"HyperOS":    {"ro.product.vendor.device": "ruan", "ro.build.version.sdk": "36"},
		"newer":      {"ro.product.vendor.device": "ruan", "ro.ruan.build": "120", "ro.build.version.sdk": "37"},
	} {
		f := onTablet(p)
		if _, err := run(t, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
			t.Errorf("%s: update must be refused, got %v %v", name, err, f.writes)
		}
	}
	f = goodTablet() // already in FASTBOOT: nobody can tell which system is on it
	if _, err := run(t, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
		t.Errorf("update without knowing the system: %v %v", err, f.writes)
	}
}

func TestInstallFromAnOldHyperOSIsRefused(t *testing.T) {
	f := onTablet(map[string]string{"ro.product.vendor.device": "ruan", "ro.vendor.build.version.incremental": "OS2.0.207.0.VFSINXM"})
	if _, err := run(t, f, Install, "ERASE"); err == nil || !strings.Contains(err.Error(), "OS2.0.207") || len(f.writes) != 0 {
		t.Errorf("%v %v", err, f.writes)
	}
	f = onTablet(map[string]string{"ro.product.vendor.device": "ruan", "ro.vendor.build.version.incremental": "OS3.0.305.0.WFSINXM"})
	if ui, err := run(t, f, Install, "ERASE"); err != nil {
		t.Error(err, ui.out.String())
	}
}

func TestCheckOnlyWritesNothing(t *testing.T) {
	f := goodTablet()
	if ui, err := run(t, f, Check); err != nil || len(f.writes) != 0 || !strings.Contains(ui.out.String(), "Nothing was changed") {
		t.Errorf("%v %v %s", err, f.writes, ui.out.String())
	}
}

func TestUnknownSystemInFastbootStops(t *testing.T) {
	f := goodTablet()
	_, err := run(t, f, Install, "no", "ERASE")
	if err == nil || !strings.Contains(err.Error(), "flash_all_lock") || len(f.writes) != 0 {
		t.Errorf("%v %v", err, f.writes)
	}
}
