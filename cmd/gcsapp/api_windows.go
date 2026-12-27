// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package main

import "golang.org/x/sys/windows"

// The parts of the Windows API that golang.org/x/sys/windows lacks.
var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procAppendMenu               = user32.NewProc("AppendMenuW")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procCreateWindowEx           = user32.NewProc("CreateWindowExW")
	procDefWindowProc            = user32.NewProc("DefWindowProcW")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procDispatchMessage          = user32.NewProc("DispatchMessageW")
	procFindWindow               = user32.NewProc("FindWindowW")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procGetDpiForSystem          = user32.NewProc("GetDpiForSystem")
	procGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	procGetMessage               = user32.NewProc("GetMessageW")
	procIsIconic                 = user32.NewProc("IsIconic")
	procLoadCursor               = user32.NewProc("LoadCursorW")
	procLoadIcon                 = user32.NewProc("LoadIconW")
	procPostMessage              = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procRegisterClassEx          = user32.NewProc("RegisterClassExW")
	procRegisterWindowMessage    = user32.NewProc("RegisterWindowMessageW")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procShowWindow               = user32.NewProc("ShowWindow")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procTranslateMessage         = user32.NewProc("TranslateMessage")

	procShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmDestroy    = 0x0002
	wmMove       = 0x0003
	wmSize       = 0x0005
	wmSetFocus   = 0x0007
	wmClose      = 0x0010
	wmLButtonUp  = 0x0202
	wmRButtonUp  = 0x0205
	wmDPIChanged = 0x02e0
	wmApp        = 0x8000

	sizeMinimized = 1

	wsOverlappedWindow = 0x00cf0000
	cwUseDefault       = 0x80000000
	colorWindow        = 5
	idcArrow           = 32512

	swHide       = 0
	swShowNormal = 1
	swShow       = 5
	swRestore    = 9

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	nimAdd     = 0
	nimDelete  = 2
	nifMessage = 1
	nifIcon    = 2
	nifTip     = 4

	idYes = 6
	idNo  = 7

	asfwAny = 0xffffffff
)

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

type message struct {
	window  windows.HWND
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	at      point
	private uint32
}

type wndClassEx struct {
	size        uint32
	style       uint32
	wndProc     uintptr
	classExtra  int32
	windowExtra int32
	instance    windows.Handle
	icon        uintptr
	cursor      uintptr
	background  uintptr
	menuName    *uint16
	className   *uint16
	smallIcon   uintptr
}

type notifyIconData struct {
	size            uint32
	window          windows.HWND
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            uintptr
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            windows.GUID
	balloonIcon     uintptr
}

// call calls a function whose result is all there is to know.
func call(proc *windows.LazyProc, args ...uintptr) uintptr {
	result, _, _ := proc.Call(args...) //nolint:errcheck // Set even when nothing went wrong
	return result
}
