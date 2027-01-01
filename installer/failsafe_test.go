package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var oneUI9 = map[string]string{"ro.product.vendor.device": "ruan", "ro.ruan.build": "109"}

func again(pkg *Package, f *fakeTablet, mode Mode, answers ...string) (*script, error) {
	ui := &script{answers: answers}
	return ui, (&Installer{Pkg: pkg, Dev: f, UI: ui, Wait: 20 * time.Millisecond, Poll: time.Millisecond}).Run(mode)
}

// An update that was cut off leaves a tablet that does not start, so its system cannot be asked. It must go on WITHOUT erasing.
func TestInterruptedUpdateContinuesWithoutErasing(t *testing.T) {
	pkg, f := testPackage(t), onTablet(oneUI9)
	f.fail["flash boot_a"] = 99
	_, err := again(pkg, f, Update, "UPDATE")
	var w *WriteError
	if !errors.As(err, &w) {
		t.Fatal(err)
	}
	f.noADB, f.fail, f.writes = true, map[string]int{}, nil // stays in FASTBOOT
	if ui, err := again(pkg, f, Update, "UPDATE"); err != nil {
		t.Fatal(err, ui.out.String())
	}
	if want := []string{"flash super", "flash vendor_boot_a", "flash boot_a", "set_active a", "reboot"}; !slices.Equal(f.writes, want) {
		t.Errorf("got %v", f.writes)
	}
	f.writes = nil // finished: the note is gone, the normal rule holds again
	if _, err := again(pkg, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
		t.Errorf("the note outlived its update: %v %v", err, f.writes)
	}
}

func TestContinuingIsOnlyForTheSameTabletPackageAndMode(t *testing.T) {
	broken := func(t *testing.T, mode Mode, answers ...string) (*Package, *fakeTablet) {
		pkg, f := testPackage(t), onTablet(oneUI9)
		f.fail["flash boot_a"] = 99
		again(pkg, f, mode, answers...)
		f.noADB, f.fail, f.writes = true, map[string]int{}, nil
		return pkg, f
	}
	pkg, f := broken(t, Update, "UPDATE")
	f.devices = "OTHER9\tfastboot\n"
	if _, err := again(pkg, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
		t.Errorf("other tablet: %v %v", err, f.writes)
	}
	pkg, f = broken(t, Update, "UPDATE")
	pkg.ID = "another package"
	if _, err := again(pkg, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
		t.Errorf("other package: %v %v", err, f.writes)
	}
	pkg, f = broken(t, Install, "ERASE") // half erased: an update would start with broken data
	if _, err := again(pkg, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
		t.Errorf("update after a cut install: %v %v", err, f.writes)
	}
	pkg, f = broken(t, Install, "ERASE") // the system is known, so no question about it; ERASE is still asked
	if ui, err := again(pkg, f, Install, "ERASE"); err != nil || !slices.Contains(f.writes, "erase userdata") {
		t.Errorf("%v %v %s", err, f.writes, ui.out.String())
	}
	pkg, f = broken(t, Update, "UPDATE")
	os.WriteFile(filepath.Join(pkg.Dir, noteFile), []byte("{broken"), 0o644)
	if _, err := again(pkg, f, Update, "UPDATE"); err == nil || len(f.writes) != 0 {
		t.Errorf("damaged note: %v %v", err, f.writes)
	}
}

func TestNothingIsWrittenWithoutTheNote(t *testing.T) {
	pkg, f := testPackage(t), goodTablet()
	os.Mkdir(filepath.Join(pkg.Dir, noteFile), 0o755) // cannot be written
	if _, err := again(pkg, f, Install, "yes", "ERASE"); err == nil || len(f.writes) != 0 {
		t.Errorf("%v %v", err, f.writes)
	}
}

func TestNoteDoesNotHoldTheSerialNumber(t *testing.T) {
	pkg, f := testPackage(t), goodTablet()
	f.fail["flash super"] = 99
	again(pkg, f, Install, "yes", "ERASE")
	b, err := os.ReadFile(filepath.Join(pkg.Dir, noteFile))
	if err != nil || strings.Contains(string(b), "SER123") {
		t.Errorf("%v %s", err, b)
	}
}

func TestLooseCableIsWaitedFor(t *testing.T) {
	f := goodTablet()
	f.fail["flash super"], f.awayAfterFail = 1, 5
	ui, err := run(t, f, Install, "yes", "ERASE")
	if err != nil || f.writes[len(f.writes)-1] != "reboot" || !strings.Contains(ui.out.String(), "connect") {
		t.Errorf("%v %v %s", err, f.writes, ui.out.String())
	}
	f = goodTablet()
	f.fail["flash super"], f.awayAfterFail, f.returnsAs = 1, 3, "OTHER9\tfastboot\n"
	var w *WriteError
	if _, err = run(t, f, Install, "yes", "ERASE"); !errors.As(err, &w) || len(f.writes) != 0 {
		t.Errorf("another tablet was written: %v %v", err, f.writes)
	}
}

func TestFailedRestartIsNotAFailedInstall(t *testing.T) {
	f := goodTablet()
	f.fail["reboot"] = 99
	ui, err := run(t, f, Install, "yes", "ERASE")
	if err != nil || !strings.Contains(ui.out.String(), "power button") {
		t.Errorf("%v %s", err, ui.out.String())
	}
}

func TestStartIsWatched(t *testing.T) {
	try := func(after func(*fakeTablet)) (*script, error) {
		f, ui := goodTablet(), &script{answers: []string{"yes", "ERASE"}}
		f.afterReboot = after
		return ui, (&Installer{Pkg: testPackage(t), Dev: f, UI: ui, Wait: 20 * time.Millisecond, Poll: time.Millisecond, Boot: 60 * time.Millisecond}).Run(Install)
	}
	if ui, err := try(func(f *fakeTablet) { f.devices, f.noADB, f.adbState = "", false, "unauthorized" }); err != nil || !strings.Contains(ui.out.String(), "Android is starting") {
		t.Errorf("started: %v %s", err, ui.out.String())
	}
	var b *BootError
	if _, err := try(func(f *fakeTablet) { f.awayFor = 5 }); !errors.As(err, &b) {
		t.Errorf("back in FASTBOOT: %v", err)
	}
	if ui, err := try(func(f *fakeTablet) { f.devices = "" }); err != nil || strings.Contains(ui.out.String(), "Android is starting") {
		t.Errorf("unknown must not be called a success or a failure: %v %s", err, ui.out.String())
	}
}

func TestOnlyOneInstallerAtATime(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	free, err := lock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock(p); err == nil {
		t.Error("a second installer was allowed")
	}
	free()
	if free, err = lock(p); err != nil {
		t.Errorf("lock was not released: %v", err)
	} else {
		free()
	}
}

// A tablet that does not start after an update cannot be asked either: the same update must still be possible.
func TestUpdateThatDoesNotStartCanBeRepeated(t *testing.T) {
	pkg, f := testPackage(t), onTablet(oneUI9)
	f.afterReboot = func(f *fakeTablet) { f.awayFor, f.noADB = 5, true }
	in := &Installer{Pkg: pkg, Dev: f, UI: &script{answers: []string{"UPDATE"}}, Wait: 20 * time.Millisecond, Poll: time.Millisecond, Boot: 60 * time.Millisecond}
	var b *BootError
	if err := in.Run(Update); !errors.As(err, &b) {
		t.Fatal(err)
	}
	f.writes, f.afterReboot = nil, nil
	if _, err := again(pkg, f, Update, "UPDATE"); err != nil || slices.Contains(f.writes, "erase userdata") || len(f.writes) != 5 {
		t.Errorf("%v %v", err, f.writes)
	}
}

func TestCheckStartsARunningTabletAgain(t *testing.T) {
	f := onTablet(oneUI9)
	if ui, err := run(t, f, Check); err != nil || !slices.Equal(f.writes, []string{"reboot"}) {
		t.Errorf("%v %v %s", err, f.writes, ui.out.String())
	}
	f = onTablet(oneUI9) // also when a check fails: it must not be left behind in FASTBOOT
	f.vars["battery-voltage"] = "3500"
	if _, err := run(t, f, Check); err == nil || !slices.Equal(f.writes, []string{"reboot"}) {
		t.Errorf("%v %v", err, f.writes)
	}
}
