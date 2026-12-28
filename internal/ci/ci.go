// Package ci makes the GitHub Actions workflow that builds an app when a tag is
// pushed, and decides what that workflow does.
package ci

import (
	_ "embed"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

// App is an app in a repository. Folder is where it is, from the top of the
// repository, with slashes. It is "." for an app at the top.
type App struct{ Folder string }

// prefix is how the tags for builds start
const prefix = "shipcase-build"

var notInTag = regexp.MustCompile(`[^a-z0-9]+`)

// slug tells the apps of one repository apart. It is empty at the top.
func (a App) slug() string {
	return strings.Trim(notInTag.ReplaceAllString(strings.ToLower(a.Folder), "-"), "-")
}

func (a App) named(s string) string {
	if a.slug() != "" {
		s += "-" + a.slug()
	}
	return s
}

// File is the app's workflow, from the top of the repository
func (a App) File() string { return path.Join(".github", "workflows", a.named("shipcase")+".yml") }

// Tag is the name of the tag for a build that starts now
func (a App) Tag(now time.Time) string {
	return a.named(prefix) + "-" + now.UTC().Format("20060102-150405")
}

// Pattern is what GitHub compares tags with. The two numbers keep the tags of
// an app in the folder shop-2 away from those of one in shop.
func (a App) Pattern() string { return a.named(prefix) + "-[0-9]+-[0-9]+" }

// Owns tells whether a tag is one for this app
func (a App) Owns(tag string) bool {
	return regexp.MustCompile("^" + a.Pattern() + "$").MatchString(tag)
}

// Job is one computer of GitHub, and what is packed on it
type Job struct {
	ID      string `json:"id"`
	Runner  string `json:"runner"`
	Targets string `json:"targets"` // with commas between them
	Sign    bool   `json:"sign"`    // whether it needs the certificate for Macs
}

// Signs tells whether the app is signed with a certificate. The identity "-" is
// none.
func Signs(c *config.Config) bool { return c.Mac.SignIdentity != "" && c.Mac.SignIdentity != "-" }

// Jobs divides the targets over as few computers as will do. One with Linux can
// pack for every system, but bytecode has to be made on its own kind of system,
// and signing needs a Mac. each gives every target its own kind, for packages
// with compiled code that npm has no other version of.
func Jobs(c *config.Config, each bool) ([]Job, error) {
	targets, err := target.Parse(c.Targets)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("%s has no targets. Choose the systems to build for with shipcase configure", config.File)
	}
	jobs := []Job{}
	for _, t := range targets {
		id, runner := "all", "ubuntu-latest"
		mac := t.OS == "darwin"
		switch {
		case each && t == target.Target{OS: "darwin", Arch: "amd64"}:
			id, runner = "mac-intel", "macos-26-intel"
		case mac && (each || c.Bytecode || c.Mac.SignIdentity != ""): // it can run what is for Intel too
			id, runner = "mac", "macos-latest"
		case !each && !c.Bytecode:
		case t.OS == "windows":
			id, runner = "windows", "windows-latest"
		case t.Arch == "arm64":
			id, runner = "linux-arm", "ubuntu-24.04-arm"
		default:
			id = "linux"
		}
		i := slices.IndexFunc(jobs, func(j Job) bool { return j.ID == id })
		if i < 0 {
			jobs = append(jobs, Job{ID: id, Runner: runner, Targets: t.String(), Sign: mac && Signs(c)})
			continue
		}
		jobs[i].Targets += "," + t.String()
	}
	return jobs, nil
}

// Setup is everything about a project that its workflow has to know. What is
// in shipcase.json is not here, because the workflow reads that when it runs.
type Setup struct {
	App
	Ref  string // version of the shipcase action
	Each bool   // see Jobs

	Manager        string // npm, pnpm, yarn or bun
	ManagerVersion string // for pnpm. Empty if package.json says it
	Install        string // the command that installs the packages
	InstallIn      string // where to run that, from the top of the repository
	NodeFile       string // such as .nvmrc, from the top of the repository
	NodeVersion    string // if there is no such file

	Sign          bool
	NotaryProfile string
}

//go:embed workflow.yml
var workflow string

var page = template.Must(template.New("").Delims("[[", "]]").Funcs(template.FuncMap{
	"quote": func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" },
}).Parse(workflow))

// Workflow is the text of the file
func (s Setup) Workflow() (string, error) {
	var b strings.Builder
	err := page.Execute(&b, s)
	return b.String(), err
}
