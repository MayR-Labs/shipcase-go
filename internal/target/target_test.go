package target

import (
	"os"
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	got, err := Parse([]string{"linux", "mac", "darwin-arm64", "Windows-amd64"})
	want := []Target{{"linux", "amd64"}, {"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
	if got, err := Parse([]string{"linux", "all"}); err != nil || !slices.Equal(got, All) {
		t.Errorf("all is %v, %v", got, err)
	}
	for _, one := range All {
		if one.Label() == "" {
			t.Errorf("%s has no name for people", one)
		}
	}
	for _, bad := range []string{"", "beos", "linux-mips", "windows-arm64", "linux-"} {
		if got, err := Parse([]string{bad}); err == nil {
			t.Errorf("%q was read as %v", bad, got)
		}
	}
}

func TestOfBinary(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	head, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if got := OfBinary(head[:4096]); !slices.Equal(got, []Target{Host()}) {
		t.Errorf("this test program was read as %v", got)
	}
	if got := OfBinary(make([]byte, 100)); got != nil {
		t.Errorf("zeros were read as %v", got)
	}
}
