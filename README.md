# goda-voicevox.vim

Read text aloud from Vim with [VOICEVOX CORE](https://github.com/VOICEVOX/voicevox_core).
Built on [goda.vim](https://github.com/Shougo/goda.vim), with
[nanoda](https://github.com/aethiopicuschan/nanoda) for VOICEVOX CORE and
[oto](https://github.com/ebitengine/oto) for the sound.

- One Go binary, no cgo, no VOICEVOX ENGINE server: VOICEVOX CORE is loaded
  into the binary.
- Vim does not wait: the text is made and played in the background, and the
  first line is heard while the next ones are made (streamed with VOICEVOX
  CORE 0.17.1 or later).
- A voice model is loaded when one of its styles is used first.
- The line being heard is highlighted.
- A dictionary gives the readings of words such as "Vim".
- The marks of Markdown are not read, and of code only the comments are.
- A script is read by its speakers: `ずんだもん「こんにちは」`.
- The speed, pitch, intonation, volume and silences of the voices can be
  changed, for every speaker or for one.
- A line read again is not made again: the sound of the lines read last is kept.

## Requirements

- Vim 9.1 or later with `+job` and `+channel`, or Neovim 0.11 or later.
- [goda.vim](https://github.com/Shougo/goda.vim) 0.14 or later.
- Go 1.26 or later to build the binary.
- VOICEVOX CORE 0.16 or 0.17 (0.17.1 or later to stream), with its ONNX
  Runtime, the Open JTalk dictionary and voice models, from the
  [downloader](https://github.com/VOICEVOX/voicevox_core/blob/main/docs/guide/user/downloader.md).

## Install

```toml
[[plugins]]
repo = 'Shougo/goda.vim'

[[plugins]]
repo = 'raa0121/goda-voicevox.vim'
depends = 'goda.vim'
```

To load it lazily, load it on its commands and mappings:

```toml
[[plugins]]
repo = 'raa0121/goda-voicevox.vim'
depends = 'goda.vim'
on_cmd = ['GodaVoicevoxSpeak', 'GodaVoicevoxSpeakBuffer', 'GodaVoicevoxStop', 'GodaVoicevoxSave', 'GodaVoicevoxSpeaker', 'GodaVoicevoxBuild']
on_map = {nx = '<Plug>(goda-voicevox-speak)', n = ['<Plug>(goda-voicevox-speak-buffer)', '<Plug>(goda-voicevox-stop)']}
```

and on its functions: `goda_voicevox#say()` called from an autocmd before the
plugin is loaded is not found otherwise. goda-pm.vim (with goda-pm-ext-lazy),
dpp.vim and dein.vim load a lazy plugin on the functions of its name
(`goda_voicevox#`) by themselves; with another plugin manager, make it load
the plugin on them too.

Get VOICEVOX CORE with the downloader (it asks you to accept the terms of
the voice models):

```powershell
Invoke-WebRequest https://github.com/VOICEVOX/voicevox_core/releases/latest/download/download-windows-x64.exe -OutFile ./download.exe
./download.exe --output C:/voicevox_core
```

Tell the plugin where it is, and build the binary once, and again after
every update:

```vim
let g:goda_voicevox#dir = 'C:/voicevox_core'
:GodaVoicevoxBuild
```

## Usage

```vim
:GodaVoicevoxSpeak                 " read the current line
:'<,'>GodaVoicevoxSpeak            " read the lines
:GodaVoicevoxSpeak こんにちは       " read the text
:GodaVoicevoxSpeakBuffer           " read the whole buffer
:GodaVoicevoxStop                  " stop reading
:%GodaVoicevoxSave ~/hello.wav     " write the buffer read aloud
:GodaVoicevoxSpeaker               " choose the speaker from a list
:GodaVoicevoxSpeaker ずんだもん（あまあま）

" Read the line, or the characters of the selection.
nmap <Leader>v <Plug>(goda-voicevox-speak)
xmap <Leader>v <Plug>(goda-voicevox-speak)
nmap <Leader>V <Plug>(goda-voicevox-stop)
```

A new reading stops the one before it.

Open JTalk reads most English words letter by letter. Give their readings in
a dictionary file, a word and its reading split by a tab on each line:

```
Vim	ヴィム
goda	ゴーダ
```

```vim
let g:goda_voicevox#dictionary = '~/.config/goda-voicevox/dict.tsv'
" Move the cursor to the line being heard.
let g:goda_voicevox#follow = 1
```

A line that begins with a speaker and "「" is read by that speaker, so a
script can be read, or saved into one WAV file:

```
ずんだもん「こんにちは、なのだ」
四国めたん（あまあま）「やっほー」
```

Change the voices, for every speaker, and for one speaker or style over it:

```vim
let g:goda_voicevox#params = #{speed: 1.2, post_phoneme: 0.3}
let g:goda_voicevox#speaker_params = {
      \ 'ずんだもん': #{pitch: 0.05},
      \ 'ずんだもん（あまあま）': #{speed: 0.9},
      \ }
```

The keys are `speed`, `pitch`, `intonation`, `volume`, `pre_phoneme` and
`post_phoneme` (the silences before and after a line, in seconds).

Tell of an event:

```vim
autocmd QuickFixCmdPost make call goda_voicevox#say(
      \ empty(getqflist()) ? 'ビルド完了なのだ' : 'エラーがあるのだ')
" Read it after what is being read, instead of stopping it.
let g:goda_voicevox#say_queue = 1
```

See `:help goda-voicevox` for the options.

## Terms of the voices

goda-voicevox.vim is MIT, and so are VOICEVOX CORE and its ONNX Runtime, but
every voice model has terms of its own: see the README of the models the
downloader got. Most of them want a credit such as "VOICEVOX:ずんだもん" where
you publish what they read. `:GodaVoicevoxSave` writes those credits into the
WAV file, and with `let g:goda_voicevox#credit_file = 1` into a text file of
the same name, but some models want another form or more: see their terms.

## Development

```sh
go test ./...
```

## License

MIT. See [LICENSE](LICENSE).
