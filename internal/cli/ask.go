package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"charm.land/huh/v2"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"golang.org/x/term"
)

// questions are the options that nobody chose yet, with the usual answers
type questions struct {
	askTargets, askNode, askBytecode, askWindow, askMac, askWindows, askLinux bool

	targets        []target.Target
	node, bytecode bool
	window, mac    string
	windows, linux string
}

func (q *questions) has(system string) bool {
	return slices.ContainsFunc(q.targets, func(t target.Target) bool { return t.OS == system })
}

// canBytecode tells whether this computer can make bytecode for the targets,
// and whether there is Node to go with it
func (q *questions) canBytecode() bool {
	return q.node && len(q.targets) > 0 && !slices.ContainsFunc(q.targets, func(t target.Target) bool { return !t.RunsOn(target.Host()) })
}

// can tells whether there is a choice in what a system gets
func (q *questions) can(system string) bool { return q.window != config.NoWindow && q.has(system) }

// about says what was found in the folder, and which questions that answers
func (p *packer) about(app *project.Project) {
	p.say("Found %s, made with %s.", app.Name, app.Uses)
	p.noNode, p.noBytecode = !app.Framework.Server, !app.Framework.Bytecode
	if p.noNode {
		if p.IncludeNode {
			p.say("It runs in the browser only, so Node.js is left out.")
		}
		p.IncludeNode = false
	}
}

// decide settles what to pack: with the project's file, if there is one and the
// person wants it, or by asking. It offers to keep new answers.
func (p *packer) decide(app *project.Project) ([]target.Target, error) {
	p.about(app)
	again := false
	if p.pick != nil && p.found {
		p.say("\n%s\n", p.summary())
		n, err := p.pick("Build with "+config.File+"?", "Yes, build with it", "No, let me choose again", "Stop")
		if err != nil {
			return nil, err
		}
		if n == 2 {
			return nil, errStopped
		}
		again = n == 1
	}
	if again {
		for _, option := range []string{"targets", "includeNode", "bytecode", "window", "mac.output", "windows.output", "linux.output"} {
			delete(p.Set, option)
		}
	}
	asked := false
	if ask := p.ask; ask != nil {
		p.ask = func(q *questions) error {
			asked = true
			if again { // start from what the file says
				q.node, q.bytecode = p.IncludeNode, p.Bytecode
			}
			return ask(q)
		}
	}
	targets, err := p.choose()
	if err != nil || !asked || p.pick == nil {
		return targets, err
	}
	question := "Save these choices to " + config.File + "?"
	if p.found {
		question = "Update " + config.File + " with these choices?"
	}
	n, err := p.pick(question, "Yes", "No")
	if err != nil {
		return nil, err
	}
	if n == 1 {
		p.say("To do this again without questions:\n  %s\n", p.again)
		return targets, nil
	}
	c := *p.Config
	c.Version, c.Out = "", "" // flags for one time
	if c.Name == "" {
		c.Name = app.Name
	}
	if p.found { // other flags were for this time only
		c = *p.base
		c.IncludeNode, c.Bytecode, c.Window, c.Mac.Output = p.IncludeNode, p.Bytecode, p.Window, p.Mac.Output
		c.Windows, c.Linux = p.Windows, p.Linux
	}
	if err := p.save(&c, targets, p.found); err != nil {
		return nil, err
	}
	p.say("Saved in %s. Next time, shipcase build --yes does this without questions.\n", config.File)
	return targets, nil
}

// summary shows what the project's file says
func (p *packer) summary() string {
	yes := map[bool]string{true: "yes", false: "no"}
	targets, _ := target.Parse(p.Targets)
	var names []string
	for _, t := range targets {
		names = append(names, t.Label())
	}
	lines := []string{
		config.File + " says:",
		"  Systems       " + cmp.Or(strings.Join(names, ", "), "not chosen yet"),
		"  Node inside   " + yes[p.IncludeNode || p.Bytecode],
		"  Bytecode      " + yes[p.Bytecode],
		"  Window        " + map[string]string{config.NoWindow: "none, people use their browser", config.WebView: "its own, with the system's web view", config.Electron: "its own, with Electron"}[p.Window],
	}
	q := &questions{targets: targets, window: p.Window}
	for _, s := range []struct{ os, title, label string }{
		{"darwin", "On a Mac    ", macLabels[p.Mac.Output]}, {"windows", "On Windows  ", windowsLabels[p.Windows.Output]}, {"linux", "On Linux    ", linuxLabels[p.Linux.Output]},
	} {
		if q.can(s.os) {
			lines = append(lines, "  "+s.title+"  "+s.label)
		}
	}
	return strings.Join(lines, "\n")
}

var macLabels = map[string]string{
	config.Installer:  "Native macOS application (.app), made on their Mac by one program",
	config.AppZip:     "Native macOS application (.app), ready made in a zip",
	config.Executable: "Standalone executable",
}

var windowsLabels = map[string]string{
	config.Installer:  "An app in the Start menu, added by one program",
	config.Executable: "Standalone executable (.exe)",
}

var linuxLabels = map[string]string{
	config.Installer:  "An app in the applications menu, added by one program",
	config.Executable: "Standalone executable",
}

// choose settles the targets, Node and bytecode. It asks for what is not in a
// flag or the project's file, if there is somebody to ask.
func (p *packer) choose() ([]target.Target, error) {
	targets, err := target.Parse(p.Targets)
	if err != nil {
		return nil, err
	}
	if p.Bytecode && p.noBytecode {
		return nil, errors.New("only the server code of Next.js can be compiled to bytecode")
	}
	if p.Bytecode && !p.IncludeNode {
		if p.Set["includeNode"] {
			return nil, errors.New("bytecode only works with the exact Node it was made with, so it needs --include-node")
		}
		p.IncludeNode, p.Set["includeNode"] = true, true
	}
	q := &questions{
		askTargets: !p.Set["targets"] || len(targets) == 0, askNode: !p.Set["includeNode"] && !p.noNode, askBytecode: !p.Set["bytecode"] && !p.noBytecode, askWindow: !p.Set["window"], askMac: !p.Set["mac.output"], askWindows: !p.Set["windows.output"], askLinux: !p.Set["linux.output"],
		targets: targets, node: p.IncludeNode, bytecode: p.Bytecode, window: p.Window, mac: p.Mac.Output, windows: p.Windows.Output, linux: p.Linux.Output,
	}
	if len(targets) == 0 && slices.Contains(target.All, target.Host()) {
		q.targets = []target.Target{target.Host()}
	}
	asks := q.askTargets || q.askNode || q.askWindow || q.askBytecode && q.canBytecode() || q.askMac && q.can("darwin") || q.askWindows && q.can("windows") || q.askLinux && q.can("linux")
	if p.ask != nil && asks {
		q.node = q.node || q.askNode
		if err := p.ask(q); err != nil {
			return nil, err
		}
		if q.bytecode && q.askBytecode && !q.canBytecode() {
			if q.bytecode = false; q.node {
				p.say("The server code stays plain JavaScript, because this computer can't make bytecode for all of these systems.")
			}
		}
		p.IncludeNode, p.Bytecode, p.Window, p.Mac.Output = q.node, q.bytecode, q.window, q.mac
		p.Windows.Output, p.Linux.Output = q.windows, q.linux
		p.again = q.command(os.Args[1:])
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
	if q.askMac && q.can("darwin") {
		out = append(out, "--mac-output "+q.mac)
	}
	if q.askWindows && q.can("windows") {
		out = append(out, "--windows-output "+q.windows)
	}
	if q.askLinux && q.can("linux") {
		out = append(out, "--linux-output "+q.linux)
	}
	return strings.Join(append(out, "--yes"), " ")
}

// canAsk tells whether a person is at the other end
func canAsk() bool {
	return os.Getenv("CI") == "" && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

var errStopped = errors.New("stopped. Nothing was packed")

func show(groups ...*huh.Group) error {
	err := huh.NewForm(groups...).WithOutput(os.Stderr).WithAccessible(os.Getenv("ACCESSIBLE") != "" || os.Getenv("TERM") == "dumb").Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return errStopped
	}
	return err
}

// pickTerminal asks for one of a few answers, and returns its number
func pickTerminal(title string, choices ...string) (int, error) {
	n := 0
	var options []huh.Option[int]
	for i, c := range choices {
		options = append(options, huh.NewOption(c, i))
	}
	return n, show(huh.NewGroup(huh.NewSelect[int]().Title(title).Options(options...).Value(&n)))
}

// systems are what people choose from first, and then the processors
var systems = []struct{ os, label string }{{"darwin", "macOS"}, {"windows", "Windows"}, {"linux", "Linux"}}

var processors = map[string]map[string]string{
	"darwin": {"arm64": "Apple Silicon (ARM64)", "amd64": "Intel (AMD64)"},
	"linux":  {"amd64": "Intel or AMD (AMD64)", "arm64": "ARM (ARM64)"},
}

func askTerminal(q *questions) error {
	var chosen []string
	archs := map[string]*[]string{}
	var options []huh.Option[string]
	for _, s := range systems {
		options = append(options, huh.NewOption(s.label, s.os))
		list := []string{}
		for _, t := range q.targets {
			if t.OS == s.os {
				list = append(list, t.Arch)
			}
		}
		if len(list) > 0 {
			chosen = append(chosen, s.os)
		} else {
			for _, t := range target.All { // both, until the person says otherwise
				if t.OS == s.os {
					list = append(list, t.Arch)
				}
			}
		}
		archs[s.os] = &list
	}
	atLeastOne := func(list []string) error {
		if len(list) == 0 {
			return errors.New("tick at least one, with Space")
		}
		return nil
	}
	many := func(title string, options []huh.Option[string], value *[]string) *huh.MultiSelect[string] {
		return huh.NewMultiSelect[string]().Title(title).Description("Space ticks one, Enter goes on").
			Options(options...).Height(len(options) + 2). // with the two lines above, or some are hidden
			Validate(atLeastOne).Value(value)
	}
	// What was ticked, as targets. Later questions depend on it.
	settle := func() {
		if !q.askTargets {
			return
		}
		q.targets = nil
		for _, t := range target.All {
			if slices.Contains(chosen, t.OS) && slices.Contains(*archs[t.OS], t.Arch) {
				q.targets = append(q.targets, t)
			}
		}
	}
	archGroup := func(system, title string) *huh.Group {
		var options []huh.Option[string]
		for _, t := range target.All {
			if t.OS == system {
				options = append(options, huh.NewOption(processors[system][t.Arch], t.Arch))
			}
		}
		return huh.NewGroup(many(title, options, archs[system])).
			WithHideFunc(func() bool { return !q.askTargets || !slices.Contains(chosen, system) })
	}
	outputGroup := func(system, title string, ask bool, values []string, labels map[string]string, value *string) *huh.Group {
		return huh.NewGroup(huh.NewSelect[string]().Title(title).Options(labelled(values, labels)...).Value(value)).
			WithHideFunc(func() bool { settle(); return !ask || !q.can(system) })
	}
	err := show(
		huh.NewGroup(many("Which platforms do you want to build for?", options, &chosen)).WithHide(!q.askTargets),
		archGroup("darwin", "Which Macs?"),
		archGroup("linux", "Which Linux computers?"),
		huh.NewGroup(huh.NewConfirm().
			Title("Put Node.js inside?").
			Description("People then don't have to install it. Adds about 45 MB.").
			Value(&q.node)).
			WithHide(!q.askNode),
		huh.NewGroup(huh.NewConfirm().
			Title("Compile the server code to bytecode?").
			Description("Your source is then harder to read, but not impossible.").
			Value(&q.bytecode)).
			WithHideFunc(func() bool { settle(); return !q.askBytecode || !q.canBytecode() }),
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
		outputGroup("darwin", "What should Macs get?", q.askMac, config.MacOutputs, macLabels, &q.mac),
		outputGroup("windows", "What should Windows computers get?", q.askWindows, config.Outputs, windowsLabels, &q.windows),
		outputGroup("linux", "What should Linux computers get?", q.askLinux, config.Outputs, linuxLabels, &q.linux),
	)
	settle()
	return err
}

// labelled makes the choices of a question, the usual one first
func labelled(values []string, labels map[string]string) []huh.Option[string] {
	var out []huh.Option[string]
	for i := len(values) - 1; i >= 0; i-- {
		out = append(out, huh.NewOption(labels[values[i]], values[i]))
	}
	return out
}
