package ci

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/noderuntime"
	"github.com/MayR-Labs/shipcase-go/internal/project"
)

func there(path string) bool { _, err := os.Stat(path); return err == nil }

// Same tells whether a workflow file has this text. Git on Windows changes the
// ends of lines, which makes no difference to GitHub.
func Same(file []byte, text string) bool {
	return strings.ReplaceAll(string(file), "\r\n", "\n") == text
}

var isRelease = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// NewSetup finds out what the workflow has to know. It also tells whether the
// repository has a lock file. version is the one of this shipcase.
func NewSetup(ctx context.Context, repo *Repo, app *project.Project, c *config.Config, each bool, version string) (Setup, bool) {
	s := Setup{App: repo.App, Ref: "main", Each: each, InstallIn: repo.Folder, Sign: Signs(c)}
	if s.Sign {
		s.NotaryProfile = c.Mac.NotaryProfile
	}
	if isRelease.MatchString(version) {
		s.Ref = version
	}

	manager, lock := app.Manager()
	in, err := filepath.Rel(repo.Dir, lock)
	hasLock := lock != "" && err == nil && filepath.IsLocal(in)
	if !hasLock {
		manager, lock = "npm", app.Dir
	} else {
		s.InstallIn = filepath.ToSlash(in)
	}
	s.Manager = manager
	says := packageManager(lock)
	switch manager {
	case "pnpm":
		s.Install = "pnpm install --frozen-lockfile"
		if !strings.HasPrefix(says, "pnpm@") {
			s.ManagerVersion = cmp.Or(major(ctx, "pnpm"), "latest")
		}
	case "yarn":
		s.Install = "yarn install --frozen-lockfile"
		if there(filepath.Join(lock, ".yarnrc.yml")) || strings.HasPrefix(says, "yarn@") && !strings.HasPrefix(says, "yarn@1.") {
			s.Install = "npm install --global corepack && corepack enable && yarn install --immutable"
		}
	case "bun":
		s.Install = "bun install --frozen-lockfile"
	default:
		s.Install = map[bool]string{true: "npm ci", false: "npm install"}[hasLock]
	}

	// The same Node as here, because the app was tried with it
	for dir := app.Dir; filepath.IsLocal(rel(repo.Dir, dir)) && s.NodeFile == ""; dir = filepath.Dir(dir) {
		for _, name := range []string{".nvmrc", ".node-version"} {
			if s.NodeFile == "" && there(filepath.Join(dir, name)) {
				s.NodeFile = filepath.ToSlash(rel(repo.Dir, filepath.Join(dir, name)))
			}
		}
	}
	if s.NodeVersion = strings.TrimPrefix(c.NodeVersion, "v"); s.NodeVersion == "" {
		s.NodeVersion = "lts/*"
		if v, err := noderuntime.Local(ctx); err == nil {
			s.NodeVersion, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), ".")
		}
	}
	return s, hasLock
}

// rel is filepath.Rel, with an answer that is not local if there is none
func rel(base, to string) string {
	r, err := filepath.Rel(base, to)
	if err != nil {
		return ".."
	}
	return r
}

// packageManager is what package.json says about it, such as pnpm@12.1.0
func packageManager(dir string) string {
	var pkg struct{ PackageManager string }
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		_ = json.Unmarshal(b, &pkg)
	}
	return pkg.PackageManager
}

// major is the version of a program on this computer, up to the first dot
func major(ctx context.Context, program string) string {
	out, err := exec.CommandContext(ctx, program, "--version").Output()
	if err != nil {
		return ""
	}
	return regexp.MustCompile(`^\d+`).FindString(strings.TrimSpace(string(out)))
}

// EnvFiles are the .env files that builds read and git doesn't have
func EnvFiles(ctx context.Context, repo *Repo) []string {
	var out []string
	for _, name := range []string{".env", ".env.production", ".env.local", ".env.production.local"} {
		if _, ok := repo.Committed(ctx, repo.Path(name)); !ok && there(filepath.Join(repo.Dir, filepath.FromSlash(repo.Path(name)))) {
			out = append(out, name)
		}
	}
	return out
}
