package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"charm.land/huh/v2"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"golang.org/x/term"
)

// questions are the options that nobody chose yet, with the usual answers.
// The framework is not among them while there is only one.
type questions struct {
	askTargets, askNode, askBytecode, askWindow bool

	targets        []target.Target
	node, bytecode bool
	window         string
}

// canBytecode tells whether this computer can make bytecode for the targets,
// and whether there is Node to go with it
func (q *questions) canBytecode() bool {
	return q.node && len(q.targets) > 0 && !slices.ContainsFunc(q.targets, func(t target.Target) bool { return !t.RunsOn(target.Host()) })
}

// choose settles the targets, Node and bytecode. It asks for what is not in a
// flag or the project's file, if there is somebody to ask.
func (p *packer) choose() ([]target.Target, error) {
	targets, err := target.Parse(p.Targets)
	if err != nil {
		return nil, err
	}
	if p.Bytecode && !p.IncludeNode {
		if p.Set["includeNode"] {
			return nil, errors.New("bytecode only works with the exact Node it was made with, so it needs --include-node")
		}
		p.IncludeNode, p.Set["includeNode"] = true, true
	}
	q := &questions{
		askTargets: len(targets) == 0, askNode: !p.Set["includeNode"], askBytecode: !p.Set["bytecode"], askWindow: !p.Set["window"],
		targets: targets, node: p.IncludeNode, bytecode: p.Bytecode, window: p.Window,
	}
	if q.askTargets && slices.Contains(target.All, target.Host()) {
		q.targets = []target.Target{target.Host()}
	}
	asks := q.askTargets || q.askNode || q.askWindow || q.askBytecode && q.canBytecode()
	if p.ask != nil && asks {
		q.node = q.node || q.askNode
		q.bytecode = q.bytecode || q.askBytecode
		if err := p.ask(q); err != nil {
			return nil, err
		}
		if q.askBytecode && !q.canBytecode() {
			if q.bytecode = false; q.node {
				p.say("The server code stays plain JavaScript, because this computer can't make bytecode for all of these systems.")
			}
		}
		p.IncludeNode, p.Bytecode, p.Window = q.node, q.bytecode, q.window
		if !p.init {
			p.say("To do this again without questions:\n  %s\n", q.command(os.Args[1:]))
		}
	}
	if len(q.targets) == 0 {
		return nil, fmt.Errorf("choose a system with --target. The choices are %s", strings.Join(target.Names(), ", "))
	}
	return q.targets, nil
}

// command is what gives the same answers without being asked
func (q *questions) command(args []string) string {
	out := []string{"shipcase"}
	for _, a := range args {
		if strings.ContainsAny(a, " \t\"'$&|;()<>*?`\\") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out = append(out, a)
	}
	if q.askTargets && len(q.targets) == len(target.All) {
		out = append(out, "--all-targets")
	} else if q.askTargets {
		var names []string
		for _, t := range q.targets {
			names = append(names, t.String())
		}
		out = append(out, "--target "+strings.Join(names, ","))
	}
	flag := func(asked bool, name string, on bool) {
		if asked && on {
			out = append(out, name)
		} else if asked {
			out = append(out, name+"=false")
		}
	}
	flag(q.askNode, "--include-node", q.node)
	flag(q.askBytecode, "--bytecode", q.bytecode)
	if q.askWindow {
		out = append(out, "--window "+q.window)
	}
	return strings.Join(out, " ")
}

// canAsk tells whether a person is at the other end
func canAsk() bool {
	return os.Getenv("CI") == "" && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

func askTerminal(q *questions) error {
	var systems []huh.Option[target.Target]
	for _, t := range target.All {
		systems = append(systems, huh.NewOption(fmt.Sprintf("%-23s %s", t.Label(), t), t))
	}
	form := huh.NewForm(
		huh.NewGroup(huh.NewMultiSelect[target.Target]().
			Title("Which systems do you want to pack for?").
			Description("Space ticks one, Ctrl+A ticks all, Enter goes on").
			Options(systems...).
			Height(len(systems)+2). // with the two lines above, or some are hidden
			Validate(func(ts []target.Target) error {
				if len(ts) == 0 {
					return errors.New("tick at least one, with Space")
				}
				return nil
			}).
			Value(&q.targets)).
			WithHide(!q.askTargets),
		huh.NewGroup(huh.NewConfirm().
			Title("Put Node inside?").
			Description("The client then doesn't have to install it. Adds about 45 MB.").
			Value(&q.node)).
			WithHide(!q.askNode),
		huh.NewGroup(huh.NewConfirm().
			Title("Compile the server code to bytecode?").
			Description("The client then gets no source. Hard to copy, but not impossible.").
			Value(&q.bytecode)).
			WithHideFunc(func() bool { return !q.askBytecode || !q.canBytecode() }),
		huh.NewGroup(huh.NewSelect[string]().
			Title("How do people open the app?").
			Description("For a server, choose the browser.").
			Options(
				huh.NewOption("In their browser", config.NoWindow),
				huh.NewOption("In its own window, with the web view of their system. Adds about 1 MB", config.WebView),
				huh.NewOption("In its own window, with Electron, which has its own Chromium. Adds over 100 MB", config.Electron),
			).
			Value(&q.window)).
			WithHide(!q.askWindow),
	).WithOutput(os.Stderr).WithAccessible(os.Getenv("ACCESSIBLE") != "" || os.Getenv("TERM") == "dumb")
	err := form.Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return errors.New("stopped. Nothing was packed")
	}
	return err
}
