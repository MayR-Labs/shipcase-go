package launch

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/envfile"
)

// taken has a port in use at an address, until the test ends
func taken(t *testing.T, address string) string {
	t.Helper()
	l, err := net.Listen("tcp", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Skip(err) // no IPv6 here
	}
	t.Cleanup(func() { l.Close() })
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func TestPorts(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "0.0.0.0", "::1", "::"} { // next dev listens on the last
		t.Run(address, func(t *testing.T) {
			port := taken(t, address)
			for _, host := range []string{"127.0.0.1", "0.0.0.0", "localhost"} {
				if free(host, port) {
					t.Errorf("%s:%s looks free", host, port)
				}
			}
			got, err := nearPort("127.0.0.1", port)
			was, _ := strconv.Atoi(port)
			if n, _ := strconv.Atoi(got); err != nil || n <= was || n > was+49 {
				t.Errorf("after %s came %s, %v", port, got, err)
			}
		})
	}
	port := freePort(t)
	if got, err := nearPort("127.0.0.1", port); got != port || err != nil {
		t.Errorf("%s is free, but got %s, %v", port, got, err)
	}
	if _, err := nearPort("192.0.2.1", port); err == nil || !strings.Contains(err.Error(), "address") {
		t.Errorf("another computer's address: %v", err)
	}
}

// A service keeps the port that it got
func TestServicePort(t *testing.T) {
	port, home := taken(t, "127.0.0.1"), t.TempDir()
	try := func(o options) (string, error) {
		o.home = home
		env := map[string]string{"HOSTNAME": "127.0.0.1", "PORT": port}
		err := servicePort(o, env, false)
		return env["PORT"], err
	}
	n, _ := strconv.Atoi(port)
	if _, err := try(options{port: n}); err == nil {
		t.Error("--port got another one")
	}
	got, err := try(options{})
	saved, _ := envfile.Read(filepath.Join(home, ".env"))
	if err != nil || got == port || saved["PORT"] != got {
		t.Errorf("got %s, saved %v, %v", got, saved, err)
	}
	os.WriteFile(filepath.Join(home, ".env"), []byte("PORT="+port), 0o600)
	if _, err := try(options{}); err == nil {
		t.Error("the port in .env was not kept")
	}
}

func TestAlone(t *testing.T) {
	home := t.TempDir()
	first, _ := alone(home)
	if first == nil {
		t.Fatal("not alone")
	}
	os.WriteFile(filepath.Join(home, runningURL), []byte("http://localhost:1"), 0o600)
	if f, url := alone(home); f != nil || url != "http://localhost:1" {
		t.Errorf("a second one: %v, %q", f, url)
	}
	first.Close()
	f, url := alone(home)
	if f == nil || url != "" {
		t.Errorf("after the first: %v, %q", f, url)
	}
	f.Close()
}
