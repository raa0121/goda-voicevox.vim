" goda-voicevox.vim - read text aloud with VOICEVOX CORE, on goda.vim.

" ScriptVersion in internal/voicevox/plugin.go.
let s:version = #{version: 1, module: 'github.com/raa0121/goda-voicevox.vim'}

" The plugin builds its own directory: there is no configuration of the user.
let s:goda = goda#configured#new('voicevox',
      \ extend(#{status: v:false, dir: expand('<sfile>:p:h:h')}, s:version))
call s:goda.register()

" ---------------------------------------------------------------------------
" API

function! goda_voicevox#build() abort
  call s:goda.build()
  call s:goda.register()
endfunction

" Read the lines {first} to {last} of the current buffer aloud, or {text}
" (a String or a List of lines) when it is given.
function! goda_voicevox#speak(first, last, text = v:null) abort
  call s:request('speak', s:style_id(), s:lines(a:first, a:last, a:text))
endfunction

" Read the text of the Visual selection aloud.
function! goda_voicevox#speak_visual() abort
  call s:request('speak', s:style_id(), s:selection())
endfunction

" Stop reading.  The binary is not started for it: then nothing is read.
function! goda_voicevox#stop() abort
  if goda#is_running('voicevox')
    call s:request_raw('stop')
  endif
endfunction

" Write the lines {first} to {last} read aloud to the WAV file {path}.
function! goda_voicevox#save(first, last, path) abort
  if empty(a:path)
    call s:error('give a file name')
    return
  endif
  let path = s:native(fnamemodify(expand(a:path), ':p'))
  call s:request('save', s:style_id(), s:lines(a:first, a:last, v:null), path)
endfunction

" The talk styles of the voice models: [{id, label}].
function! goda_voicevox#speakers() abort
  return goda#request('voicevox', 'speakers', s:config())
endfunction

" Set g:goda_voicevox#style_id to {style}: an ID, or a label of
" goda_voicevox#speakers() ("ずんだもん（ノーマル）"). Without {style}, choose
" one from the list.
function! goda_voicevox#set_speaker(style = '') abort
  try
    let speakers = goda_voicevox#speakers()
  catch
    call s:error(v:exception)
    return
  endtry
  if a:style ==# ''
    let current = s:style_id()
    let choices = ['Speaker:'] + map(copy(speakers), {i, s ->
          \ printf('%2d. %s%s', i + 1, s.label, s.id == current ? ' *' : '')})
    let n = inputlist(choices)
    if n < 1 || n > len(speakers)
      return
    endif
    let found = speakers[n - 1]
  else
    let found = get(filter(copy(speakers), {_, s ->
          \ string(s.id) ==# a:style || s.label ==# a:style}), 0, {})
    if empty(found)
      call s:error('no talk style ' . a:style . ' (see :GodaVoicevoxSpeaker)')
      return
    endif
  endif
  let g:goda_voicevox#style_id = found.id
  redraw
  echomsg 'goda-voicevox: ' . found.label . ' (' . found.id . ')'
endfunction

function! goda_voicevox#complete_speaker(arglead, cmdline, cursorpos) abort
  try
    let labels = map(goda_voicevox#speakers(), {_, s -> s.label})
  catch
    return []
  endtry
  return filter(labels, {_, l -> stridx(l, a:arglead) == 0})
endfunction

" The Go side calls it with the outcome of a job that runs in the
" background.
function! goda_voicevox#_message(kind, msg) abort
  if a:kind ==# 'error'
    call s:error(a:msg)
  else
    echomsg a:msg
  endif
endfunction

" ---------------------------------------------------------------------------
" Internal

function! s:request(method, ...) abort
  try
    call call('goda#request', ['voicevox', a:method, s:config()] + a:000)
  catch
    call s:error(v:exception)
  endtry
endfunction

function! s:request_raw(method) abort
  try
    call goda#request('voicevox', a:method)
  catch
    call s:error(v:exception)
  endtry
endfunction

function! s:config() abort
  return #{
        \ dir: s:path('goda_voicevox#dir'),
        \ core: s:path('goda_voicevox#core_path'),
        \ onnxruntime: s:path('goda_voicevox#onnxruntime_path'),
        \ dict: s:path('goda_voicevox#dict_dir'),
        \ models: s:path('goda_voicevox#models_dir'),
        \ dictionary: s:paths('goda_voicevox#dictionary'),
        \ }
endfunction

" Style 3 is ずんだもん（ノーマル） in the models of VOICEVOX.
function! s:style_id() abort
  return get(g:, 'goda_voicevox#style_id', 3)
endfunction

function! s:path(name) abort
  let path = get(g:, a:name, '')
  return empty(path) ? '' : s:native(fnamemodify(expand(path), ':p'))
endfunction

" A String or a List of paths.
function! s:paths(name) abort
  let paths = get(g:, a:name, [])
  let paths = type(paths) == v:t_list ? paths : [paths]
  return map(filter(copy(paths), {_, p -> !empty(p)}),
        \ {_, p -> s:native(fnamemodify(expand(p), ':p'))})
endfunction

" The binary is a native Windows program under MSYS2 and Cygwin, where Vim
" has paths of the form /c/....
function! s:native(path) abort
  if !has('win32unix') || !executable('cygpath')
    return a:path
  endif
  let out = system('cygpath -w ' . shellescape(a:path))
  return v:shell_error ? a:path : substitute(out, '\n\+$', '', '')
endfunction

function! s:lines(first, last, text) abort
  if a:text is v:null || a:text is# ''
    return getline(a:first, a:last)
  endif
  return type(a:text) == v:t_list ? a:text : split(a:text, "\n")
endfunction

" Called in Visual mode, from a <Cmd> mapping.
function! s:selection() abort
  return getregion(getpos('v'), getpos('.'), #{type: mode()})
endfunction

" goda#request() puts "goda: " before the error of the binary.
function! s:error(msg) abort
  let msg = substitute(a:msg, '^goda: ', '', '')
  echohl ErrorMsg
  echomsg msg =~# '^goda-voicevox: ' ? msg : 'goda-voicevox: ' . msg
  echohl None
endfunction
