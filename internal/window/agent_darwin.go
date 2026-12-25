package window

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Agent is the launcher as a Mac app of its own. It has no window, and it is
// only in the Dock while there is no other sign of the app.
type Agent struct {
	app, delegate objc.ID
	title         string
}

// NewAgent has to be called on the first thread. again runs when the person
// opens the app while it is running, and quit when macOS wants it to end.
func NewAgent(title string, again, quit func()) (*Agent, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Cocoa.framework/Cocoa", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return nil, err
	}
	send(class("NSAutoreleasePool"), "new")
	a := &Agent{app: send(class("NSApplication"), "sharedApplication"), title: title}
	type id = objc.ID
	c, err := objc.RegisterClass("ShipcaseAgent", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("applicationShouldHandleReopen:hasVisibleWindows:"), Fn: func(id, objc.SEL, id, bool) bool { go again(); return false }},
		{Cmd: sel("applicationWillTerminate:"), Fn: func(id, objc.SEL, id) { quit() }},
		{Cmd: sel("shipcaseDock:"), Fn: func(_ id, _ objc.SEL, in id) {
			how := 1 // not in the Dock
			if yes(in, "boolValue") {
				how = 0
			}
			send(a.app, "setActivationPolicy:", how)
		}},
		{Cmd: sel("shipcaseAlert:"), Fn: func(_ id, _ objc.SEL, message id) {
			send(a.app, "setActivationPolicy:", 0)
			send(a.app, "activateIgnoringOtherApps:", true)
			(&mac{Options: Options{Name: a.title}}).ask(message, false, 0)
		}},
	})
	if err != nil {
		return nil, err
	}
	a.delegate = send(send(objc.ID(c), "alloc"), "init")
	send(a.app, "setDelegate:", a.delegate)
	return a, nil
}

// Run handles what macOS asks of the app. It doesn't return.
func (a *Agent) Run() { send(a.app, "run") }

func (a *Agent) later(name string, with objc.ID, wait bool) {
	send(a.delegate, "performSelectorOnMainThread:withObject:waitUntilDone:", sel(name), with, wait)
}

// Dock shows the app in the Dock, or takes it out
func (a *Agent) Dock(show bool) {
	a.later("shipcaseDock:", send(class("NSNumber"), "numberWithBool:", show), false)
}

// Alert shows a message until the person closes it
func (a *Agent) Alert(message string) { a.later("shipcaseAlert:", text(message), true) }
