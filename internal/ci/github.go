package ci

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"
)

// API is where GitHub answers programs. A variable, so that a build for trying
// things can have another.
var API = "https://api.github.com"

var errNotFound = errors.New("GitHub has no such thing, or doesn't show it")

// ask gets something from GitHub. api is its address, such as API. answer can
// be nil, to know only whether it is there.
func ask(ctx context.Context, api, what, token string, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(api, "/")+what, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		if answer == nil {
			return nil
		}
		return json.NewDecoder(res.Body).Decode(answer)
	case http.StatusNotFound:
		return errNotFound
	}
	return fmt.Errorf("GitHub answered %s", res.Status)
}

// Released asks GitHub whether a tag has a release. repo is owner/name.
func Released(ctx context.Context, api, repo, tag, token string) (bool, error) {
	err := ask(ctx, api, "/repos/"+repo+"/releases/tags/"+url.PathEscape(tag), token, nil)
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	if err != nil { // so don't guess
		return false, fmt.Errorf("GitHub didn't tell whether %s has a release: %w", tag, err)
	}
	return true, nil
}

// Token is what the person uses GitHub with on this computer, or empty. GitHub
// needs it for private repositories.
func Token(ctx context.Context) string {
	if t := cmp.Or(os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_TOKEN")); t != "" {
		return t
	}
	out, _ := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output()
	return strings.TrimSpace(string(out))
}

// How far a build is
const (
	Local     = "local"   // its tag is not pushed
	Waiting   = "waiting" // pushed, and GitHub has not started
	Building  = "building"
	Failed    = "failed"
	Cancelled = "cancelled" //
	Done      = "released"
	Gone      = "gone"    // built, but the release was deleted
	Unknown   = "unknown" // GitHub or the remote didn't tell
)

// Build is a tag, and what became of it. The addresses are empty if there is
// nothing to see there.
type Build struct {
	Tag     string    `json:"tag"`
	Commit  string    `json:"commit"`
	Made    time.Time `json:"made"`
	State   string    `json:"state"`
	Title   string    `json:"title"` // of the release
	Release string    `json:"release"`
	Run     string    `json:"run"`
	Page    string    `json:"page"` // of the tag
}

type release struct {
	Tag  string `json:"tag_name"`
	Name string `json:"name"`
	Page string `json:"html_url"`
}

// Builds lists the newest tags of the app with what GitHub knows about them.
// If GitHub or the remote didn't answer there is a mistake too, and less in the
// list.
func (r *Repo) Builds(ctx context.Context, api, token string) ([]Build, error) {
	here, err := r.tags(ctx, "")
	if err != nil {
		return nil, err
	}
	remote, err := r.Remote(ctx)
	if err != nil {
		return nil, err
	}
	page := r.GitHub(ctx, remote)
	there, wrong := r.tags(ctx, remote)
	told := wrong == nil
	list := here
	for _, t := range there {
		if !slices.ContainsFunc(here, func(h ref) bool { return h.tag == t.tag }) {
			list = append(list, t)
		}
	}
	slices.SortFunc(list, func(a, b ref) int { return strings.Compare(b.tag, a.tag) })
	list = list[:min(len(list), 30)]

	var releases []release
	var runs struct {
		List []struct {
			Tag        string `json:"head_branch"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			Page       string `json:"html_url"`
		} `json:"workflow_runs"`
	}
	known := false
	if name, ok := strings.CutPrefix(page, "https://github.com/"); ok && len(list) > 0 {
		err := ask(ctx, api, "/repos/"+name+"/releases?per_page=100", token, &releases)
		if err == nil {
			// It doesn't know the workflow before the first build
			err = ask(ctx, api, "/repos/"+name+"/actions/workflows/"+path.Base(r.File())+"/runs?per_page=100", token, &runs)
			if errors.Is(err, errNotFound) {
				err = nil
			}
		} else if errors.Is(err, errNotFound) && token == "" {
			err = errors.New("GitHub doesn't show this repository to everybody. To see its builds here, sign in with gh auth login")
		}
		known = err == nil
		wrong = cmp.Or(wrong, err)
	}

	out := make([]Build, 0, len(list))
	for _, t := range list {
		b := Build{Tag: t.tag, Commit: t.commit, State: Unknown}
		b.Made, _ = time.Parse("20060102-150405", t.tag[len(t.tag)-len("20060102-150405"):])
		pushed := slices.ContainsFunc(there, func(o ref) bool { return o.tag == t.tag })
		if page != "" && pushed {
			b.Page = page + "/tree/" + t.tag
		}
		at := slices.IndexFunc(releases, func(x release) bool { return x.Tag == t.tag })
		if known && pushed {
			b.State = Waiting
		}
		for _, run := range runs.List { // the newest is first
			if run.Tag != t.tag {
				continue
			}
			b.Run = run.Page
			switch {
			case run.Status != "completed":
				b.State = Building
			case run.Conclusion == "success":
				b.State = Gone
			case run.Conclusion == "cancelled":
				b.State = Cancelled
			default:
				b.State = Failed
			}
			break
		}
		if at >= 0 {
			b.State, b.Title, b.Release = Done, releases[at].Name, releases[at].Page
		}
		if told && !pushed {
			b.State = Local
		}
		out = append(out, b)
	}
	return out, wrong
}
