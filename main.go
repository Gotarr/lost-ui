// Lost UI copies EVE Online client settings between characters and accounts.
package main

import "github.com/Gotarr/lost-ui/internal/ui"

var version = "dev" // set with -ldflags "-X main.version=..."

func main() {
	ui.Run(version)
}
