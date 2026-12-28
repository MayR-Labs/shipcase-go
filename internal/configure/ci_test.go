package configure

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// onGitHub puts the project in a repository whose remote looks like GitHub, but
// is a folder. The answers of its API are in api.
func (p *page) onGitHub() (git func(args ...string) string, api map[string]string) {
	p.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		p.Skip("needs sh")
	}
	other := p.TempDir()
	remote, ssh := filepath.Join(other, "remote.git"), filepath.Join(other, "ssh.sh")
	// git gives it git@github.com and a command such as git-receive-pack 'me/shop.git'
	os.WriteFile(ssh, []byte("exec git \"$(echo \"$2\" | sed \"s/^git-//; s/ .*//\")\" '"+filepath.ToSlash(remote)+"'\n"), 0o700)
	for k, v := range map[string]string{
		"GIT_SSH_COMMAND": "sh '" + filepath.ToSlash(ssh) + "'", "GIT_SSH_VARIANT": "simple", "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GH_TOKEN": "key",
	} {
		p.Setenv(k, v)
	}
	git = func(args ...string) string {
		p.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = p.dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			p.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("init", "-q", "--bare", remote)
	git("remote", "add", "origin", "git@github.com:me/shop.git")
	p.write(".gitignore", "node_modules\n")
	p.write("package-lock.json", "{}")

	api = map[string]string{}
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answer, ok := api[r.URL.Path]; ok && r.Header.Get("Authorization") == "Bearer key" {
			fmt.Fprint(w, answer)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	p.Cleanup(hub.Close)
	p.github = hub.URL
	return git, api
}

func (p *page) want(got map[string]any, want map[string]any) {
	p.Helper()
	for k, v := range want {
		a, _ := json.Marshal(got[k])
		b, _ := json.Marshal(v)
		if string(a) != string(b) {
			p.Errorf("%s is %s, want %s", k, a, b)
		}
	}
}

func (p *page) ciNow(want map[string]any) map[string]any {
	p.Helper()
	status, got := p.call("GET", "/api/ci", nil)
	if status != 200 {
		p.Fatalf("%d, %v", status, got)
	}
	p.want(got, want)
	return got
}

func TestCINoGitHub(t *testing.T) {
	p := newPage(t)
	if got := p.ciNow(nil); !strings.Contains(got["problem"].(string), "git repository") {
		t.Errorf("said %v", got["problem"])
	}
	git, _ := p.onGitHub()
	git("remote", "set-url", "origin", "https://gitlab.com/me/shop.git")
	if got := p.ciNow(nil); !strings.Contains(got["problem"].(string), "not on github.com") {
		t.Errorf("said %v", got["problem"])
	}
}

func TestCI(t *testing.T) {
	p := newPage(t)
	git, api := p.onGitHub()
	commit := func() string { git("add", "-A"); git("commit", "-qm", "Sell more"); return git("rev-parse", "HEAD") }
	build := func(status int, body map[string]any) string {
		t.Helper()
		got, answer := p.call("POST", "/api/ci/build", body)
		if got != status {
			t.Fatalf("%d, %v", got, answer)
		}
		tag, _ := answer["tag"].(string)
		return tag
	}
	pushed := func() int { return len(strings.Fields(git("ls-remote", "origin", "refs/tags/*"))) / 2 }

	commit()
	p.ciNow(map[string]any{"problem": "", "workflow": "none", "blocked": "", "changes": []string{}, "page": "https://github.com/me/shop"})
	if status, got := p.call("POST", "/api/ci/setup", map[string]any{"each": true}); status != 200 {
		t.Fatalf("%d, %v", status, got)
	}
	head := git("rev-parse", "HEAD")
	p.ciNow(map[string]any{"workflow": "same", "each": true, "changes": []string{"?? .github/"}})
	build(422, map[string]any{"commit": head})
	head = commit()
	p.ciNow(map[string]any{"changes": []string{}, "blocked": "", "commit": head, "subject": "Sell more", "systems": []string{"Linux"}, "tag": ""})

	p.write("new.txt", "x")
	build(422, map[string]any{"commit": head})
	os.Remove(filepath.Join(p.dir, "new.txt"))
	build(422, map[string]any{"commit": strings.Repeat("0", 40)}) // not what the page showed
	if pushed() != 0 {
		t.Fatal("pushed too soon")
	}
	tag := build(200, map[string]any{"commit": head})
	if pushed() != 1 || git("rev-parse", tag) != head {
		t.Errorf("the tag %q is not on GitHub", tag)
	}
	build(422, map[string]any{"commit": head}) // it was built
	p.ciNow(map[string]any{"tag": tag})

	// What became of it
	git("tag", "shipcase-build-20200101-000000")
	git("tag", "v1.0.0")
	const runs = "/repos/me/shop/actions/workflows/shipcase.yml/runs"
	list := func(problem bool) []any {
		t.Helper()
		_, got := p.call("GET", "/api/ci/builds", nil)
		if (got["problem"] != "") != problem {
			t.Errorf("problem %q", got["problem"])
		}
		return got["builds"].([]any)
	}
	if got := list(true); len(got) != 2 || got[0].(map[string]any)["state"] != "unknown" || got[1].(map[string]any)["state"] != "local" {
		t.Errorf("without an answer: %v", got)
	}
	api["/repos/me/shop/releases"] = "[]"
	for _, c := range []struct{ status, conclusion, release, want string }{
		{"", "", "", "waiting"}, {"in_progress", "", "", "building"}, {"queued", "", "", "building"}, {"completed", "failure", "", "failed"}, {"completed", "timed_out", "", "failed"},
		{"completed", "cancelled", "", "cancelled"}, {"completed", "success", "", "gone"}, {"completed", "success", "My Shop 1.2.3", "released"},
	} {
		if c.status != "" {
			api[runs] = fmt.Sprintf(`{"workflow_runs":[{"head_branch":%q,"status":%q,"conclusion":%q,"html_url":"https://github.com/run"}]}`, tag, c.status, c.conclusion)
		}
		if c.release != "" {
			api["/repos/me/shop/releases"] = fmt.Sprintf(`[{"tag_name":%q,"name":%q,"html_url":"https://github.com/release"}]`, tag, c.release)
		}
		got := list(false)
		if len(got) != 2 {
			t.Fatalf("%v", got)
		}
		p.want(got[0].(map[string]any), map[string]any{"tag": tag, "commit": head, "state": c.want, "title": c.release, "page": "https://github.com/me/shop/tree/" + tag})
		p.want(got[1].(map[string]any), map[string]any{"state": "local", "page": "", "made": "2020-01-01T00:00:00Z"})
	}
}
