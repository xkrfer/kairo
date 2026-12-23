//go:build darwin

package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ===== Live Pin purego bridge (L1) =====
// All heap strings returned by kairo_live_pin_* are released with
// kairo_free_string. Freeze callbacks receive a borrowed buffer that Swift
// frees after the callback returns.

var (
	livePinCreateFn              func(req unsafe.Pointer, outErr unsafe.Pointer) int64
	livePinUpdateFn              func(id int64, patch unsafe.Pointer) int32
	livePinCloseFn               func(id int64) int32
	livePinSetAllHiddenFn        func(hidden int32)
	livePinSetAllPausedFn        func(paused int32)
	livePinResetClickThroughFn   func()
	livePinCloseAllFn            func()
	livePinArrangeFn             func()
	livePinSetArrangeCornerFn    func(string)
	livePinListJSONFn            func() unsafe.Pointer
	livePinCapabilitiesJSONFn    func() unsafe.Pointer
	livePinSetCallbacksFn        func(onState, onFreeze uintptr)
	livePinRunGuardianFn         func()
	livePinBindErr               error
	livePinBindOnce              sync.Once
	livePinCallbacksGeneration   atomic.Uint64
	livePinCallbacksMu           sync.RWMutex
	livePinCurrentStateCallback  func()
	livePinCurrentFreezeCallback func(*image.NRGBA, float64, int, int) bool
)

func bindLivePinSymbols(lib *nativeLibrary) error {
	handle := lib.handle
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("bridge: missing live pin export: %v", r)
			}
		}()
		purego.RegisterLibFunc(&livePinCreateFn, handle, "kairo_live_pin_create")
		purego.RegisterLibFunc(&livePinUpdateFn, handle, "kairo_live_pin_update")
		purego.RegisterLibFunc(&livePinCloseFn, handle, "kairo_live_pin_close")
		purego.RegisterLibFunc(&livePinSetAllHiddenFn, handle, "kairo_live_pin_set_all_hidden")
		purego.RegisterLibFunc(&livePinSetAllPausedFn, handle, "kairo_live_pin_set_all_paused")
		purego.RegisterLibFunc(&livePinResetClickThroughFn, handle, "kairo_live_pin_reset_click_through")
		purego.RegisterLibFunc(&livePinCloseAllFn, handle, "kairo_live_pin_close_all")
		purego.RegisterLibFunc(&livePinArrangeFn, handle, "kairo_live_pin_arrange")
		purego.RegisterLibFunc(&livePinSetArrangeCornerFn, handle, "kairo_live_pin_set_arrange_corner")
		purego.RegisterLibFunc(&livePinListJSONFn, handle, "kairo_live_pin_list_json")
		purego.RegisterLibFunc(&livePinCapabilitiesJSONFn, handle, "kairo_live_pin_capabilities_json")
		purego.RegisterLibFunc(&livePinSetCallbacksFn, handle, "kairo_live_pin_set_callbacks")
		purego.RegisterLibFunc(&livePinRunGuardianFn, handle, "kairo_live_pin_run_occlusion_guardian")
	}()
	if err != nil {
		return err
	}
	return nil
}

func bindLivePinOnce(lib *nativeLibrary) error {
	livePinBindOnce.Do(func() { livePinBindErr = bindLivePinSymbols(lib) })
	return livePinBindErr
}

func livePinStateCallback() func() {
	livePinCallbacksMu.RLock()
	defer livePinCallbacksMu.RUnlock()
	return livePinCurrentStateCallback
}

func livePinFreezeCallback() func(*image.NRGBA, float64, int, int) bool {
	livePinCallbacksMu.RLock()
	defer livePinCallbacksMu.RUnlock()
	return livePinCurrentFreezeCallback
}

// Callback trampolines live for the process lifetime (purego.NewCallback).
var livePinStateTrampoline = purego.NewCallback(func() {
	if fn := livePinStateCallback(); fn != nil {
		fn()
	}
})

var livePinFreezeTrampoline = purego.NewCallback(func(buf unsafe.Pointer, w, h int32, scale float64, x, y int32) int32 {
	fn := livePinFreezeCallback()
	if fn == nil {
		return 0
	}
	img, err := copyNativePixels(buf, w, h, 128<<20)
	if err != nil {
		return 0
	}
	if !fn(img, scale, int(x), int(y)) {
		return 0
	}
	return 1
})

// SetLivePinCallbacks registers state-change and freeze callbacks. Passing
// nil clears them. Callbacks run on the thread Swift invokes them from;
// handlers stay tiny and dispatch work themselves.
func SetLivePinCallbacks(onState func(), onFreeze func(*image.NRGBA, float64, int, int) bool) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	livePinCallbacksGeneration.Add(1)
	livePinCallbacksMu.Lock()
	livePinCurrentStateCallback = onState
	livePinCurrentFreezeCallback = onFreeze
	livePinCallbacksMu.Unlock()
	var statePtr, freezePtr uintptr
	if onState != nil {
		statePtr = livePinStateTrampoline
	}
	if onFreeze != nil {
		freezePtr = livePinFreezeTrampoline
	}
	livePinSetCallbacksFn(statePtr, freezePtr)
	return nil
}

// LivePinCapabilitiesJSON probes L1/L2 capability bits. The returned string
// is freed with kairo_free_string inside this function.
func LivePinCapabilitiesJSON() (LivePinCapabilities, error) {
	lib, err := loadNativeLibrary()
	if err != nil {
		return LivePinCapabilities{}, err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return LivePinCapabilities{}, err
	}
	ptr := livePinCapabilitiesJSONFn()
	if ptr == nil {
		return LivePinCapabilities{}, errors.New("live-pin: capabilities unavailable")
	}
	raw := takeCString(lib, ptr)
	var caps LivePinCapabilities
	if err := json.Unmarshal([]byte(raw), &caps); err != nil {
		return LivePinCapabilities{}, errors.New("live-pin: invalid capabilities")
	}
	return caps, nil
}

// LivePinListJSON decodes the current pin list.
func LivePinListJSON() (LivePinList, error) {
	lib, err := loadNativeLibrary()
	if err != nil {
		return LivePinList{}, err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return LivePinList{}, err
	}
	ptr := livePinListJSONFn()
	if ptr == nil {
		return LivePinList{}, errors.New("live-pin: list unavailable")
	}
	raw := takeCString(lib, ptr)
	if raw == "" {
		return LivePinList{Pins: []LivePinInfo{}}, nil
	}
	var list LivePinList
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return LivePinList{}, errors.New("live-pin: invalid list")
	}
	if list.Pins == nil {
		list.Pins = []LivePinInfo{}
	}
	return list, nil
}

// LivePinCreate creates a pin and returns its ID (0 on failure, sanitized error).
func LivePinCreate(req LivePinCreateRequest) (int64, error) {
	lib, err := loadNativeLibrary()
	if err != nil {
		return 0, err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return 0, err
	}
	data, err := json.Marshal(req)
	if err != nil {
		return 0, errors.New("live-pin: invalid request")
	}
	buf := append(data, 0)
	var errPtr unsafe.Pointer
	id := livePinCreateFn(unsafe.Pointer(&buf[0]), unsafe.Pointer(&errPtr))
	runtime.KeepAlive(buf)
	if errPtr != nil {
		return 0, takeNativeError(lib, errPtr)
	}
	if id == 0 {
		return 0, errors.New("live-pin: create failed")
	}
	return id, nil
}

// LivePinUpdate applies a patch to one pin.
func LivePinUpdate(id int64, patch LivePinUpdatePatch) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	if id == 0 {
		return errors.New("live-pin: invalid id")
	}
	data, err := json.Marshal(patch)
	if err != nil {
		return errors.New("live-pin: invalid patch")
	}
	buf := append(data, 0)
	rc := livePinUpdateFn(id, unsafe.Pointer(&buf[0]))
	runtime.KeepAlive(buf)
	if rc != 0 {
		return errors.New("live-pin: update failed")
	}
	return nil
}

// LivePinClose closes one pin.
func LivePinClose(id int64) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	if id == 0 {
		return errors.New("live-pin: invalid id")
	}
	if rc := livePinCloseFn(id); rc != 0 {
		return errors.New("live-pin: close failed")
	}
	return nil
}

// LivePinSetAllHidden hides/shows every live pin (⌥ H linkage).
func LivePinSetAllHidden(hidden bool) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	var v int32
	if hidden {
		v = 1
	}
	livePinSetAllHiddenFn(v)
	return nil
}

// LivePinSetAllPaused pauses/resumes every live pin.
func LivePinSetAllPaused(paused bool) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	var v int32
	if paused {
		v = 1
	}
	livePinSetAllPausedFn(v)
	return nil
}

// LivePinResetClickThrough clears click-through on every live pin.
func LivePinResetClickThrough() error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	livePinResetClickThroughFn()
	return nil
}

// LivePinCloseAll closes every live pin.
func LivePinCloseAll() error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	livePinCloseAllFn()
	return nil
}

// LivePinSetArrangeCorner changes the next arrangement without moving any pins.
func LivePinSetArrangeCorner(corner string) error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	livePinSetArrangeCornerFn(corner)
	return nil
}

// LivePinArrange auto-arranges all visible unlocked live pins neatly without overlap.
func LivePinArrange() error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	livePinArrangeFn()
	return nil
}

// LivePinRunOcclusionGuardian runs the blocking stdin-pipe guardian loop that
// restores per-window occlusion notifications when the parent Kairo process exits.
func LivePinRunOcclusionGuardian() error {
	lib, err := loadNativeLibrary()
	if err != nil {
		return err
	}
	if err := bindLivePinOnce(lib); err != nil {
		return err
	}
	livePinRunGuardianFn()
	return nil
}

