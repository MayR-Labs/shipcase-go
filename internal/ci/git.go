package ci

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Repo is the git repository that an app is in
type Repo struct {
	Dir string // its top folder
	App
	Quiet bool // git asks for no passwords, and fails without them
}

// Open finds the repository of the app in dir
func Open(ctx context.Context, dir string) (*Repo, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, errors.New("git was not found on this computer")
	}
	r := &Repo{Dir: dir}
	top, err := r.git(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("%s is not in a git repository. Make one with git init, and put it on GitHub", dir)
	}
	if r.Dir, err = filepath.EvalSymlinks(filepath.FromSlash(top)); err != nil {
		return nil, err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil { // as the top is
		return nil, err
	}
	rel, err := filepath.Rel(r.Dir, dir)
	if err != nil {
		return nil, err
	}
	r.Folder = filepath.ToSlash(rel)
	return r, nil
}

// git runs git and returns what it says
func (r *Repo) git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Dir
	cmd.Env = r.env(ctx)
	out, err := cmd.Output()
	var failed *exec.ExitError
	if errors.As(err, &failed) && len(failed.Stderr) > 0 {
		err = errors.New(strings.TrimSpace(string(failed.Stderr)))
	}
	return strings.TrimRight(string(out), "\r\n"), err
}

// env is what git runs with. Nil is the usual.
func (r *Repo) env(ctx context.Context) []string {
	if !r.Quiet {
		return nil
	}
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" && exec.CommandContext(ctx, "git", "-C", r.Dir, "config", "core.sshCommand").Run() != nil {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

// Path is where a file of the app is, from the top of the repository
func (r *Repo) Path(name string) string { return path.Join(r.Folder, filepath.ToSlash(name)) }

// Head is the commit that is checked out, or an error if there is none yet
func (r *Repo) Head(ctx context.Context) (string, error) {
	commit, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return "", errors.New("nothing is committed in this repository yet, and GitHub builds a commit")
	}
	return commit, nil
}

// Subject is the first line of what a commit says
func (r *Repo) Subject(ctx context.Context, commit string) string {
	s, _ := r.git(ctx, "log", "-1", "--format=%s", commit)
	return s
}

// Committed returns a file as it is in the last commit. The path is from the
// top of the repository.
func (r *Repo) Committed(ctx context.Context, file string) ([]byte, bool) {
	cmd := exec.CommandContext(ctx, "git", "cat-file", "blob", "HEAD:"+file)
	cmd.Dir = r.Dir
	b, err := cmd.Output()
	return b, err == nil
}

// Changes lists what is not in the last commit, the way git status does
func (r *Repo) Changes(ctx context.Context) ([]string, error) {
	out, err := r.git(ctx, "status", "--porcelain")
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// Remote is where to push to: origin, or the only one there is
func (r *Repo) Remote(ctx context.Context) (string, error) {
	out, err := r.git(ctx, "remote")
	if err != nil {
		return "", err
	}
	names := strings.Fields(out)
	switch {
	case slices.Contains(names, "origin"):
		return "origin", nil
	case len(names) == 1:
		return names[0], nil
	case len(names) == 0:
		return "", errors.New("this repository is not on GitHub yet. Make one there, and add it with git remote add origin")
	}
	return "", fmt.Errorf("git has no remote named origin, so it isn't clear where to push to. There are %s", strings.Join(names, ", "))
}

var onGitHub = regexp.MustCompile(`^(?:https?://(?:[^/@]*@)?|ssh://git@|git@)github\.com(?::\d+)?[:/]([\w.-]+/[\w.-]+?)(?:\.git)?/?$`)

// GitHub is the address of the repository's page, or empty if the remote is
// somewhere else
func (r *Repo) GitHub(ctx context.Context, remote string) string {
	url, err := r.git(ctx, "remote", "get-url", remote)
	if err != nil {
		return ""
	}
	if m := onGitHub.FindStringSubmatch(url); m != nil {
		return "https://github.com/" + m[1]
	}
	return ""
}

// ref is a tag that a repository has, and its commit
type ref struct{ tag, commit string }

// tags are those for builds of this app, here or on a remote. The newest is
// first: the time is in the name.
func (r *Repo) tags(ctx context.Context, remote string) ([]ref, error) {
	args := []string{"for-each-ref", "--format=%(objectname) %(refname)", "refs/tags/" + prefix + "*"}
	if remote != "" {
		args = []string{"ls-remote", remote, "refs/tags/" + prefix + "*"}
	}
	out, err := r.git(ctx, args...)
	if err != nil {
		return nil, err
	}
	var list []ref
	for line := range strings.Lines(out) {
		if f := strings.Fields(line); len(f) == 2 {
			if tag := strings.TrimPrefix(f[1], "refs/tags/"); r.Owns(tag) {
				list = append(list, ref{tag, f[0]})
			}
		}
	}
	slices.SortFunc(list, func(a, b ref) int { return strings.Compare(b.tag, a.tag) })
	return list, nil
}

// Built is the newest tag for a build of this app that the last commit has, or
// empty if there is none
func (r *Repo) Built(ctx context.Context) (string, error) {
	out, err := r.git(ctx, "tag", "--points-at", "HEAD")
	if err != nil {
		return "", err
	}
	tags := slices.DeleteFunc(strings.Fields(out), func(t string) bool { return !r.Owns(t) })
	if len(tags) == 0 {
		return "", nil
	}
	return slices.Max(tags), nil // the time is in the name
}

// Pushed asks the remote whether it has a tag
func (r *Repo) Pushed(ctx context.Context, remote, tag string) (bool, error) {
	out, err := r.git(ctx, "ls-remote", remote, "refs/tags/"+tag)
	return out != "", err
}

// AddTag puts a tag on a commit. Those who sign their tags would be
// asked for a message here, so this one isn't signed.
func (r *Repo) AddTag(ctx context.Context, tag, commit string) error {
	_, err := r.git(ctx, "-c", "tag.gpgSign=false", "tag", tag, commit)
	return err
}

// Push pushes one tag and nothing else
func (r *Repo) Push(ctx context.Context, remote, tag string, log io.Writer) error {
	ref := "refs/tags/" + tag
	cmd := exec.CommandContext(ctx, "git", "push", remote, ref+":"+ref)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = r.Dir, r.env(ctx), log, log
	if !r.Quiet {
		cmd.Stdin = os.Stdin
	}
	return cmd.Run()
}
