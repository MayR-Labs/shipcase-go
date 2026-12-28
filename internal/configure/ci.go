package configure

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/ci"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
)

// ciState is what the page shows about builds on GitHub. It is made without
// asking GitHub, which can take a while.
type ciState struct {
	Problem  string   `json:"problem"`  // why GitHub can't be used at all
	File     string   `json:"file"`     // the workflow
	Workflow string   `json:"workflow"` // none, differs (from what we make now) or same
	Each     bool     `json:"each"`     // it uses a computer for each system
	Commit   string   `json:"commit"`
	Subject  string   `json:"subject"`
	Changes  []string `json:"changes"` // what is not committed
	Blocked  string   `json:"blocked"` // why there can't be a build now, besides the changes
	Systems  []string `json:"systems"` // that the commit is built for
	Tag      string   `json:"tag"`     // of the commit, if it has one
	Page     string   `json:"page"`    // of the repository
	EnvFiles []string `json:"envFiles"`
	Sign     bool     `json:"sign"`
	Notary   bool     `json:"notary"`
	NoLock   bool     `json:"noLock"`
}

func (s *Server) repo(ctx context.Context) (*ci.Repo, error) {
	r, err := ci.Open(ctx, s.dir)
	if err == nil {
		r.Quiet = true
	}
	return r, err
}

// workflow is the file that ci:setup would make now
func (s *Server) workflow(ctx context.Context, r *ci.Repo, each bool) (text string, setup ci.Setup, lock bool, err error) {
	c, err := config.Read(s.dir)
	if err != nil {
		return
	}
	if _, err = ci.Jobs(c, each); err != nil {
		return
	}
	app, err := project.Detect(s.dir, c.Framework)
	if err != nil {
		return
	}
	setup, lock = ci.NewSetup(ctx, r, app, c, each, s.version)
	text, err = setup.Workflow()
	return
}

func (s *Server) ci(_ http.ResponseWriter, req *http.Request) (any, error) {
	ctx, cancel := context.WithTimeout(req.Context(), 20*time.Second)
	defer cancel()
	out := &ciState{Changes: []string{}, Systems: []string{}, EnvFiles: []string{}}
	r, err := s.repo(ctx)
	if err != nil {
		out.Problem = err.Error()
		return out, nil
	}
	remote, err := r.Remote(ctx)
	if err != nil {
		out.Problem = err.Error()
		return out, nil
	}
	if out.Page = r.GitHub(ctx, remote); out.Page == "" {
		out.Problem = remote + " is not on github.com, and only GitHub can run these builds"
		return out, nil
	}

	out.File, out.Workflow = r.File(), "none"
	old, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(r.File())))
	if err == nil {
		out.Workflow, out.Each = "differs", strings.Contains(string(old), "--each-system")
	}
	text, setup, lock, err := s.workflow(ctx, r, out.Each)
	if err != nil {
		out.Blocked = err.Error()
	} else {
		if text == string(old) {
			out.Workflow = "same"
		}
		out.Sign, out.Notary, out.NoLock = setup.Sign, setup.NotaryProfile != "", !lock
	}
	out.EnvFiles = append(out.EnvFiles, ci.EnvFiles(ctx, r)...)
	if out.Commit, err = r.Head(ctx); err != nil {
		out.Blocked = err.Error()
		return out, nil
	}
	out.Subject = r.Subject(ctx, out.Commit)
	changes, err := r.Changes(ctx)
	if err != nil {
		return nil, err
	}
	out.Changes = append(out.Changes, changes...)
	if p, err := r.Prepare(ctx); err == nil {
		out.Systems, out.Tag = p.Systems, p.Tag
	} else if out.Blocked == "" && !errors.Is(err, ci.ErrNoWorkflow) {
		out.Blocked = err.Error()
	}
	return out, nil
}

func (s *Server) ciBuilds(_ http.ResponseWriter, req *http.Request) (any, error) {
	ctx, cancel := context.WithTimeout(req.Context(), 40*time.Second)
	defer cancel()
	r, err := s.repo(ctx)
	if err != nil {
		return nil, err
	}
	token := ci.Token(ctx)
	builds, err := r.Builds(ctx, s.github, token)
	if builds == nil {
		builds = []ci.Build{}
	}
	problem := ""
	if err != nil {
		problem = err.Error()
	}
	// Without a key GitHub answers only 60 times an hour, so then the page
	// doesn't ask by itself
	return map[string]any{"builds": builds, "problem": problem, "signedIn": token != ""}, nil
}

// ciSetup writes the workflow
func (s *Server) ciSetup(w http.ResponseWriter, req *http.Request) (any, error) {
	q, err := read[struct{ Each bool }](w, req)
	if err != nil {
		return nil, err
	}
	r, err := s.repo(req.Context())
	if err != nil {
		return nil, err
	}
	text, _, _, err := s.workflow(req.Context(), r, q.Each)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(r.Dir, filepath.FromSlash(r.File()))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	return struct{}{}, os.WriteFile(file, []byte(text), 0o644)
}

// ciBuild tags the commit that the page showed, and pushes the tag
func (s *Server) ciBuild(w http.ResponseWriter, req *http.Request) (any, error) {
	q, err := read[struct {
		Commit string
		Again  bool
	}](w, req)
	if err != nil {
		return nil, err
	}
	s.pushing.Lock() // two clicks are one build
	defer s.pushing.Unlock()
	ctx, cancel := context.WithTimeout(req.Context(), 3*time.Minute)
	defer cancel()
	r, err := s.repo(ctx)
	if err != nil {
		return nil, err
	}
	tag, err := r.Start(ctx, q.Commit, q.Again, time.Now())
	return map[string]string{"tag": tag}, err
}
