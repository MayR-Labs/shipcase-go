package cli

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/ci"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/spf13/cobra"
)

func ciSetupCommand() *cobra.Command {
	var force, each bool
	c := &cobra.Command{
		Use: "ci:setup [folder]", Short: "Have GitHub Actions build the app", Args: cobra.MaximumNArgs(1),
		Long: `Adds a workflow for GitHub Actions to the repository. It builds the app the way
` + config.File + ` says, and puts the programs in a release on GitHub.

It only runs for the tags that shipcase ci:build makes, and once for each.`,
		Example: "  shipcase ci:setup\n  shipcase ci:setup apps/shop\n  shipcase ci:setup --each-system",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			if !exists(filepath.Join(dir, config.File)) {
				return notSetUp(args)
			}
			s := &ciSetup{dir: dir, args: args, force: force, each: each, ask: asker(cmd), log: cmd.ErrOrStderr()}
			return s.run(cmd.Context())
		},
	}
	c.Flags().BoolVar(&each, "each-system", false, "build for each system on a computer of that kind. For apps with packages such as better-sqlite3. It takes more of your minutes")
	c.Flags().BoolVar(&force, "force", false, "replace the workflow, if there is one already")
	return c
}

func ciBuildCommand() *cobra.Command {
	b := &ciBuild{now: time.Now}
	c := &cobra.Command{
		Use: "ci:build [folder]", Short: "Start a build on GitHub, with a tag", Args: cobra.MaximumNArgs(1),
		Long: `Puts a tag such as shipcase-build-20261228-191500 on the last commit, and asks
whether to push it. GitHub then builds that commit, and makes a release with the
programs. Everything has to be committed first.

Set it up once with shipcase ci:setup.`,
		Example: "  shipcase ci:build\n  shipcase ci:build --push",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			b.dir, b.args, b.ask, b.log = dir, args, asker(cmd), cmd.ErrOrStderr()
			return b.run(cmd.Context())
		},
	}
	c.Flags().BoolVar(&b.push, "push", false, "push the tag without asking")
	c.Flags().BoolVar(&b.again, "again", false, "build this commit again, if it was built before")
	return c
}

// ciPlanCommand is for the workflow, and not for people
func ciPlanCommand() *cobra.Command {
	var each bool
	c := &cobra.Command{
		Use: "ci:plan [folder]", Short: "Decide what the workflow does", Args: cobra.MaximumNArgs(1), Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			if !exists(filepath.Join(dir, config.File)) {
				return notSetUp(args)
			}
			return ciPlan(cmd.Context(), dir, each, cmd.ErrOrStderr())
		},
	}
	c.Flags().BoolVar(&each, "each-system", false, "")
	return c
}

// asker asks a question that is answered with yes or no. It is nil if nobody
// is there to answer.
func asker(cmd *cobra.Command) func(string) bool {
	if !canAsk() {
		return nil
	}
	in := bufio.NewReader(cmd.InOrStdin())
	return func(question string) bool {
		fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N] ", question)
		line, _ := in.ReadString('\n')
		line = strings.ToLower(strings.TrimSpace(line))
		return line == "y" || line == "yes"
	}
}

type ciSetup struct {
	dir         string
	args        []string
	force, each bool
	ask         func(string) bool
	log         io.Writer
}

func (s *ciSetup) say(format string, a ...any) { fmt.Fprintf(s.log, format+"\n", a...) }

func (s *ciSetup) run(ctx context.Context) error {
	c, err := config.Read(s.dir)
	if err != nil {
		return err
	}
	if _, err := ci.Jobs(c, s.each); err != nil {
		return err
	}
	app, err := project.Detect(s.dir, c.Framework)
	if err != nil {
		return err
	}
	repo, err := ci.Open(ctx, s.dir)
	if err != nil {
		return err
	}
	setup, hasLock := ci.NewSetup(ctx, repo, app, c, s.each, version())
	text, err := setup.Workflow()
	if err != nil {
		return err
	}
	file := filepath.Join(repo.Dir, filepath.FromSlash(repo.File()))
	old, err := os.ReadFile(file)
	switch {
	case err == nil && string(old) == text:
		s.say("%s is up to date.", repo.File())
	case err == nil && !s.force && s.ask == nil:
		return fmt.Errorf("%s is there already, and differs. To replace it, use --force", repo.File())
	case err == nil && !s.force && !s.ask(fmt.Sprintf("%s is there already, and differs. Replace it?", repo.File())):
		s.say("Nothing was changed.")
		return nil
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return err
	default:
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			return err
		}
		s.say("Made %s. It builds the app on GitHub, and makes a release with the programs.", repo.File())
	}

	if !hasLock {
		s.say("\nThe project has no lock file, so GitHub may get newer packages than you have. Commit one.")
	}
	if setup.Ref == "main" {
		s.say("\nThis shipcase is not a release, so the workflow uses the newest one.")
	}
	if names := ci.EnvFiles(ctx, repo); names != nil {
		s.say("\nGit doesn't have %s, so GitHub doesn't either. If the build needs settings from there, put those lines in a secret of the repository, named SHIPCASE_ENV.", strings.Join(names, " and "))
	}
	if setup.Sign {
		names := "MAC_CERTIFICATE and MAC_CERTIFICATE_PASSWORD"
		if setup.NotaryProfile != "" {
			names = "MAC_CERTIFICATE, MAC_CERTIFICATE_PASSWORD, APPLE_ID, APPLE_TEAM_ID and APPLE_APP_PASSWORD"
		}
		s.say("\nTo sign the app for Macs, the repository needs the secrets %s. The workflow tells what goes in them.", names)
	}
	s.say("\nCommit it, and then start a build with:\n  %s\nIn a public repository, everybody can download the releases.", command("ci:build", s.args))
	return nil
}

type ciBuild struct {
	dir         string
	args        []string
	push, again bool
	ask         func(string) bool
	now         func() time.Time
	log         io.Writer
}

func (b *ciBuild) say(format string, a ...any) { fmt.Fprintf(b.log, format+"\n", a...) }

func (b *ciBuild) run(ctx context.Context) error {
	repo, err := ci.Open(ctx, b.dir)
	if err != nil {
		return err
	}
	p, err := repo.Prepare(ctx)
	switch {
	case errors.Is(err, ci.ErrNoOptions):
		return notSetUp(b.args)
	case errors.Is(err, ci.ErrNoWorkflow):
		return fmt.Errorf("%w. Set that up first:\n  %s", err, command("ci:setup", b.args))
	case errors.Is(err, ci.ErrOldWorkflow):
		return fmt.Errorf("%w. Renew it, and commit it:\n  %s", err, command("ci:setup --force", b.args))
	case err != nil:
		return err
	}
	if len(p.Changes) > 0 {
		b.say("These changes are not committed:")
		for i, line := range p.Changes {
			if i == 10 {
				b.say("  and %d more", len(p.Changes)-i)
				break
			}
			b.say("  %s", line)
		}
		b.say("")
		return ci.ErrChanges
	}
	b.say("GitHub will build commit %s for %s.", p.Commit[:7], strings.Join(p.Systems, ", "))

	tag := p.Tag
	if tag != "" {
		pushed, err := repo.Pushed(ctx, p.Remote, tag)
		if err != nil {
			return fmt.Errorf("%s didn't tell whether it has %s: %w", p.Remote, tag, err)
		}
		switch {
		case !pushed:
			b.say("\nIt has the tag %s already, which is not pushed yet.", tag)
		case b.again || b.ask != nil && b.ask(fmt.Sprintf("\nThis commit was built already, for the tag %s. Build it again?", tag)):
			tag = ""
		default:
			b.say("\nNothing to do: this commit has the tag %s, which is pushed.%s\nTo build it again, use --again.", tag, link("\nIts release is at %s/releases/tag/%s, once it is built.", p.Page, tag))
			return nil
		}
	}
	if tag == "" {
		tag = repo.Tag(b.now())
		if err := repo.AddTag(ctx, tag, p.Commit); err != nil {
			return err
		}
		b.say("\nAdded the tag %s.", tag)
	}

	if !b.push && (b.ask == nil || !b.ask(fmt.Sprintf("Push it to %s, to start the build?", p.Remote))) {
		b.say("\nIt is not pushed. To start the build later, run:\n  git push %s %s\nOr take the tag away:\n  git tag -d %s", p.Remote, tag, tag)
		return nil
	}
	if err := repo.Push(ctx, p.Remote, tag, b.log); err != nil {
		return fmt.Errorf("git could not push the tag. It is still on this computer, so you can try again with the same command: %w", err)
	}
	b.say("\nPushed. GitHub is building the app now.%s", link("\n  The build:   %s/actions\n  The release: %s/releases/tag/%s, when it is done", p.Page, p.Page, tag))
	if p.Page == "" {
		b.say("%s is not on github.com. The workflow only works on GitHub.", p.Remote)
	}
	return nil
}

// link is text about a page, or nothing if there is no page
func link(format, page string, a ...any) string {
	if page == "" {
		return ""
	}
	return fmt.Sprintf(format, append([]any{page}, a...)...)
}

// ciPlan tells the workflow which computers to use, or none if the tag has a
// release already
func ciPlan(ctx context.Context, dir string, each bool, log io.Writer) error {
	out, tag := os.Getenv("GITHUB_OUTPUT"), os.Getenv("GITHUB_REF_NAME")
	if out == "" || os.Getenv("GITHUB_REF_TYPE") != "tag" {
		return errors.New("shipcase ci:plan is for the workflow that shipcase ci:setup makes, and only for tags. To start a build, run shipcase ci:build")
	}
	c, err := config.Read(dir)
	if err != nil {
		return err
	}
	done, err := ci.Released(ctx, cmp.Or(os.Getenv("GITHUB_API_URL"), ci.API), os.Getenv("GITHUB_REPOSITORY"), tag, os.Getenv("GITHUB_TOKEN"))
	if err != nil {
		return err
	}
	jobs := []ci.Job{}
	if done {
		fmt.Fprintf(log, "::notice::%s has a release already, so nothing is built. To build it again, delete the release and run this again.\n", tag)
	} else if jobs, err = ci.Jobs(c, each); err != nil {
		return err
	}
	for _, j := range jobs {
		fmt.Fprintf(log, "%s on %s\n", j.Targets, j.Runner)
	}
	b, err := json.Marshal(jobs)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "jobs=%s\n", b)
	return errors.Join(err, f.Close())
}
