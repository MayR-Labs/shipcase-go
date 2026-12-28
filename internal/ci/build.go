package ci

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

// What has to be done before a build. The terminal and the page each tell how.
var (
	ErrNoOptions   = errors.New("there is no " + config.File + " here yet")
	ErrNoWorkflow  = errors.New("GitHub doesn't know how to build this app yet")
	ErrOldWorkflow = errors.New("the workflow is from before the app was signed for Macs")
	ErrChanges     = errors.New("GitHub builds what is committed, so commit your changes first, or put them away with git stash")
)

// Plan is what a build would do
type Plan struct {
	Commit  string
	Systems []string // the ones to build for
	Changes []string // what is not committed. There may be none for a build
	Remote  string
	Page    string // the repository on GitHub, or empty if it is somewhere else
	Tag     string // a tag for a build that the commit has already
}

// Prepare looks at what is needed for a build of the last commit
func (r *Repo) Prepare(ctx context.Context) (*Plan, error) {
	p := &Plan{}
	var err error
	if p.Commit, err = r.Head(ctx); err != nil {
		return nil, err
	}
	c, err := r.check(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := target.Parse(c.Targets)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		p.Systems = append(p.Systems, t.Label())
	}
	if p.Changes, err = r.Changes(ctx); err != nil {
		return nil, err
	}
	if p.Remote, err = r.Remote(ctx); err != nil {
		return nil, err
	}
	p.Page = r.GitHub(ctx, p.Remote)
	p.Tag, err = r.Built(ctx)
	return p, err
}

// Start puts a tag on the commit and pushes it. It uses the tag that the commit
// has, if that was not pushed yet. A commit that was built is only built again
// with again. commit is the one that the person saw.
func (r *Repo) Start(ctx context.Context, commit string, again bool, now time.Time) (string, error) {
	p, err := r.Prepare(ctx)
	switch {
	case err != nil:
		return "", err
	case p.Commit != commit:
		return "", errors.New("there is a newer commit now. Look at it, and start again")
	case len(p.Changes) > 0:
		return "", ErrChanges
	}
	tag := p.Tag
	if tag != "" {
		pushed, err := r.Pushed(ctx, p.Remote, tag)
		if err != nil {
			return "", err
		}
		if pushed && !again {
			return "", fmt.Errorf("this commit was built already, for the tag %s", tag)
		}
		if pushed {
			tag = ""
		}
	}
	if tag == "" {
		tag = r.Tag(now)
		if err := r.AddTag(ctx, tag, p.Commit); err != nil {
			return "", err
		}
	}
	var said bytes.Buffer
	if err := r.Push(ctx, p.Remote, tag, &said); err != nil {
		return "", fmt.Errorf("git could not push the tag %s. It is still on this computer, so you can try again. Git said: %s", tag, strings.TrimSpace(said.String()))
	}
	return tag, nil
}

// check finds what would make the build fail on GitHub, which only has what is
// committed. It returns the options that are.
func (r *Repo) check(ctx context.Context) (*config.Config, error) {
	here := func(file string) bool { return there(filepath.Join(r.Dir, filepath.FromSlash(file))) }
	text, ok := r.Committed(ctx, r.Path(config.File))
	if !ok {
		if !here(r.Path(config.File)) {
			return nil, ErrNoOptions
		}
		return nil, fmt.Errorf("%s is not committed yet, and GitHub needs it", r.Path(config.File))
	}
	c, err := config.Parse(text)
	if err != nil {
		return nil, err
	}
	if _, err := Jobs(c, false); err != nil {
		return nil, err
	}
	workflow, ok := r.Committed(ctx, r.File())
	if !ok {
		if !here(r.File()) {
			return nil, ErrNoWorkflow
		}
		return nil, fmt.Errorf("%s is not committed yet, and GitHub needs it", r.File())
	}
	if Signs(c) && !bytes.Contains(workflow, []byte("MAC_CERTIFICATE")) {
		return nil, ErrOldWorkflow
	}
	for _, f := range []struct{ option, name string }{{"envFile", c.EnvFile}, {"icon", c.Icon}} {
		if f.name == "" {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(f.name)) {
			return nil, fmt.Errorf("%s is %s, which is outside the project, so GitHub doesn't have it", f.option, f.name)
		}
		if _, ok := r.Committed(ctx, r.Path(filepath.Clean(f.name))); !ok {
			more := ""
			if f.option == "envFile" {
				more = ". Its settings are packed in the app as plain text, so there should be no secrets in it"
			}
			return nil, fmt.Errorf("%s is %s, which is not in the last commit, so GitHub doesn't have it. Commit it%s", f.option, f.name, more)
		}
	}
	return c, nil
}
