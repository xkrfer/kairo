package bridge

type PlaybackState uint8

const (
	PlaybackIdle PlaybackState = iota
	PlaybackPreparing
	PlaybackPlaying
	PlaybackFailed
)
