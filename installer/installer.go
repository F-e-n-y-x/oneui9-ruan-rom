package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Mode is what the user chose.
type Mode int

const (
	Check   Mode = iota // only looks
	Install             // erases Android data
	Update              // keeps it; only over an installed One UI 9
)

// ErrCancelled: the user did not confirm.
var ErrCancelled = errors.New("cancelled, nothing was changed")

// WriteError: the tablet was already being written when something failed.
type WriteError struct {
	Partition string
	Err       error
}

func (e *WriteError) Error() string { return "writing " + e.Partition + " failed: " + e.Err.Error() }
func (e *WriteError) Unwrap() error { return e.Err }

// allowed lists everything this program may ever write. A tablet with only these damaged still reaches FASTBOOT and can be
// installed again. Bootloader, modem, calibration (persist, modemst, fsg) and the partition table are not here on purpose.
var allowed = []string{"super", "vendor_boot_a", "dtbo_a", "vbmeta_a", "vbmeta_system_a", "boot_a", "metadata"}

type Image struct {
	Partition string `json:"partition"`
	File      string `json:"file"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	WipeOnly  bool   `json:"wipe_only,omitempty"` // written by an install, not by an update
}

type Manifest struct {
	Name           string  `json:"name"`
	Build          int     `json:"build"`
	Product        string  `json:"product"`
	Firmware       string  `json:"firmware"` // HyperOS version the ROM was tested on, as a prefix
	MaxAnti        int     `json:"max_anti"`
	MinUpdateBuild int     `json:"min_update_build"`
	SuperSize      int64   `json:"super_size"`
	Images         []Image `json:"images"`
}

var plainFile = regexp.MustCompile(`^[A-Za-z0-9_.-]+\.img$`)

func (m *Manifest) validate() error {
	if m.Product == "" || len(m.Images) == 0 {
		return errors.New("manifest.json is incomplete")
	}
	for _, i := range m.Images {
		if !slices.Contains(allowed, i.Partition) {
			return fmt.Errorf("manifest.json wants to write %q, which this installer never touches", i.Partition)
		}
		if !plainFile.MatchString(i.File) || i.Size <= 0 || len(i.SHA256) != 64 {
			return fmt.Errorf("manifest.json: bad entry for %s", i.Partition)
		}
	}
	return nil
}

type Package struct {
	Manifest
	Dir string
	ID  string // of exactly this download
}

func LoadPackage(dir string) (*Package, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, errors.New("manifest.json is missing: unpack the whole download first, then start the installer from the unpacked folder")
	}
	sum := sha256.Sum256(b)
	p := &Package{Dir: dir, ID: hex.EncodeToString(sum[:])}
	if err := json.Unmarshal(b, &p.Manifest); err != nil {
		return nil, fmt.Errorf("manifest.json is damaged: %w", err)
	}
	return p, p.validate()
}

func (p *Package) path(i Image) string { return filepath.Join(p.Dir, "images", i.File) }

// Verify reads every image completely: a half-unpacked or damaged download must stop here, not on the tablet.
func (p *Package) Verify(ui UI) error {
	m := &meter{ui: ui, name: "Checking the download"}
	for _, i := range p.Images {
		m.total += i.Size
	}
	for _, i := range p.Images {
		const again = "download and unpack the package again"
		f, err := os.Open(p.path(i))
		if err != nil {
			return fmt.Errorf("images/%s is missing: %s", i.File, again)
		}
		st, err := f.Stat()
		if err != nil || st.Size() != i.Size {
			f.Close()
			return fmt.Errorf("images/%s is incomplete: %s", i.File, again)
		}
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(h, m), f)
		f.Close()
		if err != nil || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(i.SHA256) {
			return fmt.Errorf("images/%s is damaged: %s", i.File, again)
		}
	}
	return nil
}

// meter shows how much has passed through it.
type meter struct {
	ui          UI
	name        string
	done, total int64
	shown       time.Time
}

func (m *meter) Write(b []byte) (int, error) {
	m.done += int64(len(b))
	if now := time.Now(); m.done >= m.total || now.Sub(m.shown) > 200*time.Millisecond {
		m.shown = now
		m.ui.Progress(Progress{Label: m.name, Done: m.done, Total: m.total})
	}
	return len(b), nil
}

// UI is the terminal, or a script in the tests.
type UI interface {
	Say(line string)
	Progress(p Progress)
	Ask(question string) (string, error)
}

// Device runs fastboot and adb. out gets the output as it comes, also unfinished lines.
type Device interface {
	Fastboot(limit time.Duration, out func(string), args ...string) (string, error)
	ADB(limit time.Duration, args ...string) (string, error)
}

type Installer struct {
	Pkg    *Package
	Dev    Device
	UI     UI
	Wait   time.Duration // for the tablet to appear in FASTBOOT
	Poll   time.Duration
	Boot   time.Duration // for the first start; 0: do not watch it
	serial string
}

const (
	short     = 15 * time.Second
	writeTime = 40 * time.Minute // after super the bootloader can stay silent for more than 10 minutes
	tries     = 3
	minMilliV = 3700
	hyperOS   = "Install Xiaomi's official HyperOS %s fastboot ROM for the Redmi Pad Pro 5G / POCO Pad 5G with its flash_all script first " +
		"(NOT flash_all_lock, that locks the tablet), then start this installer again"
)

func (in *Installer) Run(mode Mode) error {
	in.UI.Say("Step 1 of 4: checking the download. The tablet is not touched.")
	if err := in.Pkg.Verify(in.UI); err != nil {
		return err
	}
	in.UI.Say("Step 2 of 4: finding the tablet.")
	cut := in.readNote()
	if mode == Check || in.adbSerial() != "" { // a tablet that runs can be asked, which is better than an old note
		cut = nil
	}
	if cut != nil && mode == Update && cut.Mode == Install {
		return errors.New("the last install was cut off after the erasing began, so an update is not possible. Use Install")
	}
	known := cut != nil
	if cut == nil || mode != Update {
		k, err := in.running(mode)
		if err != nil {
			return err
		}
		known = known || k
	}
	if err := in.find(); err != nil {
		return err
	}
	if cut != nil && cut.Tablet != in.tabletHash() {
		if mode == Update {
			return errors.New("the unfinished update belongs to another tablet. Connect that one")
		}
		cut, known = nil, false
	}
	if cut != nil {
		in.UI.Say("The last attempt on this tablet was cut off. Everything is written again from the beginning.")
	}
	in.UI.Say("Step 3 of 4: checking the tablet. Nothing is written yet.")
	err := in.inspect()
	if mode == Check {
		leave := "To leave FASTBOOT, hold the power button until the tablet restarts."
		if known { // it was running before
			if _, e := in.Dev.Fastboot(short, nil, "-s", in.serial, "reboot"); e == nil {
				leave = "The tablet starts normally again."
			}
		}
		if err == nil {
			in.UI.Say("All checks passed. Nothing was changed. " + leave)
		} else {
			in.UI.Say(leave)
		}
	}
	if err != nil || mode == Check {
		return err
	}
	if err := in.confirm(mode, known); err != nil {
		return err
	}
	in.UI.Say("Step 4 of 4: writing. Do NOT unplug the tablet, press its buttons, close this window or let the computer sleep.")
	release, awake := keepAwake()
	defer release()
	if !awake {
		in.UI.Say("This computer could not be told to stay awake: switch off its automatic sleep before you leave it alone.")
	}
	if err := in.saveNote(mode); err != nil { // without it a cut update could only be repaired by erasing
		return err
	}
	return in.write(mode)
}

// running looks at a tablet that is switched on with USB debugging, because only the running system can say what it is.
// It returns false when the tablet is not reachable that way (normal: it is in FASTBOOT already).
func (in *Installer) running(mode Mode) (bool, error) {
	serial := in.adbSerial()
	if serial == "" {
		if mode == Update {
			return false, errors.New("an update must first see which system is on the tablet. Start the tablet normally, connect it, allow USB debugging " +
				"for this computer and run the update again. If the tablet no longer starts, use Install (it erases the tablet)")
		}
		return false, nil
	}
	prop := func(name string) string {
		out, _ := in.Dev.ADB(short, "-s", serial, "shell", "getprop", name)
		return strings.TrimSpace(out)
	}
	if d := prop("ro.product.vendor.device"); d != in.Pkg.Product {
		return false, fmt.Errorf("this ROM is only for %q, but the connected device is %q. Nothing was changed", in.Pkg.Product, d)
	}
	build, _ := strconv.Atoi(prop("ro.ruan.build"))
	if mode == Update {
		switch {
		case build < in.Pkg.MinUpdateBuild:
			return false, errors.New("the tablet does not run One UI 9, so its data cannot be kept. Save your files and use Install")
		case build > in.Pkg.Build:
			return false, fmt.Errorf("the tablet already has the newer build %d. Going back can break its data, so the update stops", build)
		}
	} else if build == 0 {
		if v := prop("ro.vendor.build.version.incremental"); !strings.HasPrefix(v, in.Pkg.Firmware) {
			return false, fmt.Errorf("the tablet has HyperOS %s, this ROM needs %s. "+hyperOS, v, in.Pkg.Firmware, in.Pkg.Firmware)
		}
	}
	if mode == Check {
		in.UI.Say("The running system is fine for this package. Restarting the tablet into FASTBOOT for the other checks.")
	} else {
		in.UI.Say("The running system is fine for this package. Restarting the tablet into FASTBOOT.")
	}
	if _, err := in.Dev.ADB(short, "-s", serial, "reboot", "bootloader"); err != nil {
		in.UI.Say("The tablet did not restart by itself: switch it off, then hold Volume down + Power until FASTBOOT appears.")
	}
	return true, nil
}

func (in *Installer) adbSerial() string {
	out, err := in.Dev.ADB(short, "devices")
	if err != nil {
		return ""
	}
	var found []string
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "device" {
			found = append(found, f[0])
		}
	}
	if len(found) != 1 { // a phone or an emulator next to it: do not guess
		return ""
	}
	return found[0]
}

func (in *Installer) find() error {
	in.UI.Say("Put the tablet in FASTBOOT (switch it off, hold Volume down + Power) and connect it with a USB cable.")
	deadline, hinted := time.Now().Add(in.Wait), false
	for {
		out, _ := in.Dev.Fastboot(short, nil, "devices")
		var found []string
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, "no permissions") {
				return errors.New("this computer has no permission to use the tablet over USB. Linux: run the installer with sudo, or install the android-udev-rules package")
			}
			if f := strings.Fields(l); len(f) >= 2 && f[1] == "fastboot" {
				found = append(found, f[0])
			}
		}
		if len(found) == 1 {
			in.serial = found[0]
			return nil
		}
		if len(found) > 1 {
			return errors.New("more than one device is in FASTBOOT: leave only one tablet connected")
		}
		left := time.Until(deadline)
		if left <= 0 {
			return errors.New("the tablet was not found. Try another cable (it must carry data) and another USB port, without a hub. Windows: install the Google USB driver, see README.txt")
		}
		if !hinted && left < in.Wait*3/4 {
			hinted = true
			in.UI.Say("Still waiting. Windows shows it as an unknown device until the USB driver is installed: see README.txt.")
		}
		time.Sleep(in.Poll)
	}
}

func (in *Installer) getvar(name string) string {
	out, err := in.Dev.Fastboot(short, nil, "-s", in.serial, "getvar", name)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), name+":"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (in *Installer) partitionSize(name string) int64 {
	v := strings.TrimPrefix(strings.ToLower(in.getvar("partition-size:"+name)), "0x")
	n, _ := strconv.ParseInt(v, 16, 64)
	return n
}

func (in *Installer) inspect() error {
	p := in.Pkg
	if v := in.getvar("product"); v != p.Product {
		return fmt.Errorf("this is not the right tablet: it reports %q and this ROM is only for %q", v, p.Product)
	}
	if v := in.getvar("is-userspace"); v == "yes" {
		return errors.New("the tablet is in fastbootd. Restart it and hold Volume down + Power until the FASTBOOT screen appears")
	}
	if in.getvar("unlocked") != "yes" {
		return errors.New("the bootloader is locked. Unlock it with Xiaomi's official method first; that erases the tablet")
	}
	anti, err := strconv.Atoi(in.getvar("anti"))
	if err != nil {
		return errors.New("the tablet did not report its anti-rollback number, so it is not safe to continue")
	}
	if anti > p.MaxAnti {
		return fmt.Errorf("the tablet's anti-rollback number is %d, this ROM was tested up to %d. Wait for a newer release", anti, p.MaxAnti)
	}
	if v := in.getvar("current-slot"); v != "a" {
		return fmt.Errorf("the tablet starts from slot %q, and this ROM uses slot a, whose firmware may be older. "+hyperOS, v, p.Firmware)
	}
	if v := in.getvar("snapshot-update-status"); v != "" && v != "none" {
		return fmt.Errorf("a system update is not finished on the tablet (%s). Start the tablet normally, wait 10 minutes, then try again", v)
	}
	mv, _ := strconv.Atoi(strings.TrimSuffix(in.getvar("battery-voltage"), "mV"))
	if mv < minMilliV || in.getvar("battery-soc-ok") == "no" {
		return errors.New("the battery is too low. Charge the tablet above 50% first")
	}
	if n := in.partitionSize("super"); n != p.SuperSize {
		return fmt.Errorf("the super partition is %d bytes, expected %d: the storage layout was changed. "+hyperOS, n, p.SuperSize, p.Firmware)
	}
	for _, i := range p.Images {
		if i.Partition == "super" { // a sparse file, its real size is SuperSize
			continue
		}
		if n := in.partitionSize(i.Partition); n < i.Size {
			return fmt.Errorf("%s holds %d bytes, the image needs %d", i.Partition, n, i.Size)
		}
	}
	for range 40 {
		if in.getvar("product") != p.Product {
			return errors.New("the USB connection is not reliable. Use another cable or port, without a hub")
		}
	}
	return nil
}

func (in *Installer) confirm(mode Mode, known bool) error {
	word, text := "UPDATE", "Your apps and data are kept, but save important files first. Type UPDATE to start: "
	if mode == Install {
		word, text = "ERASE", "This ERASES everything on the tablet: apps, accounts, photos and files. Type ERASE to start: "
		if !known {
			a, err := in.UI.Ask(fmt.Sprintf("Did this tablet last run HyperOS %s or One UI from this project? (yes/no): ", strings.TrimPrefix(in.Pkg.Firmware, "OS")))
			if err != nil {
				return err
			}
			if !strings.EqualFold(strings.TrimSpace(a), "yes") {
				return fmt.Errorf(hyperOS+". Nothing was changed", in.Pkg.Firmware)
			}
		}
	}
	a, err := in.UI.Ask(text)
	if err != nil {
		return err
	}
	if strings.TrimSpace(a) != word {
		return ErrCancelled
	}
	return nil
}

// names of the bigger parts for people
var partName = map[string]string{"super": "Writing the system", "vendor_boot_a": "Writing the drivers", "boot_a": "Writing the kernel"}

func (in *Installer) write(mode Mode) error {
	var total, before int64
	for _, i := range in.Pkg.Images {
		if !i.WipeOnly || mode == Install {
			total += i.Size
		}
	}
	do := func(part string, size int64, args ...string) error {
		label := partName[part]
		if label == "" {
			label = "Preparing " + part
		}
		var out string
		var err error
		for n := 1; n <= tries; n++ {
			t := &tracker{label: label, base: before, size: size, total: total, show: in.UI.Progress, now: time.Now}
			t.tick()
			stop := every(time.Second, t.tick)
			out, err = in.Dev.Fastboot(writeTime, t.feed, append([]string{"-s", in.serial}, args...)...)
			stop()
			if err == nil {
				before += size
				in.UI.Progress(Progress{Label: label, Done: before, Total: total})
				return nil
			}
			if n < tries {
				in.UI.Say(fmt.Sprintf("That did not work (%s).", lastLine(out)))
				time.Sleep(5 * in.Poll)
				if !in.reconnect() {
					return &WriteError{part, errors.New("the tablet did not come back")}
				}
				in.UI.Say(fmt.Sprintf("Trying again (%d of %d).", n+1, tries))
			}
		}
		return &WriteError{part, fmt.Errorf("%s (%w)", lastLine(out), err)}
	}
	flash := func(i Image) error {
		if i.WipeOnly {
			if mode != Install {
				return nil
			}
			if err := do(i.Partition, 0, "erase", i.Partition); err != nil {
				return err
			}
		}
		return do(i.Partition, i.Size, "flash", i.Partition, in.Pkg.path(i))
	}
	for _, i := range in.Pkg.Images {
		if err := flash(i); err != nil {
			return err
		}
	}
	if mode == Install { // erased, not flashed: Android then formats it at its full size
		if err := do("userdata", 0, "erase", "userdata"); err != nil {
			return err
		}
	}
	if err := do("slot", 0, "set_active", "a"); err != nil {
		return err
	}
	in.dropNote() // everything is written
	if _, err := in.Dev.Fastboot(short, nil, "-s", in.serial, "reboot"); err != nil {
		in.UI.Say("Everything is written, but the tablet did not restart by itself. Hold the power button until it restarts.")
	}
	err := in.watchStart()
	if err != nil {
		in.saveNote(mode) // it cannot be asked what is on it, so the same choice must stay possible
	}
	return err
}

func lastLine(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(l[len(l)-1])
}
