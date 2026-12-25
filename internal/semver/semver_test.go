package semver

import "testing"

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		have, want string
		older      bool
	}{{"v20.9.0", "20.9.0", false}, {"v20.8.9", "20.9.0", true}, {"v24.1.0", "20.9", false}, {"v18.20.0", "20", true}, {"v20.0.0", "", false}} {
		if Older(c.have, c.want) != c.older {
			t.Errorf("%+v", c)
		}
	}
}
