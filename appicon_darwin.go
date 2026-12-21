//go:build darwin && !ios

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const lsregisterPath = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

var appKitOnce sync.Once

func ensureAppKitLoaded() {
	appKitOnce.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	})
}

func appBundlePath() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	const marker = ".app" + string(filepath.Separator) + "Contents" + string(filepath.Separator) + "MacOS" + string(filepath.Separator)
	idx := strings.Index(exe, marker)
	if idx < 0 {
		return ""
	}
	return exe[:idx+4]
}

// setPlatformAppBundleIcon updates the macOS .app bundle icon via NSWorkspace
// on the calling (main) thread so AppKit and NSAutoreleasePool stay thread-safe,
// then nudges LaunchServices/Spotlight asynchronously.
// Pass nil to remove any custom icon and restore the bundled AppIcon.icns.
func setPlatformAppBundleIcon(pngData []byte) {
	bundle := appBundlePath()
	if bundle == "" {
		return
	}
	if !setAppBundleIconAt(bundle, pngData) {
		return
	}
	now := time.Now()
	_ = os.Chtimes(bundle, now, now)
	go func(path string) {
		if _, err := os.Stat(lsregisterPath); err == nil {
			_ = exec.Command(lsregisterPath, "-f", path).Run()
		}
	}(bundle)
}

func setAppBundleIconAt(targetPath string, pngData []byte) bool {
	// Pin goroutine to a single OS thread so NSAutoreleasePool new/drain
	// can never be split across OS threads by the Go scheduler.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ensureAppKitLoaded()
	clsPool := objc.GetClass("NSAutoreleasePool")
	if clsPool == 0 {
		return false
	}
	pool := objc.ID(clsPool).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))

	clsWS := objc.GetClass("NSWorkspace")
	if clsWS == 0 {
		return false
	}
	ws := objc.ID(clsWS).Send(objc.RegisterName("sharedWorkspace"))
	if ws == 0 {
		return false
	}

	cPath := append([]byte(targetPath), 0)
	clsStr := objc.GetClass("NSString")
	nsPath := objc.ID(clsStr).Send(objc.RegisterName("stringWithUTF8String:"), unsafe.Pointer(&cPath[0]))
	runtime.KeepAlive(cPath)
	if nsPath == 0 {
		return false
	}

	var img objc.ID
	if len(pngData) > 0 {
		clsData := objc.GetClass("NSData")
		nsData := objc.ID(clsData).Send(
			objc.RegisterName("dataWithBytes:length:"),
			unsafe.Pointer(&pngData[0]),
			uintptr(len(pngData)),
		)
		runtime.KeepAlive(pngData)
		if nsData != 0 {
			clsImg := objc.GetClass("NSImage")
			allocImg := objc.ID(clsImg).Send(objc.RegisterName("alloc"))
			img = allocImg.Send(objc.RegisterName("initWithData:"), nsData)
			if img != 0 {
				defer img.Send(objc.RegisterName("release"))
			}
		}
	}

	ok := objc.Send[bool](ws, objc.RegisterName("setIcon:forFile:options:"), img, nsPath, uintptr(0))
	ws.Send(objc.RegisterName("noteFileSystemChanged:"), nsPath)
	return ok
}
