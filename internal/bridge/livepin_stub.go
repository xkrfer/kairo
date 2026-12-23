//go:build !darwin

package bridge

import (
	"errors"
	"image"
)

var errLivePinUnavailable = errors.New("live-pin: unavailable")

// SetLivePinCallbacks is a no-op stub off darwin.
func SetLivePinCallbacks(onState func(), onFreeze func(*image.NRGBA, float64, int, int) bool) error {
	return errLivePinUnavailable
}

// LivePinCapabilitiesJSON is unavailable off darwin.
func LivePinCapabilitiesJSON() (LivePinCapabilities, error) {
	return LivePinCapabilities{}, errLivePinUnavailable
}

// LivePinListJSON is unavailable off darwin.
func LivePinListJSON() (LivePinList, error) {
	return LivePinList{}, errLivePinUnavailable
}

// LivePinCreate is unavailable off darwin.
func LivePinCreate(req LivePinCreateRequest) (int64, error) {
	return 0, errLivePinUnavailable
}

// LivePinUpdate is unavailable off darwin.
func LivePinUpdate(id int64, patch LivePinUpdatePatch) error {
	return errLivePinUnavailable
}

// LivePinClose is unavailable off darwin.
func LivePinClose(id int64) error {
	return errLivePinUnavailable
}

// LivePinSetAllHidden is unavailable off darwin.
func LivePinSetAllHidden(hidden bool) error { return errLivePinUnavailable }

// LivePinSetAllPaused is unavailable off darwin.
func LivePinSetAllPaused(paused bool) error { return errLivePinUnavailable }

// LivePinResetClickThrough is unavailable off darwin.
func LivePinResetClickThrough() error { return errLivePinUnavailable }

// LivePinCloseAll is unavailable off darwin.
func LivePinCloseAll() error { return errLivePinUnavailable }

// LivePinSetArrangeCorner is unavailable off darwin.
func LivePinSetArrangeCorner(corner string) error { return errLivePinUnavailable }

// LivePinArrange is unavailable off darwin.
func LivePinArrange() error { return errLivePinUnavailable }

// LivePinRunOcclusionGuardian is unavailable off darwin.
func LivePinRunOcclusionGuardian() error { return errLivePinUnavailable }
