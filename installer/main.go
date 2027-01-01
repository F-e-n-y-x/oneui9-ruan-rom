// Installer for One UI on the Redmi Pad Pro 5G / POCO Pad 5G (ruan). See README.txt in the package.
package main

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type terminal struct {
	in  *bufio.Reader
	out io.Writer
	log io.Writer
	tty bool // a window, where a line can be written over

	mu    sync.Mutex
	bar   bool   // the last thing on the screen is a bar
	label string // last progress written to something that is not a window
	tenth int64
}

func (t *terminal) below() {
	if t.bar {
		fmt.Fprintln(t.out)
		t.bar = false
	}
}

func (t *terminal) Say(l string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.below()
	if p, ok := t.log.(*private); ok {
		l = p.clean(l)
	}
	fmt.Fprintln(t.out, "\n"+l)
	fmt.Fprintln(t.log, l)
}

func (t *terminal) Progress(p Progress) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tty {
		fmt.Fprintf(t.out, "\r%-*s", lineWidth, p)
		t.bar = true
		return
	}
	if tenth := p.Percent() / 10; p.Label != t.label || tenth != t.tenth {
		t.label, t.tenth = p.Label, tenth
		fmt.Fprintln(t.out, p)
	}
}

func (t *terminal) Ask(q string) (string, error) {
	t.mu.Lock()
	t.below()
	fmt.Fprint(t.out, "\n"+q)
	t.mu.Unlock()
	a, err := t.in.ReadString('\n')
	if err != nil && a == "" {
		return "", errors.New("no answer was given, nothing was changed")
	}
	return strings.TrimSpace(a), nil
}

// fprint logs a command without the tablet's serial number, so the file can be sent for help.
func fprint(w io.Writer, args []string, out string, err error) {
	line := strings.Join(args, " ")
	if len(args) > 1 && args[0] == "-s" {
		if p, ok := w.(*private); ok {
			p.hide(args[1])
		}
	}
	if strings.HasSuffix(line, "devices") {
		out = fmt.Sprintf("(%d lines)\n", strings.Count(out, "\n"))
	}
	fmt.Fprintf(w, "%s $ %s\n%s", time.Now().Format("15:04:05"), line, out)
	if err != nil {
		fmt.Fprintln(w, "error:", err)
	}
}

func main() { os.Exit(start()) }

func start() (code int) {
	self, _ := os.Executable()
	dir := filepath.Dir(self)
	if d := os.Getenv("RUAN_PACKAGE"); d != "" {
		dir = d
	}
	file, err := os.OpenFile(filepath.Join(dir, "installer-log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Println("This folder cannot be written to. Unpack the download into a normal folder, such as Downloads, and start again.")
		return 1
	}
	defer file.Close()
	log := &private{w: file}
	st, err := os.Stdout.Stat()
	ui := &terminal{in: bufio.NewReader(os.Stdin), out: os.Stdout, log: log, tty: err == nil && st.Mode()&os.ModeCharDevice != 0}
	prepareConsole()
	defer func() { // a double-clicked window must not close before the text can be read
		if len(os.Args) < 2 {
			ui.Ask("Press Enter to close. ")
		}
	}()
	free, err := lock(filepath.Join(dir, "installer.lock"))
	if err != nil {
		ui.Say("STOPPED: the installer is already running in another window. Use that one.")
		return 1
	}
	defer free()
	pkg, err := LoadPackage(dir)
	if err != nil {
		ui.Say("STOPPED: " + err.Error())
		return 1
	}
	ui.Say(pkg.Name + ", installer for the Redmi Pad Pro 5G and POCO Pad 5G (not the Wi-Fi models)")
	mode, ok := choose(ui)
	if !ok {
		return 1
	}
	t, err := findTools(dir, log)
	if errors.Is(err, errNoTools) {
		if t, err = fetchTools(ui, dir, log); err != nil {
			ui.Say("STOPPED: " + err.Error())
			return 1
		}
	}
	shield()
	err = (&Installer{Pkg: pkg, Dev: t, UI: ui, Wait: 5 * time.Minute, Poll: time.Second, Boot: 15 * time.Minute}).Run(mode)
	var w *WriteError
	var b *BootError
	switch {
	case errors.As(err, &w):
		ui.Say("NOT FINISHED: " + err.Error())
		ui.Say("The tablet can be repaired: its bootloader was not touched. Keep it on the FASTBOOT screen (or hold Volume down + Power to get back there), " +
			"try another cable or USB port, and start this installer again from this same folder with the same choice: it writes everything again, and an update still keeps your data. If it keeps failing, flash Xiaomi's official HyperOS fastboot ROM with flash_all, never flash_all_lock.")
		ui.Say("For help, send the file installer-log.txt from this folder.")
		return 2
	case errors.As(err, &b):
		ui.Say("NOT STARTED: " + err.Error() + ".")
		ui.Say("The tablet can be repaired: its bootloader was not touched. Run the same choice once more. After an update that still does not start, " +
			"Install (erases everything) is the next step, then Xiaomi's official HyperOS fastboot ROM with flash_all, never flash_all_lock. " +
			"For help, send the file installer-log.txt from this folder.")
		return 3
	case err != nil:
		ui.Say("STOPPED: " + err.Error())
		ui.Say("The tablet was not changed.")
		return 1
	}
	if mode != Check {
		ui.Say("DONE. Everything is written. Never lock the bootloader while this system is installed.")
	}
	return 0
}

func choose(ui UI) (Mode, bool) {
	pick := ""
	if len(os.Args) > 1 {
		pick = strings.TrimLeft(os.Args[1], "-")
	} else {
		pick, _ = ui.Ask("1  Check only: looks at the tablet and changes nothing\n2  Install: ERASES everything on the tablet\n" +
			"3  Update an installed One UI 9: keeps apps and data\n\nChoose 1, 2 or 3: ")
	}
	switch strings.ToLower(pick) {
	case "1", "check":
		return Check, true
	case "2", "install":
		return Install, true
	case "3", "update":
		return Update, true
	}
	ui.Say("Nothing was chosen, nothing was changed.")
	return Check, false
}

// fetchTools gets Google's own platform-tools; their licence does not allow shipping them with the ROM.
func fetchTools(ui UI, dir string, log io.Writer) (*tools, error) {
	const manual = "download \"SDK Platform-Tools\" from developer.android.com and unpack it so that the folder platform-tools is beside this installer"
	name := map[string]string{"windows": "windows", "linux": "linux", "darwin": "darwin"}[runtime.GOOS]
	if name == "" || (name == "linux" && runtime.GOARCH != "amd64") {
		return nil, errors.New("fastboot is missing: install a recent android platform-tools package of your system")
	}
	a, err := ui.Ask("Google's fastboot program is needed (about 10 MB from dl.google.com). Download it now? (yes/no): ")
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(a, "yes") {
		return nil, errors.New("fastboot is missing: " + manual)
	}
	tmp := filepath.Join(dir, "platform-tools.zip")
	defer os.Remove(tmp)
	if err := download(ui, "https://dl.google.com/android/repository/platform-tools-latest-"+name+".zip", tmp); err != nil {
		return nil, fmt.Errorf("the download failed (%v): %s", err, manual)
	}
	if err := unzip(tmp, dir); err != nil {
		return nil, fmt.Errorf("unpacking failed (%v): %s", err, manual)
	}
	return findTools(dir, log)
}

func download(ui UI, url, to string) error {
	r, err := (&http.Client{Timeout: 10 * time.Minute}).Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errors.New(r.Status)
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	n, err := io.Copy(io.MultiWriter(f, &meter{ui: ui, name: "Downloading fastboot", total: max(r.ContentLength, 1)}), r.Body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && r.ContentLength > 0 && n != r.ContentLength {
		err = errors.New("incomplete")
	}
	return err
}

// unzip unpacks into dir; every name must stay below dir/platform-tools.
func unzip(file, dir string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if !filepath.IsLocal(f.Name) || !strings.HasPrefix(f.Name, "platform-tools/") || strings.Contains(f.Name, `\`) {
			return fmt.Errorf("unexpected file %q", f.Name)
		}
		to := filepath.Join(dir, filepath.FromSlash(f.Name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(to, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := copyOut(f, to); err != nil {
			return err
		}
	}
	return nil
}

func copyOut(f *zip.File, to string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if e := w.Close(); err == nil {
		err = e
	}
	return err
}
