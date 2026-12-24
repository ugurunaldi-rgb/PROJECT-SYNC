// Command flingsend is the FlingSync desktop app for Windows. Started by
// itself it adds "Fling with FlingSync" to the right-click menu of files and
// folders and opens its window.
package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/ugurunaldi-rgb/project-sync/internal/flingsend"
)

const classes = `HKCU\Software\Classes\`

var menus = []string{classes + `*\shell\FlingSync`, classes + `Directory\shell\FlingSync`}

func main() {
	base := os.Getenv("FLINGSYNC_URL") // for testing against another server
	if base == "" {
		base = "https://flingsync.com"
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "FlingSend")
	a := &flingsend.App{Base: base, Dir: dir, Open: open, Remove: uninstall}
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	var err error
	switch {
	case strings.HasPrefix(arg, "flingsync:"):
		err = a.Finish(context.Background(), arg)
	case arg == "--uninstall":
		err = uninstall()
	default:
		if arg == "" {
			err = install(dir)
		} else {
			var p flingsend.Plan
			if p, err = flingsend.PlanSend(arg); err == nil {
				a.Source = &p
			}
		}
		if err == nil {
			err = a.Run()
		}
	}
	if err != nil {
		text, _ := windows.UTF16PtrFromString(err.Error())
		title, _ := windows.UTF16PtrFromString("FlingSync")
		_, _ = windows.MessageBox(0, text, title, windows.MB_ICONERROR)
		os.Exit(1)
	}
}

// open shows address in an Edge window without address bar, or, for other
// sites and without Edge, in the default browser.
func open(address string) {
	if strings.HasPrefix(address, "http://127.0.0.1:") {
		for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
			edge := filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")
			if _, err := os.Stat(edge); err == nil && exec.Command(edge, "--app="+address, "--window-size=520,720").Start() == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", address).Start()
}

func reg(args ...string) error {
	c := exec.Command("reg", args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c.Run()
}

// install copies the program to the user's own folder and registers it there.
// No administrator rights are needed.
func install(dir string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	exe := filepath.Join(dir, "flingsend.exe")
	if !strings.EqualFold(self, exe) {
		if err := copyFile(self, exe); err != nil {
			return err
		}
	}
	label := "Fling with FlingSync"
	if lang, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); len(lang) > 0 {
		for prefix, text := range map[string]string{"tr": "FlingSync ile fırlat", "es": "Lanzar con FlingSync",
			"it": "Lancia con FlingSync", "de": "Mit FlingSync senden"} {
			if strings.HasPrefix(lang[0], prefix) {
				label = text
			}
		}
	}
	run := `"` + exe + `" "%1"`
	for _, args := range [][]string{
		{menus[0], "/ve", "/d", label}, {menus[1], "/ve", "/d", label},
		{menus[0], "/v", "Icon", "/d", exe}, {menus[1], "/v", "Icon", "/d", exe},
		{menus[0], "/v", "MultiSelectModel", "/d", "Single"}, {menus[1], "/v", "MultiSelectModel", "/d", "Single"},
		{menus[0] + `\command`, "/ve", "/d", run}, {menus[1] + `\command`, "/ve", "/d", run},
		{classes + "flingsync", "/ve", "/d", "URL:FlingSync"}, {classes + "flingsync", "/v", "URL Protocol", "/d", ""},
		{classes + `flingsync\shell\open\command`, "/ve", "/d", run},
	} {
		if err := reg(append(append([]string{"add"}, args...), "/f")...); err != nil {
			return err
		}
	}
	return nil
}

func uninstall() error {
	var first error
	for _, key := range append(menus, classes+"flingsync") {
		if err := reg("delete", key, "/f"); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func copyFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
