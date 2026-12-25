package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
)

func TestMakeApp(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	exe := pack(t, "1")
	b, err := bundle.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.Title, b.Install = "Ada & Co", &bundle.Install{ID: "com.example.ada", Icon: []byte("png")}
	at := filepath.Join(data, "my $5 100% folder", "shop")
	for range 2 { // and an update
		if err := makeApp(b, exe, at); err != nil {
			t.Fatal(err)
		}
	}
	entry, err := os.ReadFile(filepath.Join(data, "applications", "com.example.ada.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Name=Ada & Co\n", `/my \\$5 100%% folder/shop" run --log`, "Icon=com.example.ada\n"} {
		if !strings.Contains(string(entry), want) {
			t.Errorf("no %q in %s", want, entry)
		}
	}
	if err := deleteApp(b, at); err != nil {
		t.Error(err)
	}
	os.WriteFile(at, []byte("another program"), 0o700)
	if makeApp(b, exe, at) == nil || deleteApp(b, at) == nil {
		t.Error("it touched another program")
	}
}
