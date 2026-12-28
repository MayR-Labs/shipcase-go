package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shop is a repository with an app in it, and a remote
type shop struct {
	*testing.T
	top, dir, remote string
	answers          []bool // to the questions. More questions than these are a mistake
	at               time.Time
}

func newShop(t *testing.T, folder string) *shop {
	for _, v := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(v, "")
		os.Unsetenv(v)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &shop{T: t, top: filepath.Join(root, "repo"), remote: filepath.Join(root, "remote.git"), at: time.Date(2026, 12, 28, 19, 15, 0, 0, time.UTC)}
	s.dir = filepath.Join(s.top, folder)
	s.write("package.json", `{"name": "shop", "version": "1.0.0", "scripts": {"build": "next build"}, "dependencies": {"next": "16.4.6"}}`)
	s.write("node_modules/next/package.json", `{"version": "16.4.6", "engines": {"node": ">=20.9.0"}}`)
	s.write(".gitignore", "node_modules\n.env\n")
	s.write("package-lock.json", "{}")
	s.write("shipcase.json", `{"targets": ["linux", "windows"], "includeNode": true}`)
	s.git("init", "-q")
	s.git("init", "-q", "--bare", s.remote)
	s.git("remote", "add", "origin", s.remote)
	return s
}

func (s *shop) write(name, text string) {
	s.Helper()
	file := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		s.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		s.Fatal(err)
	}
}

// git runs it with a name, which stash needs too
func (s *shop) git(args ...string) string {
	s.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = s.top
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (s *shop) commit() { s.Helper(); s.git("add", "-A"); s.git("commit", "-qm", "x") }

func (s *shop) ask(question string) bool {
	if len(s.answers) == 0 {
		s.Errorf("asked %q", question)
		return false
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	return a
}

func (s *shop) setup(force bool) (string, error) {
	var log strings.Builder
	c := &ciSetup{dir: s.dir, force: force, ask: s.ask, log: &log}
	return log.String(), c.run(s.Context())
}

// build runs ci:build. It fails the test if that says something else than want.
func (s *shop) build(b ciBuild, want string) {
	s.Helper()
	var log strings.Builder
	b.dir, b.log, b.now = s.dir, &log, func() time.Time { return s.at }
	if b.ask == nil && !b.push {
		b.ask = s.ask
	}
	err := b.run(s.Context())
	said := log.String()
	if err != nil {
		said += "error: " + err.Error()
	}
	if !strings.Contains(said, want) {
		s.Errorf("no %q in\n%s", want, said)
	}
	if len(s.answers) > 0 {
		s.Errorf("%d questions were not asked", len(s.answers))
		s.answers = nil
	}
}

func (s *shop) pushed() string {
	return strings.Join(strings.Fields(s.git("--git-dir", s.remote, "tag")), " ")
}

func TestCISetup(t *testing.T) {
	s := newShop(t, "apps/shop")
	if _, err := s.setup(false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.top, ".github/workflows/shipcase-apps-shop.yml")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"run: npm ci\n", "working-directory: 'apps/shop'\n", "shipcase-build-apps-shop-[0-9]+-[0-9]+"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %q in the workflow", want)
		}
	}
	if _, err := s.setup(false); err != nil { // the same again asks nothing
		t.Error(err)
	}
	os.WriteFile(file, []byte(strings.ReplaceAll(string(b), "\n", "\r\n")), 0o644) // as git on Windows has it
	if _, err := s.setup(false); err != nil {
		t.Error(err)
	}
	os.WriteFile(file, []byte("mine"), 0o644)
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	s.answers = []bool{false}
	if _, err := s.setup(false); err != nil || read() != "mine" {
		t.Errorf("replaced it without a yes, %v", err)
	}
	if _, err := s.setup(true); err != nil || read() != string(b) {
		t.Errorf("--force didn't replace it, %v", err)
	}
}

func TestCIBuild(t *testing.T) {
	s := newShop(t, ".")
	s.build(ciBuild{}, "nothing is committed")
	s.commit()
	s.build(ciBuild{}, "shipcase ci:setup")
	if _, err := s.setup(false); err != nil {
		t.Fatal(err)
	}
	s.build(ciBuild{}, "shipcase.yml is not committed yet")
	s.commit()

	// A no keeps the tag here, and the next time it is the same one
	s.answers = []bool{false}
	s.build(ciBuild{}, "git push origin shipcase-build-20261228-191500")
	if s.pushed() != "" {
		t.Fatal("pushed without a yes")
	}
	s.at = s.at.Add(time.Hour)
	s.write("new.txt", "x")
	s.build(ciBuild{push: true}, "?? new.txt")
	s.build(ciBuild{push: true}, "commit your changes first")
	s.git("add", "new.txt") // is not enough, because it isn't in the commit
	s.build(ciBuild{push: true}, "A  new.txt")
	if s.pushed() != "" {
		t.Fatal("pushed with changes that are not committed")
	}
	s.git("stash")
	s.answers = []bool{true}
	s.build(ciBuild{}, "Pushed.")
	if got := s.pushed(); got != "shipcase-build-20261228-191500" {
		t.Fatalf("pushed %q", got)
	}

	// A commit that was built is not built again by accident
	s.answers = []bool{false}
	s.build(ciBuild{}, "Nothing to do")
	s.build(ciBuild{push: true}, "Nothing to do")
	s.build(ciBuild{push: true, again: true}, "Pushed.")
	if got := s.pushed(); got != "shipcase-build-20261228-191500 shipcase-build-20261228-201500" {
		t.Errorf("pushed %q", got)
	}

	// GitHub has only what is committed
	s.write("shipcase.json", `{"targets": ["linux"], "envFile": ".env.client"}`)
	s.write(".env.client", "A=1")
	s.git("add", "shipcase.json")
	s.git("commit", "-qm", "x")
	s.build(ciBuild{}, "envFile is .env.client, which is not in the last commit")
	s.write("shipcase.json", `{"targets": ["mac"], "mac": {"signIdentity": "Developer ID Application: X"}}`)
	s.commit()
	s.build(ciBuild{}, "ci:setup --force")
	if _, err := s.setup(true); err != nil {
		t.Fatal(err)
	}
	s.commit()
	s.at = s.at.Add(time.Hour)
	s.build(ciBuild{push: true}, "Pushed.")
}

func TestCIPlan(t *testing.T) {
	s := newShop(t, ".")
	released := false
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !released {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer api.Close()
	t.Setenv("GITHUB_API_URL", api.URL)
	t.Setenv("GITHUB_REPOSITORY", "me/shop")
	t.Setenv("GITHUB_REF_NAME", "shipcase-build-1-1")
	run := func() (string, error) {
		out := filepath.Join(t.TempDir(), "out")
		t.Setenv("GITHUB_OUTPUT", out)
		err := ciPlan(t.Context(), s.dir, false, new(strings.Builder))
		b, _ := os.ReadFile(out)
		return string(b), err
	}
	t.Setenv("GITHUB_REF_TYPE", "branch")
	if _, err := run(); err == nil {
		t.Error("it runs for a branch")
	}
	t.Setenv("GITHUB_REF_TYPE", "tag")
	if got, err := run(); err != nil || got != `jobs=[{"id":"all","runner":"ubuntu-latest","targets":"linux-x64,windows-x64","sign":false}]`+"\n" {
		t.Errorf("got %q, %v", got, err)
	}
	released = true
	if got, err := run(); err != nil || got != "jobs=[]\n" {
		t.Errorf("a tag with a release: got %q, %v", got, err)
	}
	api.Close()
	if got, err := run(); err == nil || got != "" {
		t.Errorf("without an answer from GitHub: got %q", got)
	}
}
