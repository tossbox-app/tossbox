//go:build tools

// gomobile bind needs golang.org/x/mobile in this module's graph; this
// import keeps it there ("go mod tidy" would drop it otherwise).
package tossbox

import _ "golang.org/x/mobile/bind"
