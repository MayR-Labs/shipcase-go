package window

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ebitengine/purego"
)

// The parts of GTK 3 and WebKitGTK that are used here
var (
	gtkInitCheck    func(argc, argv uintptr) bool
	gtkMain         func()
	gtkMainQuit     func()
	gtkWindowNew    func(kind int32) uintptr
	gtkWindowTitle  func(win uintptr, title string)
	gtkWindowSize   func(win uintptr, w, h int32)
	gtkAdd          func(box, child uintptr)
	gtkShowAll      func(widget uintptr)
	gtkDestroy      func(widget uintptr)
	gtkTop          func(widget uintptr) uintptr
	gtkOpen         func(win uintptr, uri string, when uint32, err uintptr) bool
	gSetName        func(name string)
	gConnect        func(on uintptr, signal string, fn, data, destroy uintptr, flags int32) uint64
	viewNew         func() uintptr
	viewRelated     func(view uintptr) uintptr
	viewLoad        func(view uintptr, uri string)
	viewTitle       func(view uintptr) string
	viewReload      func(view uintptr)
	contextDefault  func() uintptr
	contextCookies  func(context uintptr) uintptr
	cookiesKeep     func(cookies uintptr, file string, kind int32)
	actionType      func(action uintptr) int32
	actionRequest   func(action uintptr) uintptr
	requestURI      func(request uintptr) string
	decisionAction  func(decision uintptr) uintptr
	decisionCanShow func(decision uintptr) bool
	decisionAnswer  func(decision uintptr) uintptr
	answerHeaders   func(response uintptr) uintptr
	decideDownload  func(decision uintptr)
	decideIgnore    func(decision uintptr)
	header          func(headers uintptr, name string) string
)

func load() bool {
	open := func(name string) uintptr {
		h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return 0
		}
		return h
	}
	// The two versions only differ in the library they use for HTTP
	webkit, soup := open("libwebkit2gtk-4.1.so.0"), "libsoup-3.0.so.0"
	if webkit == 0 {
		webkit, soup = open("libwebkit2gtk-4.0.so.37"), "libsoup-2.4.so.1"
	}
	gtk, gobject, glib, http := open("libgtk-3.so.0"), open("libgobject-2.0.so.0"), open("libglib-2.0.so.0"), open(soup)
	if webkit == 0 || gtk == 0 || gobject == 0 || glib == 0 || http == 0 {
		return false
	}
	for _, f := range []struct {
		fn   any
		from uintptr
		name string
	}{
		{&gtkInitCheck, gtk, "gtk_init_check"}, {&gtkMain, gtk, "gtk_main"}, {&gtkMainQuit, gtk, "gtk_main_quit"},
		{&gtkWindowNew, gtk, "gtk_window_new"}, {&gtkWindowTitle, gtk, "gtk_window_set_title"}, {&gtkWindowSize, gtk, "gtk_window_set_default_size"},
		{&gtkAdd, gtk, "gtk_container_add"}, {&gtkShowAll, gtk, "gtk_widget_show_all"}, {&gtkDestroy, gtk, "gtk_widget_destroy"},
		{&gtkTop, gtk, "gtk_widget_get_toplevel"}, {&gtkOpen, gtk, "gtk_show_uri_on_window"},
		{&gSetName, glib, "g_set_prgname"}, {&gConnect, gobject, "g_signal_connect_data"},
		{&viewNew, webkit, "webkit_web_view_new"}, {&viewRelated, webkit, "webkit_web_view_new_with_related_view"},
		{&viewLoad, webkit, "webkit_web_view_load_uri"}, {&viewTitle, webkit, "webkit_web_view_get_title"}, {&viewReload, webkit, "webkit_web_view_reload"},
		{&contextDefault, webkit, "webkit_web_context_get_default"}, {&contextCookies, webkit, "webkit_web_context_get_cookie_manager"},
		{&cookiesKeep, webkit, "webkit_cookie_manager_set_persistent_storage"},
		{&actionType, webkit, "webkit_navigation_action_get_navigation_type"}, {&actionRequest, webkit, "webkit_navigation_action_get_request"},
		{&requestURI, webkit, "webkit_uri_request_get_uri"}, {&decisionAction, webkit, "webkit_navigation_policy_decision_get_navigation_action"},
		{&decisionCanShow, webkit, "webkit_response_policy_decision_is_mime_type_supported"}, {&decisionAnswer, webkit, "webkit_response_policy_decision_get_response"},
		{&answerHeaders, webkit, "webkit_uri_response_get_http_headers"},
		{&decideDownload, webkit, "webkit_policy_decision_download"}, {&decideIgnore, webkit, "webkit_policy_decision_ignore"},
		{&header, http, "soup_message_headers_get_one"},
	} {
		purego.RegisterLibFunc(f.fn, f.from, f.name)
	}
	return true
}

type linux struct {
	Options
	windows int

	destroyed, titled, created, closed, decided, crashed uintptr
}

// Show opens the window and returns when the last one is closed
func Show(o Options) error {
	if _, err := os.Stat("/proc/driver/nvidia/version"); err == nil && os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
		os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1") // or the window stays empty with that driver
	}
	if !load() || !gtkInitCheck(0, 0) {
		return ErrNone
	}
	gSetName(o.Name + "-window") // WebKit names its folders after this
	if err := os.MkdirAll(o.Data, 0o700); err != nil {
		return err
	}
	cookiesKeep(contextCookies(contextDefault()), filepath.Join(o.Data, "cookies.sqlite"), 1)

	l := &linux{Options: o}
	l.destroyed = purego.NewCallback(func(_, _ uintptr) uintptr {
		if l.windows--; l.windows == 0 {
			gtkMainQuit()
		}
		return 0
	})
	l.titled = purego.NewCallback(func(view, _, _ uintptr) uintptr {
		if title := viewTitle(view); title != "" {
			gtkWindowTitle(gtkTop(view), title)
		}
		return 0
	})
	l.closed = purego.NewCallback(func(view, _ uintptr) uintptr {
		gtkDestroy(gtkTop(view))
		return 0
	})
	l.crashed = purego.NewCallback(func(view, _, _ uintptr) uintptr {
		viewReload(view)
		return 0
	})
	l.created = purego.NewCallback(l.create)
	l.decided = purego.NewCallback(l.decide)
	viewLoad(l.open(viewNew(), width, height), o.URL)
	gtkMain()
	return nil
}

func (l *linux) open(view uintptr, w, h int32) uintptr {
	win := gtkWindowNew(0)
	gtkWindowTitle(win, l.Name)
	gtkWindowSize(win, w, h)
	gtkAdd(win, view)
	for signal, fn := range map[string]uintptr{"notify::title": l.titled, "create": l.created, "close": l.closed, "decide-policy": l.decided, "web-process-terminated": l.crashed} {
		gConnect(view, signal, fn, 0, 0, 0)
	}
	gConnect(win, "destroy", l.destroyed, 0, 0, 0)
	l.windows++
	gtkShowAll(win)
	return view
}

// create is called when a page opens a window
func (l *linux) create(view, action, _ uintptr) uintptr {
	const linkClicked = 0
	to := requestURI(actionRequest(action))
	if forSystem(to) || elsewhere(l.URL, to) && actionType(action) == linkClicked {
		gtkOpen(0, to, 0, 0)
		return 0
	}
	return l.open(viewRelated(view), 900, 700)
}

// decide sends links to other programs there, and saves what is a download
func (l *linux) decide(_, decision uintptr, kind uint32, _ uintptr) uintptr {
	const goTo, answer = 0, 2
	switch kind {
	case goTo:
		if to := requestURI(actionRequest(decisionAction(decision))); forSystem(to) {
			gtkOpen(0, to, 0, 0)
			decideIgnore(decision)
			return 1
		}
	case answer:
		attached := false
		if h := answerHeaders(decisionAnswer(decision)); h != 0 {
			attached = strings.HasPrefix(strings.ToLower(header(h, "Content-Disposition")), "attachment")
		}
		if attached || !decisionCanShow(decision) {
			decideDownload(decision) // WebKitGTK puts it in Downloads by itself
			return 1
		}
	}
	return 0
}
