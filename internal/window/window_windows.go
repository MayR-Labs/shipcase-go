package window

import (
	"os/exec"

	webview "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// page keeps the title of the window right, and sends links that leave the
// app to the person's browser
const page = `if (window === window.top) {
  let title;
  setInterval(() => { if (document.title && document.title !== title) __shipcaseTitle(title = document.title); }, 300);
  addEventListener('click', (e) => {
    const a = e.target instanceof Element && e.target.closest('a[target=_blank]');
    if (!a || e.defaultPrevented || !/^https?:$/.test(a.protocol) || a.origin === location.origin) return;
    e.preventDefault();
    __shipcaseOpen(a.href);
  });
}`

// installed tells whether WebView2 is here. Without this check, an empty
// window would show for a moment.
func installed() bool {
	const client = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, at := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + client},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + client},
		{registry.CURRENT_USER, `Software\` + client},
	} {
		k, err := registry.OpenKey(at.root, at.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && v != "" && v != "0.0.0.0" {
			return true
		}
	}
	return false
}

// Show opens the window and returns when it is closed
func Show(o Options) error {
	if !installed() {
		return ErrNone
	}
	// Sharp text on screens that are scaled
	if p := windows.NewLazySystemDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(^uintptr(3)) // per monitor, version 2
	}
	w := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: o.Data, AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: o.Name, Width: width, Height: height, Center: true},
	})
	if w == nil {
		return ErrNone
	}
	if err := w.Bind("__shipcaseTitle", func(title string) { w.Dispatch(func() { w.SetTitle(title) }) }); err != nil {
		return err
	}
	if err := w.Bind("__shipcaseOpen", func(to string) {
		if elsewhere(o.URL, to) {
			exec.Command("rundll32", "url.dll,FileProtocolHandler", to).Start()
		}
	}); err != nil {
		return err
	}
	w.Init(page)
	w.Navigate(o.URL)
	w.Run()
	return nil
}
