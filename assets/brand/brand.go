// Package brand embeds Kairo's in-app artwork.
package brand

import _ "embed"

//go:embed logo.png
var LogoPNG []byte

//go:embed tray.png
var TrayPNG []byte
