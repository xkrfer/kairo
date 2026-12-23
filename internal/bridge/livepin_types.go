package bridge

// LivePinCreateRequest is the JSON payload for kairo_live_pin_create.
type LivePinCreateRequest struct {
	Kind          string  `json:"kind"`
	WindowID      uint32  `json:"windowID,omitempty"`
	DisplayID     uint32  `json:"displayID,omitempty"`
	CropX         float64 `json:"cropX,omitempty"`
	CropY         float64 `json:"cropY,omitempty"`
	CropW         float64 `json:"cropW,omitempty"`
	CropH         float64 `json:"cropH,omitempty"`
	X             float64 `json:"x,omitempty"`
	Y             float64 `json:"y,omitempty"`
	Width         float64 `json:"width,omitempty"`
	Height        float64 `json:"height,omitempty"`
	PinX          float64 `json:"pinX,omitempty"`
	PinY          float64 `json:"pinY,omitempty"`
	PinWidth      float64 `json:"pinWidth,omitempty"`
	PinHeight     float64 `json:"pinHeight,omitempty"`
	FPS           int     `json:"fps,omitempty"`
	Opacity       float64 `json:"opacity,omitempty"`
	CornerRadius  float64 `json:"cornerRadius,omitempty"`
	AlwaysOnTop   *bool   `json:"alwaysOnTop,omitempty"`
	FollowSpaces  *bool   `json:"followSpaces,omitempty"`
	MaxConcurrent int     `json:"maxConcurrent,omitempty"`
	AdaptiveScale *bool   `json:"adaptiveScale,omitempty"`
	AutoHide      *bool   `json:"autoHide,omitempty"`
	ShowPill      *bool   `json:"showPill,omitempty"`
	Chinese       *bool   `json:"chinese,omitempty"`
	L2Space       *bool   `json:"l2Space,omitempty"`
	L2Occlusion   *bool   `json:"l2Occlusion,omitempty"`
}

// LivePinUpdatePatch is the JSON payload for kairo_live_pin_update.
type LivePinUpdatePatch struct {
	Paused        *bool    `json:"paused,omitempty"`
	FPS           *int     `json:"fps,omitempty"`
	Opacity       *float64 `json:"opacity,omitempty"`
	CornerRadius  *float64 `json:"cornerRadius,omitempty"`
	ShowPill      *bool    `json:"showPill,omitempty"`
	Locked        *bool    `json:"locked,omitempty"`
	ClickThrough  *bool    `json:"clickThrough,omitempty"`
	AlwaysOnTop   *bool    `json:"alwaysOnTop,omitempty"`
	FollowSpaces  *bool    `json:"followSpaces,omitempty"`
	Locate        bool     `json:"locate,omitempty"`
	JumpToSource  bool     `json:"jumpToSource,omitempty"`
	Freeze        bool     `json:"freeze,omitempty"`
}

// LivePinInfo is one entry of kairo_live_pin_list_json.
type LivePinInfo struct {
	ID           int64   `json:"id"`
	Kind         string  `json:"kind"`
	State        string  `json:"state"`
	FPS          int     `json:"fps"`
	Opacity      float64 `json:"opacity"`
	CornerRadius float64 `json:"cornerRadius"`
	ShowPill     bool    `json:"showPill"`
	Locked       bool    `json:"locked"`
	ClickThrough bool    `json:"clickThrough"`
	FollowSpaces bool    `json:"followSpaces"`
	Paused       bool    `json:"paused"`
}

// LivePinList is the decoded list payload.
type LivePinList struct {
	Pins          []LivePinInfo `json:"pins"`
	SharedStreams int           `json:"sharedStreams"`
	Count         int           `json:"count"`
}

// LivePinCapabilities is the fixed L1/L2 probe payload.
type LivePinCapabilities struct {
	L1          bool `json:"l1"`
	L2Space     bool `json:"l2Space"`
	L2Occlusion bool `json:"l2Occlusion"`
}
