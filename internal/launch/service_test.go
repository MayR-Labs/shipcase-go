package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/envfile"
)

func TestSaveSettings(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, ".env")
	given := filepath.Join(t.TempDir(), "client.env")
	os.WriteFile(given, []byte("DB=one\nPORT=1000\n"), 0o600)
	for range 2 { // installing again changes nothing
		if err := saveSettings(options{home: home, envFile: given, port: 8080, host: "0.0.0.0"}); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(file)
	env, err := envfile.Read(file)
	if err != nil || env["DB"] != "one" || env["PORT"] != "8080" || env["HOST"] != "0.0.0.0" || strings.Count(string(b), "PORT=8080") != 1 {
		t.Errorf("%v, %v\n%s", env, err, b)
	}
	if err := saveSettings(options{home: home}); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(file); string(after) != string(b) {
		t.Error("an update without options changed the settings")
	}
}

func TestLogStartsAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "app.log")
	l, err := openLog(path)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(strings.Repeat("x", 1<<20))
	for range 25 {
		l.Write(line)
	}
	l.file.Close()
	for _, p := range []string{path, path + ".old"} {
		if st, err := os.Stat(p); err != nil || st.Size() > logSize || st.Size() == 0 {
			t.Errorf("%s: %v, %v", p, st, err)
		}
	}
}
