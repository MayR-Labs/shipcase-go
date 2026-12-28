package ci

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/config"
)

func TestNames(t *testing.T) {
	now := time.Date(2026, 12, 28, 20, 15, 9, 0, time.FixedZone("", 3600))
	for folder, want := range map[string][3]string{
		".":            {".github/workflows/shipcase.yml", "shipcase-build-20261228-191509", "shipcase-build-[0-9]+-[0-9]+"},
		"apps/My Shop": {".github/workflows/shipcase-apps-my-shop.yml", "shipcase-build-apps-my-shop-20261228-191509", "shipcase-build-apps-my-shop-[0-9]+-[0-9]+"},
	} {
		a := App{folder}
		if got := [3]string{a.File(), a.Tag(now), a.Pattern()}; got != want {
			t.Errorf("%s: got %q", folder, got)
		}
	}
	top, shop, shop2 := App{"."}, App{"shop"}, App{"shop-2"}
	for _, a := range []App{top, shop, shop2} {
		for _, b := range []App{top, shop, shop2} {
			if a.Owns(b.Tag(now)) != (a == b) {
				t.Errorf("%q and the tag of %q", a.Folder, b.Folder)
			}
		}
		if a.Owns("v1.2.3") {
			t.Errorf("%q takes v1.2.3", a.Folder)
		}
	}
}

func TestJobs(t *testing.T) {
	signed := config.MacOptions{SignIdentity: "Developer ID Application: Someone"}
	linux := Job{"all", "ubuntu-latest", "linux-x64,windows-x64", false}
	for name, c := range map[string]struct {
		config config.Config
		each   bool
		want   []Job
	}{
		"all on one": {config.Config{Targets: []string{"all"}}, false, []Job{{"all", "ubuntu-latest", "linux-x64,linux-arm64,darwin-x64,darwin-arm64,windows-x64", false}}},
		"signed":     {config.Config{Targets: []string{"linux", "mac", "windows"}, Mac: signed}, false, []Job{linux, {"mac", "macos-latest", "darwin-arm64,darwin-x64", true}}},
		"no identity": {config.Config{Targets: []string{"linux", "mac", "windows"}, Mac: config.MacOptions{SignIdentity: "-"}}, false,
			[]Job{linux, {"mac", "macos-latest", "darwin-arm64,darwin-x64", false}}},
		"signed, but not for Macs": {config.Config{Targets: []string{"linux", "windows"}, Mac: signed}, false, []Job{linux}},
		"bytecode": {config.Config{Targets: []string{"all"}, Bytecode: true}, false, []Job{
			{"linux", "ubuntu-latest", "linux-x64", false}, {"linux-arm", "ubuntu-24.04-arm", "linux-arm64", false}, {"mac", "macos-latest", "darwin-x64,darwin-arm64", false}, {"windows", "windows-latest", "windows-x64", false}}},
		"each": {config.Config{Targets: []string{"mac", "windows"}, Mac: signed}, true, []Job{
			{"mac", "macos-latest", "darwin-arm64", true}, {"mac-intel", "macos-26-intel", "darwin-x64", true}, {"windows", "windows-latest", "windows-x64", false}}},
	} {
		if got, err := Jobs(&c.config, c.each); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
	}
	for _, targets := range [][]string{nil, {"amiga"}} {
		if _, err := Jobs(&config.Config{Targets: targets}, false); err == nil {
			t.Errorf("no mistake for %v", targets)
		}
	}
}

func TestWorkflow(t *testing.T) {
	plain := Setup{App: App{"."}, Ref: "v0.3.0", Manager: "npm", Install: "npm ci", InstallIn: ".", NodeVersion: "24"}
	with := func(change func(*Setup)) Setup { s := plain; change(&s); return s }
	for name, c := range map[string]struct {
		setup     Setup
		want, not []string
	}{
		"npm": {plain, []string{"name: Shipcase\n", "- 'shipcase-build-[0-9]+-[0-9]+'\n", "MayR-Labs/shipcase-go@v0.3.0\n", "run: npm ci\n", "node-version: '24'\n", "run: shipcase ci:plan\n"}, []string{"pnpm", "setup-bun", "MAC_CERT", "notarytool", "each-system"}},
		"pnpm in a monorepo": {with(func(s *Setup) {
			s.Folder, s.Manager, s.ManagerVersion, s.NodeFile, s.Each = "apps/it's", "pnpm", "12", ".nvmrc", true
		}), []string{"name: 'Shipcase, apps/it''s'\n", "working-directory: 'apps/it''s'\n", "version: '12'\n", "node-version-file: '.nvmrc'\n", "ci:plan --each-system\n"}, []string{"node-version: ", "package_json_file"}},
		"pnpm from package.json": {with(func(s *Setup) { s.Manager, s.InstallIn = "pnpm", "web" }), []string{"package_json_file: 'web/package.json'\n"}, []string{"          version:"}},
		"bun":                    {with(func(s *Setup) { s.Manager = "bun" }), []string{"oven-sh/setup-bun@"}, nil},
		"signed":                 {with(func(s *Setup) { s.Sign = true }), []string{"secrets.MAC_CERTIFICATE }}", "if: matrix.sign\n"}, []string{"APPLE_ID", "notarytool"}},
		"checked by Apple":       {with(func(s *Setup) { s.Sign, s.NotaryProfile = true, "shop" }), []string{"notarytool store-credentials", "NOTARY_PROFILE: 'shop'\n"}, nil},
	} {
		got, err := c.setup.Workflow()
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q", name, w)
			}
		}
		for _, n := range append(c.not, "[[", "]]\n", "<no value>") {
			if strings.Contains(got, n) {
				t.Errorf("%s: has %q", name, n)
			}
		}
	}
}

func TestReleased(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(map[string]int{"/repos/me/shop/releases/tags/done": 200, "/repos/me/shop/releases/tags/new": 404}[r.URL.Path])
	}))
	defer s.Close()
	for _, c := range []struct {
		tag, token    string
		want, mistake bool
	}{{"done", "key", true, false}, {"new", "key", false, false}, {"new", "wrong", false, true}} {
		if got, err := Released(t.Context(), s.URL, "me/shop", c.tag, c.token); got != c.want || (err != nil) != c.mistake {
			t.Errorf("%v: got %v, %v", c, got, err)
		}
	}
}

func TestGitHub(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:me/my.shop.git": "https://github.com/me/my.shop", "https://github.com/me/shop": "https://github.com/me/shop",
		"https://key@github.com/me/shop.git": "https://github.com/me/shop", "ssh://git@github.com/me/shop.git": "https://github.com/me/shop",
		"https://gitlab.com/me/shop.git": "", "/srv/shop.git": "", "https://evil.com/github.com/me/shop": "",
	} {
		got := ""
		if m := onGitHub.FindStringSubmatch(url); m != nil {
			got = "https://github.com/" + m[1]
		}
		if got != want {
			t.Errorf("%s: got %q", url, got)
		}
	}
}
