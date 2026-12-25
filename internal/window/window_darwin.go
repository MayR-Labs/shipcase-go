package window

import (
	"os/exec"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type (
	point struct{ X, Y float64 }
	size  struct{ W, H float64 }
	rect  struct {
		Origin point
		Size   size
	}
)

var selectors sync.Map

func sel(name string) objc.SEL {
	if s, ok := selectors.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selectors.Store(name, s)
	return s
}

func class(name string) objc.ID                      { return objc.ID(objc.GetClass(name)) }
func send(to objc.ID, name string, a ...any) objc.ID { return to.Send(sel(name), a...) }
func yes(to objc.ID, name string, a ...any) bool     { return objc.Send[bool](to, sel(name), a...) }
func object(name string) objc.ID                     { return send(send(class(name), "alloc"), "init") }
func text(s string) objc.ID                          { return send(class("NSString"), "stringWithUTF8String:", s) }
func link(s string) objc.ID                          { return send(class("NSURL"), "URLWithString:", text(s)) }

func fromText(id objc.ID) string {
	if id == 0 {
		return ""
	}
	return objc.Send[string](id, sel("UTF8String"))
}

// call runs a block that WebKit gave us. purego only runs its own. In a block,
// the function comes after its class and flags, which are 16 bytes.
func call(block objc.Block, args ...uintptr) {
	fn := (*(**[3]uintptr)(unsafe.Pointer(&block)))[2]
	purego.SyscallN(fn, append([]uintptr{uintptr(block)}, args...)...)
}

func number(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// What WebKit calls these
const (
	cancel, allow, download = 0, 1, 2
	linkClicked             = 0
	okButton, firstButton   = 1, 1000
	stopped, becameDownload = -999, 102 // errors of pages that did not fail
)

type mac struct {
	Options
	app, delegate objc.ID
}

// Show opens the window. It only returns if there is a mistake, because a Mac
// app ends with its last window.
func Show(o Options) error {
	for _, name := range []string{"Cocoa", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return ErrNone
		}
	}
	send(class("NSAutoreleasePool"), "new")
	m := &mac{Options: o, app: send(class("NSApplication"), "sharedApplication")}
	send(m.app, "setActivationPolicy:", 0) // a normal app, with a place in the Dock
	if err := m.newDelegate(); err != nil {
		return err
	}
	send(m.app, "setDelegate:", m.delegate)
	m.menu()

	config := object("WKWebViewConfiguration")
	pages := send(config, "userContentController")
	// WebKit does nothing for window.print() in apps
	script := send(send(class("WKUserScript"), "alloc"), "initWithSource:injectionTime:forMainFrameOnly:",
		text("window.print = () => webkit.messageHandlers.shipcasePrint.postMessage(0)"), 0, false)
	send(pages, "addUserScript:", script)
	send(pages, "addScriptMessageHandler:name:", m.delegate, text("shipcasePrint"))
	view := m.open(config, size{width, height})
	send(view, "loadRequest:", send(class("NSURLRequest"), "requestWithURL:", link(o.URL)))
	send(m.app, "activateIgnoringOtherApps:", true)
	send(m.app, "run")
	return nil
}

// open makes a window with a web view in it
func (m *mac) open(config objc.ID, s size) objc.ID {
	frame := rect{Size: s}
	const titled, closable, small, resizable = 1, 2, 4, 8
	win := send(send(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", frame, titled|closable|small|resizable, 2, false)
	send(win, "setReleasedWhenClosed:", false)
	send(win, "setTitle:", text(m.Name))
	view := send(send(class("WKWebView"), "alloc"), "initWithFrame:configuration:", frame, config)
	send(view, "setUIDelegate:", m.delegate)
	send(view, "setNavigationDelegate:", m.delegate)
	send(view, "setAllowsBackForwardNavigationGestures:", true)
	send(view, "addObserver:forKeyPath:options:context:", m.delegate, text("title"), 1, uintptr(0))
	send(win, "setContentView:", view)
	send(win, "center")
	if s.W == width { // the app's own window comes back where it was
		send(win, "setFrameAutosaveName:", text("main"))
	}
	send(win, "makeKeyAndOrderFront:", objc.ID(0))
	return view
}

func (m *mac) menu() {
	bar := object("NSMenu")
	add := func(title string, items ...[3]string) {
		menu := send(send(class("NSMenu"), "alloc"), "initWithTitle:", text(title))
		for _, i := range items {
			if i[0] == "" {
				send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem"))
				continue
			}
			send(menu, "addItemWithTitle:action:keyEquivalent:", text(i[0]), sel(i[1]), text(i[2]))
		}
		item := object("NSMenuItem")
		send(item, "setSubmenu:", menu)
		send(bar, "addItem:", item)
	}
	add(m.Name, [3]string{"Hide " + m.Name, "hide:", "h"}, [3]string{}, [3]string{"Quit " + m.Name, "terminate:", "q"})
	add("Edit", [3]string{"Undo", "undo:", "z"}, [3]string{"Redo", "redo:", "Z"}, [3]string{},
		[3]string{"Cut", "cut:", "x"}, [3]string{"Copy", "copy:", "c"}, [3]string{"Paste", "paste:", "v"}, [3]string{"Select All", "selectAll:", "a"})
	add("View", [3]string{"Back", "goBack:", "["}, [3]string{"Forward", "goForward:", "]"}, [3]string{"Reload", "reload:", "r"})
	add("Window", [3]string{"Minimize", "performMiniaturize:", "m"}, [3]string{"Close", "performClose:", "w"})
	send(m.app, "setMainMenu:", bar)
}

// ask shows a message, and tells whether the person agreed
func (m *mac) ask(message objc.ID, choice bool, field objc.ID) bool {
	alert := object("NSAlert")
	send(alert, "setMessageText:", text(m.Name))
	send(alert, "setInformativeText:", message)
	send(alert, "addButtonWithTitle:", text("OK"))
	if choice {
		send(alert, "addButtonWithTitle:", text("Cancel"))
	}
	if field != 0 {
		send(alert, "setAccessoryView:", field)
		send(send(alert, "window"), "setInitialFirstResponder:", field)
	}
	return objc.Send[int](alert, sel("runModal")) == firstButton
}

func openElsewhere(url objc.ID) {
	send(send(class("NSWorkspace"), "sharedWorkspace"), "openURL:", url)
}

func address(action objc.ID) (objc.ID, string) {
	url := send(send(action, "request"), "URL")
	if url == 0 {
		return 0, ""
	}
	return url, fromText(send(url, "absoluteString"))
}

func (m *mac) newDelegate() error {
	type id = objc.ID
	type block = objc.Block
	c, err := objc.RegisterClass("ShipcaseDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("applicationShouldTerminateAfterLastWindowClosed:"), Fn: func(id, objc.SEL, id) bool { return true }},

		{Cmd: sel("observeValueForKeyPath:ofObject:change:context:"), Fn: func(_ id, _ objc.SEL, _, view, _ id, _ uintptr) {
			if title := send(view, "title"); fromText(title) != "" {
				send(send(view, "window"), "setTitle:", title)
			}
		}},

		// Pages that open windows
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ id, _ objc.SEL, _, config, action, features id) id {
			url, to := address(action)
			if forSystem(to) || elsewhere(m.URL, to) && objc.Send[int](action, sel("navigationType")) == linkClicked {
				openElsewhere(url)
				return 0
			}
			s := size{900, 700}
			if w, h := send(features, "width"), send(features, "height"); w != 0 && h != 0 {
				s = size{objc.Send[float64](w, sel("doubleValue")), objc.Send[float64](h, sel("doubleValue"))}
			}
			return m.open(config, s)
		}},
		{Cmd: sel("webViewDidClose:"), Fn: func(_ id, _ objc.SEL, view id) { send(send(view, "window"), "close") }},
		{Cmd: sel("webViewWebContentProcessDidTerminate:"), Fn: func(_ id, _ objc.SEL, view id) { send(view, "reload") }},

		// alert, confirm, prompt and file fields, which WebKit leaves to us
		{Cmd: sel("webView:runJavaScriptAlertPanelWithMessage:initiatedByFrame:completionHandler:"), Fn: func(_ id, _ objc.SEL, _, message, _ id, done block) {
			m.ask(message, false, 0)
			call(done)
		}},
		{Cmd: sel("webView:runJavaScriptConfirmPanelWithMessage:initiatedByFrame:completionHandler:"), Fn: func(_ id, _ objc.SEL, _, message, _ id, done block) {
			call(done, number(m.ask(message, true, 0)))
		}},
		{Cmd: sel("webView:runJavaScriptTextInputPanelWithPrompt:defaultText:initiatedByFrame:completionHandler:"), Fn: func(_ id, _ objc.SEL, _, message, usual, _ id, done block) {
			field := send(send(class("NSTextField"), "alloc"), "initWithFrame:", rect{Size: size{300, 24}})
			if usual != 0 {
				send(field, "setStringValue:", usual)
			}
			if m.ask(message, true, field) {
				call(done, uintptr(send(field, "stringValue")))
			} else {
				call(done, 0)
			}
		}},
		{Cmd: sel("webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:"), Fn: func(_ id, _ objc.SEL, _, wants, _ id, done block) {
			panel := send(class("NSOpenPanel"), "openPanel")
			folders := yes(wants, "allowsDirectories")
			send(panel, "setAllowsMultipleSelection:", yes(wants, "allowsMultipleSelection"))
			send(panel, "setCanChooseDirectories:", folders)
			send(panel, "setCanChooseFiles:", !folders)
			if objc.Send[int](panel, sel("runModal")) == okButton {
				call(done, uintptr(send(panel, "URLs")))
			} else {
				call(done, 0)
			}
		}},
		{Cmd: sel("userContentController:didReceiveScriptMessage:"), Fn: func(_ id, _ objc.SEL, _, message id) {
			view := send(message, "webView")
			if view == 0 {
				return
			}
			job := send(view, "printOperationWithPrintInfo:", send(class("NSPrintInfo"), "sharedPrintInfo"))
			send(send(job, "view"), "setFrame:", objc.Send[rect](view, sel("bounds")))
			send(job, "runOperationModalForWindow:delegate:didRunSelector:contextInfo:", send(view, "window"), id(0), objc.SEL(0), uintptr(0))
		}},

		// Without this, a first page that doesn't load leaves the window empty
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ id, _ objc.SEL, view, _, err id) {
			code := objc.Send[int](err, sel("code"))
			shows := send(send(view, "backForwardList"), "currentItem") != 0
			if shows || code == stopped || code == becameDownload {
				return
			}
			url := send(send(err, "userInfo"), "objectForKey:", text("NSErrorFailingURLKey"))
			if url == 0 {
				url = link(m.URL)
			}
			send(view, "performSelector:withObject:afterDelay:", sel("loadRequest:"), send(class("NSURLRequest"), "requestWithURL:", url), 1.0)
		}},

		// Links to other programs, and downloads
		{Cmd: sel("webView:decidePolicyForNavigationAction:decisionHandler:"), Fn: func(_ id, _ objc.SEL, _, action id, decide block) {
			url, to := address(action)
			switch {
			case forSystem(to):
				openElsewhere(url)
				call(decide, cancel)
			case yes(action, "shouldPerformDownload"):
				call(decide, download)
			default:
				call(decide, allow)
			}
		}},
		{Cmd: sel("webView:decidePolicyForNavigationResponse:decisionHandler:"), Fn: func(_ id, _ objc.SEL, _, answer id, decide block) {
			how := uintptr(allow)
			response := send(answer, "response")
			if !yes(answer, "canShowMIMEType") {
				how = download
			} else if yes(response, "isKindOfClass:", objc.GetClass("NSHTTPURLResponse")) {
				kind := fromText(send(response, "valueForHTTPHeaderField:", text("Content-Disposition")))
				if strings.HasPrefix(strings.ToLower(kind), "attachment") {
					how = download
				}
			}
			call(decide, how)
		}},
		{Cmd: sel("webView:navigationAction:didBecomeDownload:"), Fn: func(_ id, _ objc.SEL, _, _, d id) { send(d, "setDelegate:", m.delegate) }},
		{Cmd: sel("webView:navigationResponse:didBecomeDownload:"), Fn: func(_ id, _ objc.SEL, _, _, d id) { send(d, "setDelegate:", m.delegate) }},
		{Cmd: sel("download:decideDestinationUsingResponse:suggestedFilename:completionHandler:"), Fn: func(_ id, _ objc.SEL, _, _, name id, done block) {
			call(done, uintptr(send(class("NSURL"), "fileURLWithPath:", text(saveAs(fromText(name))))))
		}},
		{Cmd: sel("downloadDidFinish:"), Fn: func(_ id, _ objc.SEL, d id) {
			if url := send(send(d, "progress"), "fileURL"); url != 0 {
				exec.Command("open", "-R", fromText(send(url, "path"))).Start()
			}
		}},
	})
	if err != nil {
		return err
	}
	m.delegate = send(send(objc.ID(c), "alloc"), "init")
	return nil
}
