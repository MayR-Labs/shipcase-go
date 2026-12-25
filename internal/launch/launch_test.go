package launch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/support"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

const server = `
const fs = require('fs')
process.chdir(__dirname)
fs.appendFileSync('uploads/visits', 'x')
process.on('SIGTERM', () => { fs.writeFileSync(process.env.SHIPCASE_DATA + '/stopped', 'yes'); process.exit(143) })
require('http').createServer((q, r) => r.end(JSON.stringify({
  visits: fs.readFileSync('uploads/visits', 'utf8'), db: process.env.DB, a: process.env.A, linked: require('dep'),
}))).listen(process.env.PORT, process.env.HOSTNAME)
`

func TestMain(m *testing.M) {
	// The packed app is this test program with an app behind it
	if exe, err := os.Executable(); err == nil {
		if b, err := bundle.Open(exe); err == nil {
			b.Close()
			os.Exit(Main())
		}
	}
	os.Exit(m.Run())
}

func pack(t *testing.T, version string) string { return packWith(t, version, "") }

// packWith packs a shell script as the program with the window, if there is one
func packWith(t *testing.T, version, window string) string {
	t.Helper()
	set := files.Set{
		"app/shop/server.js":                   {Data: []byte(server + "// " + version)},
		"app/shop/uploads/from-dev":            {Data: []byte("must not be shipped data")},
		"app/node_modules/dep":                 {Link: ".store/dep"},
		"app/node_modules/.store/dep/index.js": {Data: []byte("module.exports = 'yes'")},
		bundle.Bootstrap:                       {Data: support.Bootstrap},
	}
	program := ""
	if window != "" {
		program = "window/shop"
		set[program] = files.File{Data: []byte("#!/bin/sh\n" + window), Exec: true}
	}
	var payload bytes.Buffer
	if err := set.Pack(&payload); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "shop-"+version+target.Host().Ext())
	err = bundle.Write(out, self, &bundle.Manifest{
		Name: "shop", Version: version, Server: "shop/server.js", Dir: "shop", NodeMin: "18", Host: "127.0.0.1", Port: 3000, Window: program,
		Env: map[string]string{"DB": "${SHIPCASE_DATA}/db", "A": "packed"}, Persist: []string{"uploads"},
	}, bytes.NewReader(payload.Bytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func get(t *testing.T, port string) string {
	t.Helper()
	for range 200 {
		if r, err := http.Get("http://127.0.0.1:" + port); err == nil {
			b, _ := io.ReadAll(r.Body)
			r.Body.Close()
			return string(b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the app never answered")
	return ""
}

// Opening the app from the menu while it is open must end quietly. On Windows
// an error would leave a console that waits for Enter and keeps the app's file.
func TestOpenedTwice(t *testing.T) {
	home := t.TempDir()
	first, err := onlyWindow("shop", home)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, packWith(t, "1", "exit 0"), "run", "--log", "--port", freePort(t), "--home", home)
	cmd.Env = append(os.Environ(), "DISPLAY=:0", "SSH_CONNECTION=") // as if there is a screen
	if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
		t.Errorf("the second one gave %v, and said %q", err, out)
	}
}

func TestPackedApp(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("needs Node")
	}
	home := filepath.Join(t.TempDir(), "home with space")
	os.MkdirAll(home, 0o700)
	os.WriteFile(filepath.Join(home, ".env"), []byte("A=from file\n"), 0o600)

	visits := ""
	for i, version := range []string{"1", "1", "2"} {
		port := freePort(t)
		cmd := exec.Command(pack(t, version), "--port", port, "--home", home)
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		visits += "x"
		want := fmt.Sprintf(`{"visits":"%s","db":%q,"a":"from file","linked":"yes"}`, visits, filepath.Join(home, "data")+"/db")
		got := get(t, port)
		time.Sleep(300 * time.Millisecond) // old versions are removed in the background
		if i == 0 || runtime.GOOS == "windows" {
			cmd.Process.Kill() // the app must stop by itself, even now
			cmd.Wait()
		} else {
			cmd.Process.Signal(os.Interrupt)
			if err := cmd.Wait(); err != nil {
				t.Errorf("stopping gave %v", err)
			}
		}
		if got != want {
			t.Errorf("run %d: got %s, want %s", i, got, want)
		}
		stopped := filepath.Join(home, "data", "stopped")
		for n := 0; ; n++ {
			if os.Remove(stopped) == nil {
				break
			}
			if n > 100 {
				t.Fatalf("run %d: the app was not stopped cleanly", i)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(home, "versions", "*.lock")); len(left) != 1 {
		t.Errorf("old versions are still there: %v", left)
	}
	if left, _ := os.ReadDir(filepath.Join(home, "data", "uploads")); len(left) != 1 {
		t.Errorf("uploads has %v", left)
	}
}

func TestDamaged(t *testing.T) {
	p := pack(t, "1")
	b, err := bundle.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.Hash = strings.Repeat("0", 64)
	home := t.TempDir()
	if _, _, err := unpack(b, home, io.Discard); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("got %v", err)
	}
	b.Hash = "1" + b.Hash
	if found, _ := filepath.Glob(filepath.Join(home, "versions", "*", doneFile)); found != nil {
		t.Errorf("a damaged app was marked as ready")
	}
}

func TestWindow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the window is a shell script here")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("needs Node")
	}
	t.Setenv("DISPLAY", ":0")
	t.Setenv("SSH_CONNECTION", "")
	// Nothing may open a real browser
	bin, opened := t.TempDir(), filepath.Join(t.TempDir(), "opened")
	for _, name := range []string{"open", "xdg-open"} {
		os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho $1 > '"+opened+"'\n"), 0o700)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	run := func(app, home string, args ...string) (*exec.Cmd, *bytes.Buffer) {
		cmd, out := exec.Command(app, append(args, "--home", home)...), &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill() })
		return cmd, out
	}

	t.Run("closing it ends the app", func(t *testing.T) {
		busy, err := net.Listen("tcp", "127.0.0.1:0") // another program has the port
		if err != nil {
			t.Fatal(err)
		}
		defer busy.Close()
		_, port, _ := net.SplitHostPort(busy.Addr().String())
		t.Setenv("PORT", port)
		home, seen := t.TempDir(), filepath.Join(t.TempDir(), "seen")
		app := packWith(t, "1", `echo "$SHIPCASE_WINDOW_URL $SHIPCASE_WINDOW_NAME $SHIPCASE_WINDOW_DATA" > '`+seen+`'; sleep 1`)
		cmd, out := run(app, home)
		for range 100 {
			if _, err := os.Stat(seen); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if b, err := exec.Command(app, "--home", home).CombinedOutput(); err == nil || !strings.Contains(string(b), "already open") {
			t.Errorf("a second one said %s, %v", b, err)
		}
		if err := cmd.Wait(); err != nil {
			t.Errorf("%v: %s", err, out)
		}
		b, _ := os.ReadFile(seen)
		var url, name, data string
		fmt.Sscan(string(b), &url, &name, &data)
		if !strings.HasPrefix(url, "http://localhost:") || strings.HasSuffix(url, ":"+port) || name != "shop" || data != filepath.Join(home, "window") {
			t.Errorf("the window got %s", b)
		}
		if _, err := os.Stat(filepath.Join(home, "data", "stopped")); err != nil {
			t.Error("the app was not told to stop")
		}
	})
	t.Run("the browser takes over", func(t *testing.T) {
		port := freePort(t)
		cmd, out := run(packWith(t, "2", "exit 3"), t.TempDir(), "--port", port)
		for range 100 {
			if _, err := os.Stat(opened); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if b, _ := os.ReadFile(opened); strings.TrimSpace(string(b)) != "http://localhost:"+port {
			t.Errorf("the browser opened %q", b)
		}
		get(t, port) // still runs
		cmd.Process.Signal(os.Interrupt)
		cmd.Wait()
		if !strings.Contains(out.String(), "no web view") {
			t.Errorf("said %s", out)
		}
	})
	t.Run("not wanted", func(t *testing.T) {
		port := freePort(t)
		seen := filepath.Join(t.TempDir(), "seen")
		cmd, _ := run(packWith(t, "3", "touch '"+seen+"'"), t.TempDir(), "--port", port, "--window=false")
		get(t, port)
		time.Sleep(500 * time.Millisecond)
		cmd.Process.Signal(os.Interrupt)
		cmd.Wait()
		if _, err := os.Stat(seen); err == nil {
			t.Error("the window opened")
		}
	})
}
