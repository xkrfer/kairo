//go:build darwin

package bridge

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

// AppKit window levels and collection behaviors.
const (
	WindowLevelNormal                 = 0
	WindowLevelFloating               = 3
	WindowLevelScreenSaver            = 1000
	WindowStyleMaskBorderless         = 0
	WindowStyleMaskNonactivatingPanel = 1 << 7
	WindowAnimationBehaviorNone       = 2
	CollectionBehaviorCanJoinAll      = 1 << 0
	CollectionBehaviorMoveToActive    = 1 << 1
	CollectionBehaviorFullScreenAux   = 1 << 8
	CollectionBehaviorDefault         = CollectionBehaviorCanJoinAll | CollectionBehaviorFullScreenAux
	CollectionBehaviorSameSpace       = 0
	WindowOrderingAbove               = 1
)

type windowSelectors struct {
	setLevel                     objc.SEL
	setIgnoresMouseEvents        objc.SEL
	setAlphaValue                objc.SEL
	setCollectionBehavior        objc.SEL
	setStyleMask                 objc.SEL
	setHasShadow                 objc.SEL
	setAnimationBehavior         objc.SEL
	setMovable                   objc.SEL
	setMovableByWindowBackground objc.SEL
	addChildWindow               objc.SEL
	removeChildWindow            objc.SEL
}

var (
	windowSelOnce sync.Once
	windowSel     windowSelectors
)

func selectors() windowSelectors {
	windowSelOnce.Do(func() {
		windowSel = windowSelectors{
			setLevel:                     objc.RegisterName("setLevel:"),
			setIgnoresMouseEvents:        objc.RegisterName("setIgnoresMouseEvents:"),
			setAlphaValue:                objc.RegisterName("setAlphaValue:"),
			setCollectionBehavior:        objc.RegisterName("setCollectionBehavior:"),
			setStyleMask:                 objc.RegisterName("setStyleMask:"),
			setHasShadow:                 objc.RegisterName("setHasShadow:"),
			setAnimationBehavior:         objc.RegisterName("setAnimationBehavior:"),
			setMovable:                   objc.RegisterName("setMovable:"),
			setMovableByWindowBackground: objc.RegisterName("setMovableByWindowBackground:"),
			addChildWindow:               objc.RegisterName("addChildWindow:ordered:"),
			removeChildWindow:            objc.RegisterName("removeChildWindow:"),
		}
	})
	return windowSel
}

// SetWindowLevel sets the NSWindow level (for example WindowLevelScreenSaver).
func SetWindowLevel(handle uintptr, level int) {
	if handle == 0 {
		return
	}
	objc.ID(handle).Send(selectors().setLevel, level)
}

// SetIgnoresMouseEvents toggles mouse click-through on the NSWindow.
// Clear movable and background-drag flags while ignoring mouse events so
// WindowServer's drag region cannot still capture clicks on macOS.
func SetIgnoresMouseEvents(handle uintptr, ignore bool) {
	if handle == 0 {
		return
	}
	objc.ID(handle).Send(selectors().setMovable, !ignore)
	objc.ID(handle).Send(selectors().setMovableByWindowBackground, !ignore)
	objc.ID(handle).Send(selectors().setIgnoresMouseEvents, ignore)
}

// SetWindowAlpha sets the NSWindow alphaValue in [0, 1].
func SetWindowAlpha(handle uintptr, alpha float64) {
	if handle == 0 {
		return
	}
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	objc.ID(handle).Send(selectors().setAlphaValue, alpha)
}

// SetWindowCollectionBehavior sets the NSWindow collectionBehavior bitmask.
func SetWindowCollectionBehavior(handle uintptr, behavior uint64) {
	if handle == 0 {
		return
	}
	objc.ID(handle).Send(selectors().setCollectionBehavior, behavior)
}

// ConfigureOverlayWindow promotes a transparent overlay above the menu bar
// and Dock on the presenting Space without deactivating the frontmost application.
func ConfigureOverlayWindow(handle uintptr) {
	if handle == 0 {
		return
	}
	// Strip NSWindowStyleMaskTitled while keeping NSNonactivatingPanelMask so
	// AppKit allows spanning y=0 over the menu bar AND showing/focusing the
	// overlay does not deactivate (jitter) the underlying application.
	objc.ID(handle).Send(selectors().setStyleMask, uintptr(WindowStyleMaskBorderless|WindowStyleMaskNonactivatingPanel))
	objc.ID(handle).Send(selectors().setHasShadow, false)
	objc.ID(handle).Send(selectors().setAnimationBehavior, uintptr(WindowAnimationBehaviorNone))
	SetWindowLevel(handle, WindowLevelScreenSaver)
	SetWindowCollectionBehavior(handle, CollectionBehaviorFullScreenAux)
}

// ConfigureResultWindow keeps transient results on the presenting desktop.
// MoveToActiveSpace applies when explicitly ordering the reused panel in.
func ConfigureResultWindow(handle uintptr, pinned bool) {
	if handle == 0 {
		return
	}
	objc.ID(handle).Send(selectors().setAnimationBehavior, uintptr(WindowAnimationBehaviorNone))
	SetWindowLevel(handle, WindowLevelFloating)
	behavior := uint64(CollectionBehaviorMoveToActive | CollectionBehaviorFullScreenAux)
	if pinned {
		behavior = CollectionBehaviorDefault
	}
	SetWindowCollectionBehavior(handle, behavior)
}

// ConfigurePinWindow sets a floating utility panel (InputPanel)
// to the floating level with cross-Space behavior.
func ConfigurePinWindow(handle uintptr) {
	SetWindowLevel(handle, WindowLevelFloating)
	SetPinFollowSpaces(handle, true)
}

// ConfigurePinWindowWithSpaces configures a screenshot Pin window as a true
// borderless floating panel (avoiding titled-window corner clipping) with
// configurable cross-Space behavior.
func ConfigurePinWindowWithSpaces(handle uintptr, followSpaces bool) {
	if handle != 0 {
		objc.ID(handle).Send(selectors().setStyleMask, uintptr(WindowStyleMaskBorderless|WindowStyleMaskNonactivatingPanel))
		objc.ID(handle).Send(selectors().setHasShadow, true)
		objc.ID(handle).Send(selectors().setAnimationBehavior, uintptr(WindowAnimationBehaviorNone))
		objc.ID(handle).Send(selectors().setMovable, true)
		objc.ID(handle).Send(selectors().setMovableByWindowBackground, true)
	}
	SetWindowLevel(handle, WindowLevelFloating)
	SetPinFollowSpaces(handle, followSpaces)
}

// ConfigureFloatingOverlayWindow configures a frameless transparent floating
// overlay panel (such as a detached Pin toolbar with CSS drop shadow and
// in-window tooltips) without native window shadow or background drag.
func ConfigureFloatingOverlayWindow(handle uintptr, followSpaces bool) {
	if handle != 0 {
		objc.ID(handle).Send(selectors().setStyleMask, uintptr(WindowStyleMaskBorderless|WindowStyleMaskNonactivatingPanel))
		objc.ID(handle).Send(selectors().setHasShadow, false)
		objc.ID(handle).Send(selectors().setAnimationBehavior, uintptr(WindowAnimationBehaviorNone))
		objc.ID(handle).Send(selectors().setMovable, false)
		objc.ID(handle).Send(selectors().setMovableByWindowBackground, false)
	}
	SetWindowLevel(handle, WindowLevelFloating+1)
	SetPinFollowSpaces(handle, followSpaces)
}

// SetPinFollowSpaces toggles NSWindow canJoinAllSpaces behavior for a pin.
func SetPinFollowSpaces(handle uintptr, followSpaces bool) {
	if handle == 0 {
		return
	}
	if followSpaces {
		SetWindowCollectionBehavior(handle, CollectionBehaviorDefault)
		return
	}
	SetWindowCollectionBehavior(handle, CollectionBehaviorSameSpace)
}

// AddChildWindowAbove attaches childHandle to parentHandle using AppKit's
// addChildWindow:ordered: so WindowServer moves both windows in lockstep with
// zero frame lag during drags.
func AddChildWindowAbove(parentHandle, childHandle uintptr) {
	if parentHandle == 0 || childHandle == 0 || parentHandle == childHandle {
		return
	}
	objc.ID(parentHandle).Send(selectors().addChildWindow, objc.ID(childHandle), uintptr(WindowOrderingAbove))
}

// RemoveChildWindow detaches childHandle from parentHandle before hiding/closing.
func RemoveChildWindow(parentHandle, childHandle uintptr) {
	if parentHandle == 0 || childHandle == 0 {
		return
	}
	objc.ID(parentHandle).Send(selectors().removeChildWindow, objc.ID(childHandle))
}
