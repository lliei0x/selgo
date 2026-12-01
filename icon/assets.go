package icon

import _ "embed"

//go:generate go run ./gen -out .

//go:embed tray.png
var Tray []byte

//go:embed icon.svg
var AppLogo []byte

//go:embed tray.svg
var SelectionLogo []byte
