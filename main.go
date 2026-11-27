// Command goda-voicevox is the binary of goda-voicevox.vim. Build it with
// :GodaVoicevoxBuild.
package main

import (
	"github.com/Shougo/goda.vim/host"

	"github.com/raa0121/goda-voicevox.vim/internal/voicevox"
)

func main() { host.Main(voicevox.New()) }
