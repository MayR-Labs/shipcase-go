package launch

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/envfile"
)

// free tells whether no other program has the port. Listening is not enough to
// know: a Mac lets us listen on 127.0.0.1 while another program listens on
// every address, and the browser may then show that one. So it also asks
// whether anything answers.
func free(host, port string) bool {
	l, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return false
	}
	l.Close()
	hosts := []string{host}
	if ip := net.ParseIP(host); host == "localhost" || ip != nil && (ip.IsUnspecified() || ip.IsLoopback()) {
		hosts = []string{"127.0.0.1", "::1"} // the browser opens localhost, which is either
	}
	for _, h := range hosts {
		if c, err := net.DialTimeout("tcp", net.JoinHostPort(h, port), 250*time.Millisecond); err == nil {
			c.Close()
			return false
		}
	}
	return true
}

// nearPort returns the port, or the first free one after it. It starts at the
// same one each time, because pages keep data by address.
func nearPort(host, port string) (string, error) {
	first, _ := strconv.Atoi(port)
	last := min(first+49, 65535)
	for n := first; n <= last; n++ {
		if p := strconv.Itoa(n); free(host, p) {
			return p, nil
		}
	}
	// Then the ports aren't the problem, such as with a wrong --host
	if l, err := net.Listen("tcp", net.JoinHostPort(host, "0")); err != nil {
		return "", fmt.Errorf("the app can't use the address %s: %w", host, err)
	} else {
		l.Close()
	}
	return "", fmt.Errorf("the ports %d to %d are all in use. Choose another with --port", first, last)
}

func portInUse(addr string) error {
	return fmt.Errorf("the app can't use %s, because another program does. Choose another port with --port", addr)
}

// servicePort finds a port for the service, and keeps it: a proxy or the other
// computers have to find the app at the same address after each start. was
// tells that the service ran until now, so the port may need a moment.
func servicePort(o options, env map[string]string, was bool) error {
	host, port := env["HOSTNAME"], env["PORT"]
	for end := time.Now().Add(stopTime); was && !free(host, port) && time.Now().Before(end); {
		time.Sleep(200 * time.Millisecond)
	}
	if free(host, port) {
		return nil
	}
	have, err := envfile.Read(filepath.Join(o.home, ".env"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if o.port != 0 || have["PORT"] != "" { // somebody wants this one
		return portInUse(net.JoinHostPort(host, port))
	}
	next, err := nearPort(host, port)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(next)
	if err := saveSettings(options{home: o.home, port: n}); err != nil {
		return err
	}
	env["PORT"] = next
	fmt.Printf("Port %s is in use, so it uses %s from now on.\n", port, next)
	return nil
}

const (
	runningLock = "running.lock"
	runningURL  = "running.url" // on its own, since Windows lets nobody read a locked file
)

// alone tells whether no other copy of the app works on the data in home. If so
// the file is closed when the app ends. Or else it returns where that copy is.
func alone(home string) (f *os.File, url string) {
	if os.MkdirAll(home, 0o700) != nil {
		return nil, ""
	}
	f, err := os.OpenFile(filepath.Join(home, runningLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, "" // another account's
	}
	if lock(f, true, false) == nil {
		os.Remove(filepath.Join(home, runningURL))
		return f, ""
	}
	f.Close()
	b, _ := os.ReadFile(filepath.Join(home, runningURL))
	return nil, strings.TrimSpace(string(b))
}
