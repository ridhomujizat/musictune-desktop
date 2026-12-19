//go:build e2e

package main

// The automation plugin listens on the socket in $MYGO_AUTOMATION so
// mygo-automation can drive the app in end-to-end runs. Only e2e builds
// include it.
import _ "github.com/egoist/mygo/plugins/automation"
