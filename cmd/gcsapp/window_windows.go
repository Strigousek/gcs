// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/richardwilkes/gcs/v5/web/host"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

const windowClass = "GCSWebWindow"

// The size the window starts with, on a display that is not scaled.
const (
	startWidth  = 1280
	startHeight = 860
	defaultDPI  = 96
)

// Messages of our own.
const (
	msgTray          = wmApp + iota // Something happened to the icon next to the clock
	msgShow                         // Another instance was started and wants this one to be seen
	msgServerStopped                // The server is gone
)

// Commands of the menu of the icon.
const (
	commandOpen = iota + 1
	commandQuit
)

// window is the window of the application, along with its icon next to the clock.
type window struct {
	handle         windows.HWND
	icon           uintptr
	browser        *edge.Chromium
	taskbarCreated uint32 // The message sent when the taskbar has started again and lost our icon
	ready          bool   // Whether the browser is there
	asking         bool   // Whether the question about closing is shown
	failure        error  // Why the server has stopped
}

// isFirstInstance returns true if the application doesn't run yet.
func isFirstInstance() bool {
	// Kept until the process ends.
	_, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Local\`+windowClass))
	return !errors.Is(err, windows.ERROR_ALREADY_EXISTS)
}

// showFirstInstance shows the window of the instance that runs, which may still be starting.
func showFirstInstance() {
	class := windows.StringToUTF16Ptr(windowClass)
	for range 50 {
		if handle := call(procFindWindow, uintptr(unsafe.Pointer(class)), 0); handle != 0 {
			// Only the process the user has just started may let another one take the foreground.
			call(procAllowSetForegroundWindow, asfwAny)
			call(procPostMessage, handle, msgShow, 0, 0)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func newWindow() (*window, error) {
	// S_FALSE is not a failure: the WebView2 library has already done it.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil &&
		!errors.Is(err, syscall.Errno(windows.S_FALSE)) {
		return nil, err
	}
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return nil, err
	}
	w := &window{browser: edge.NewChromium()}
	w.icon = call(procLoadIcon, uintptr(instance), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("APP"))))
	w.taskbarCreated = uint32(call(procRegisterWindowMessage,
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated")))))
	class := wndClassEx{
		wndProc:    windows.NewCallback(w.handleMessage),
		instance:   instance,
		icon:       w.icon,
		cursor:     call(procLoadCursor, 0, idcArrow),
		background: colorWindow + 1,
		className:  windows.StringToUTF16Ptr(windowClass),
	}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return nil, fmt.Errorf("unable to register the window class: %w", err)
	}
	dpi := call(procGetDpiForSystem)
	handle, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class.className)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(textTitle))), wsOverlappedWindow, cwUseDefault, cwUseDefault,
		startWidth*dpi/defaultDPI, startHeight*dpi/defaultDPI, 0, 0, uintptr(instance), 0)
	if handle == 0 {
		return nil, fmt.Errorf("unable to create the window: %w", err)
	}
	w.handle = windows.HWND(handle)
	return w, nil
}

// run shows the site and returns when the user quits. The browser keeps its own data in dataDir.
func (w *window) run(url, dataDir string) {
	w.updateIcon(nimAdd)
	defer w.updateIcon(nimDelete)
	call(procShowWindow, uintptr(w.handle), swShowNormal)
	w.browser.DataPath = dataDir
	w.browser.SetErrorCallback(func(err error) {
		// The library ends the process after most errors, and would wait forever after the others.
		slog.Error("the browser has failed", "error", err)
		w.updateIcon(nimDelete)
		showError(textWindow, err)
		os.Exit(1)
	})
	w.browser.ProcessFailedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
		kind, err := args.GetProcessFailedKind()
		slog.Error("a browser process has failed", "kind", kind, "error", err)
		switch kind {
		case edge.COREWEBVIEW2_PROCESS_FAILED_KIND_BROWSER_PROCESS_EXITED:
			w.updateIcon(nimDelete)
			showError(textWindow, nil)
			os.Exit(1)
		case edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_EXITED:
			w.browser.Navigate(url)
		}
	}
	w.browser.Embed(uintptr(w.handle))
	if settings, err := w.browser.GetSettings(); err != nil {
		slog.Error("unable to get the browser settings", "error", err)
	} else if err = settings.PutIsStatusBarEnabled(false); err != nil {
		slog.Error("unable to hide the status bar", "error", err)
	}
	w.ready = true
	w.setScale(call(procGetDpiForWindow, uintptr(w.handle)))
	w.browser.Resize()
	w.browser.Navigate(url)
	w.browser.Focus()
	var msg message
	for int32(call(procGetMessage, uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) > 0 {
		call(procTranslateMessage, uintptr(unsafe.Pointer(&msg)))
		call(procDispatchMessage, uintptr(unsafe.Pointer(&msg)))
	}
	w.browser.ShuttingDown()
}

// serverStopped tells the window that there is nothing to show anymore. Any goroutine may call it.
func (w *window) serverStopped(err error) {
	w.failure = err
	call(procPostMessage, uintptr(w.handle), msgServerStopped, 0, 0)
}

func (w *window) handleMessage(handle windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSize:
		if w.ready && wParam != sizeMinimized {
			w.browser.Resize()
		}
	case wmMove:
		if w.ready {
			if err := w.browser.NotifyParentWindowPositionChanged(); err != nil {
				slog.Error("unable to tell the browser about the move", "error", err)
			}
		}
	case wmSetFocus:
		if w.ready {
			w.browser.Focus()
		}
		return 0
	case wmDPIChanged:
		// Windows suggests where the window should be now.
		r := *(**rect)(unsafe.Pointer(&lParam)) // A pointer that Windows has given us
		call(procSetWindowPos, uintptr(handle), 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left),
			uintptr(r.bottom-r.top), swpNoZOrder|swpNoActivate)
		w.setScale(wParam & 0xffff)
		return 0
	case wmClose:
		w.close()
		return 0
	case wmDestroy:
		call(procPostQuitMessage, 0)
		return 0
	case msgTray:
		switch lParam & 0xffff {
		case wmLButtonUp:
			w.show()
		case wmRButtonUp:
			w.showMenu()
		}
		return 0
	case msgShow:
		w.show()
		return 0
	case msgServerStopped:
		showError(textStopped, w.failure)
		w.quit()
		return 0
	case w.taskbarCreated:
		w.updateIcon(nimAdd)
		return 0
	}
	return call(procDefWindowProc, uintptr(handle), uintptr(msg), wParam, lParam)
}

func (w *window) setScale(dpi uintptr) {
	if !w.ready || dpi == 0 {
		return
	}
	if controller := w.browser.GetController().GetICoreWebView2Controller3(); controller != nil {
		if err := controller.PutRasterizationScale(float64(dpi) / defaultDPI); err != nil {
			slog.Error("unable to scale the browser", "error", err)
		}
	}
}

// close asks whether to quit or just hide the window.
func (w *window) close() {
	if w.asking {
		return
	}
	w.asking = true
	answer := askIn(w.handle, textClosing, windows.MB_YESNOCANCEL|windows.MB_ICONQUESTION)
	w.asking = false
	switch answer {
	case idYes:
		w.quit()
	case idNo:
		call(procShowWindow, uintptr(w.handle), swHide)
	}
}

// quit leaves the message loop.
func (w *window) quit() {
	call(procDestroyWindow, uintptr(w.handle))
}

func (w *window) show() {
	how := uintptr(swShow)
	if call(procIsIconic, uintptr(w.handle)) != 0 {
		how = swRestore
	}
	call(procShowWindow, uintptr(w.handle), how)
	call(procSetForegroundWindow, uintptr(w.handle))
}

func (w *window) showMenu() {
	menu := call(procCreatePopupMenu)
	if menu == 0 {
		return
	}
	defer call(procDestroyMenu, menu)
	call(procAppendMenu, menu, 0, commandOpen, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(textOpen))))
	call(procAppendMenu, menu, 0, commandQuit, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(textQuit))))
	var at point
	call(procGetCursorPos, uintptr(unsafe.Pointer(&at)))
	// Without this, the menu would stay when the user clicks elsewhere.
	call(procSetForegroundWindow, uintptr(w.handle))
	switch call(procTrackPopupMenu, menu, tpmReturnCmd|tpmRightButton, uintptr(at.x), uintptr(at.y), 0,
		uintptr(w.handle), 0) {
	case commandOpen:
		w.show()
	case commandQuit:
		w.quit()
	}
}

// updateIcon adds or removes the icon next to the clock.
func (w *window) updateIcon(action uintptr) {
	data := notifyIconData{
		window:          w.handle,
		id:              1,
		flags:           nifMessage | nifIcon | nifTip,
		callbackMessage: msgTray,
		icon:            w.icon,
	}
	data.size = uint32(unsafe.Sizeof(data))
	copy(data.tip[:len(data.tip)-1], windows.StringToUTF16(textTitle))
	if call(procShellNotifyIcon, action, uintptr(unsafe.Pointer(&data))) == 0 {
		slog.Warn("unable to change the icon next to the clock")
	}
}

// startFailure returns what to tell the user when the application can't start.
func startFailure(options *host.Options, err error) string {
	if errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES) {
		return textStartFailed + "\n\n" + fmt.Sprintf(textAddrInUse, options.Addr)
	}
	return textStartFailed
}

func showError(text string, err error) {
	if err != nil {
		text += "\n\n" + textDetails + " " + err.Error()
	}
	ask(text, windows.MB_OK|windows.MB_ICONERROR)
}

func ask(text string, flags uint32) int32 {
	return askIn(0, text, flags|windows.MB_SETFOREGROUND)
}

func askIn(owner windows.HWND, text string, flags uint32) int32 {
	answer, err := windows.MessageBox(owner, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr(textTitle), flags)
	if err != nil {
		slog.Error("unable to show a message", "text", text, "error", err)
	}
	return answer
}

func openURL(url string) error {
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(url), nil, nil,
		windows.SW_SHOWNORMAL)
}
