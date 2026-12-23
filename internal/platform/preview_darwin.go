//go:build darwin && !ios

package platform

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

type qlPoint struct{ X, Y float64 }
type qlSize struct{ W, H float64 }
type qlRect struct {
	Origin qlPoint
	Size   qlSize
}

var (
	qlInitOnce      sync.Once
	qlReady         bool
	qlInitWindow    func(obj objc.ID, sel objc.SEL, r qlRect, style uint, backing uint, deferFlag bool) objc.ID
	qlInitViewStyle func(obj objc.ID, sel objc.SEL, r qlRect, style uintptr) objc.ID

	qlWindow objc.ID
	qlView   objc.ID
)

func ensureQuickLookLoaded() bool {
	qlInitOnce.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		_, _ = purego.Dlopen("/System/Library/Frameworks/Quartz.framework/Quartz", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		libObjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		msgSend, err := purego.Dlsym(libObjc, "objc_msgSend")
		if err != nil {
			return
		}
		purego.RegisterFunc(&qlInitWindow, msgSend)
		purego.RegisterFunc(&qlInitViewStyle, msgSend)
		qlReady = objc.GetClass("QLPreviewView") != 0 && objc.GetClass("NSWindow") != 0
	})
	return qlReady
}

func makeNSString(s string) objc.ID {
	b := append([]byte(s), 0)
	cls := objc.GetClass("NSString")
	id := objc.ID(cls).Send(objc.RegisterName("stringWithUTF8String:"), unsafe.Pointer(&b[0]))
	runtime.KeepAlive(b)
	return id
}

// OpenPreviewFile opens a cached remote file in a clean native macOS Quick Look
// window using Quartz's QLPreviewView (no DEBUG label, no debug toolbar buttons).
// Must be invoked on the main UI thread.
func OpenPreviewFile(localPath, titlePrefix string) error {
	if !ensureQuickLookLoaded() {
		return mygo.Shell.OpenPath(localPath)
	}

	clsPool := objc.GetClass("NSAutoreleasePool")
	pool := objc.ID(clsPool).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))

	nsPath := makeNSString(localPath)
	if nsPath == 0 {
		return mygo.Shell.OpenPath(localPath)
	}
	clsURL := objc.GetClass("NSURL")
	nsURL := objc.ID(clsURL).Send(objc.RegisterName("fileURLWithPath:"), nsPath)
	if nsURL == 0 {
		return mygo.Shell.OpenPath(localPath)
	}

	const (
		winW                     = 860.0
		winH                     = 620.0
		styleTitledClosableRes   = 1 | 2 | 4 | 8 // Titled | Closable | Miniaturizable | Resizable
		backingBuffered          = 2
		tabbingDisallowed        = 2
		qlViewStyleNormal        = 0
		nsViewWidthHeightSizable = 2 | 16 // NSViewWidthSizable | NSViewHeightSizable
	)

	rect := qlRect{Size: qlSize{W: winW, H: winH}}
	if qlWindow == 0 {
		rawWin := objc.ID(objc.GetClass("NSWindow")).Send(objc.RegisterName("alloc"))
		qlWindow = qlInitWindow(rawWin, objc.RegisterName("initWithContentRect:styleMask:backing:defer:"), rect, styleTitledClosableRes, backingBuffered, false)
		if qlWindow == 0 {
			return mygo.Shell.OpenPath(localPath)
		}
		qlWindow.Send(objc.RegisterName("setReleasedWhenClosed:"), uintptr(0))
		qlWindow.Send(objc.RegisterName("setTabbingMode:"), uintptr(tabbingDisallowed))
		qlWindow.Send(objc.RegisterName("center"))
	}

	// Always tear down the previous QLPreviewView and create a fresh one:
	// QLPreviewView invalidates its QuickLook session on window close and can crash
	// when switching across different generator plugins (e.g. Word <-> Markdown).
	oldView := qlView
	qlView = 0
	if oldView != 0 {
		oldView.Send(objc.RegisterName("close"))
	}

	rawView := objc.ID(objc.GetClass("QLPreviewView")).Send(objc.RegisterName("alloc"))
	newView := qlInitViewStyle(rawView, objc.RegisterName("initWithFrame:style:"), rect, qlViewStyleNormal)
	if newView == 0 {
		if oldView != 0 {
			oldView.Send(objc.RegisterName("autorelease"))
		}
		return mygo.Shell.OpenPath(localPath)
	}
	newView.Send(objc.RegisterName("setShouldCloseWithWindow:"), uintptr(0))
	newView.Send(objc.RegisterName("setAutoresizingMask:"), uintptr(nsViewWidthHeightSizable))
	newView.Send(objc.RegisterName("setAutostarts:"), uintptr(1))

	qlWindow.Send(objc.RegisterName("setContentView:"), newView)
	if oldView != 0 {
		oldView.Send(objc.RegisterName("autorelease"))
	}
	qlView = newView

	if titlePrefix == "" {
		titlePrefix = "预览"
	}
	title := fmt.Sprintf("%s - %s", titlePrefix, filepath.Base(localPath))
	qlWindow.Send(objc.RegisterName("setTitle:"), makeNSString(title))
	qlView.Send(objc.RegisterName("setPreviewItem:"), nsURL)
	qlWindow.Send(objc.RegisterName("makeKeyAndOrderFront:"), uintptr(0))
	return nil
}
