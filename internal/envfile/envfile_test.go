package envfile

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	got, _, err := Parse("\ufeff# note\r\nA=1\r\nexport B = two words # note\nC='a # \"b\"'\nD=\"x\\ny \\\"q\\\" \\\\\"\nE=\"one\ntwo\"\nF=\nG=a=b#c\nH=\"\" # empty\nI=\"C:\\\\x\\\\\"")
	want := map[string]string{"A": "1", "B": "two words", "C": `a # "b"`, "D": "x\ny \"q\" \\", "E": "one\ntwo", "F": "", "G": "a=b#c", "H": "", "I": `C:\x\`}
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s is %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
	for _, bad := range []string{"nope", "=1", "A=\"open", "A=\"open\\\"", "X=1\nA B=2"} {
		if _, line, err := Parse(bad); err == nil {
			t.Errorf("%q was read", bad)
		} else if strings.HasPrefix(bad, "X") && line != 2 {
			t.Errorf("wrong line %d", line)
		}
	}
}
