" goda-voicevox.vim - read text aloud with VOICEVOX CORE, on goda.vim.

" ScriptVersion in internal/voicevox/plugin.go.
let s:version = #{version: 4, module: 'github.com/raa0121/goda-voicevox.vim'}

" The plugin builds its own directory: there is no configuration of the user.
let s:goda = goda#configured#new('voicevox',
      \ extend(#{status: v:false, dir: expand('<sfile>:p:h:h')}, s:version))
call s:goda.register()

" The speeches being read or waiting, by their IDs: where their lines are
" in which buffer (top is 0 when the text is not of a buffer).  The IDs of
" the binary's notifications tell the speeches apart.
let s:speeches = {}
let s:last_id = 0

let s:prop = 'goda_voicevox_reading'
if has('nvim')
  let s:ns = nvim_create_namespace(s:prop)
endif

" A color scheme clears the default link.
function! s:define_highlight() abort
  highlight default link GodaVoicevoxReading Search
endfunction
call s:define_highlight()
augroup goda_voicevox
  autocmd!
  autocmd ColorScheme * call s:define_highlight()
augroup END

" ---------------------------------------------------------------------------
" API

function! goda_voicevox#build() abort
  call s:goda.build()
  call s:goda.register()
endfunction

" Read the lines {first} to {last} of the current buffer aloud, or {text}
" (a String or a List of lines) when it is given.
function! goda_voicevox#speak(first, last, text = v:null) abort
  if a:text is v:null || a:text is# ''
    let [lines, mode] = s:buffer_text(a:first, a:last)
    call s:speak(lines, a:first, mode)
  else
    call s:speak(type(a:text) == v:t_list ? a:text : split(a:text, "\n"), 0, 'plain')
  endif
endfunction

" Read the text of the Visual selection aloud.  It is read as it is, but in
" Markdown.
function! goda_voicevox#speak_visual() abort
  let mode = s:mode() ==# 'markdown' ? 'markdown' : 'plain'
  call s:speak(s:selection(), min([line('v'), line('.')]), mode)
endfunction

" Stop reading.  The binary is not started for it: then nothing is read.
function! goda_voicevox#stop() abort
  call s:end_speeches()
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
  let [lines, mode] = s:buffer_text(a:first, a:last)
  call s:request('save',
        \ #{style: s:style_id(), lines: lines, id: 0, mode: mode, first: a:first},
        \ path)
endfunction

" Read {text}, a String or a List of lines, aloud: for a notification.
" {opts}: "style", an ID or a label of goda_voicevox#speakers(); "queue",
" read it after what is being read instead of stopping it (default:
" g:goda_voicevox#say_queue).
function! goda_voicevox#say(text, opts = {}) abort
  let style = get(a:opts, 'style', s:style_id())
  if type(style) == v:t_string && style !~# '^\d\+$'
    try
      let found = filter(goda_voicevox#speakers(), {_, s -> s.label ==# style})
    catch
      call s:error(v:exception)
      return
    endtry
    if empty(found)
      call s:error('no talk style ' . style . ' (see :GodaVoicevoxSpeaker)')
      return
    endif
    let style = found[0].id
  endif
  let lines = type(a:text) == v:t_list ? a:text : split(a:text, "\n")
  call s:speak(lines, 0, 'plain', #{style: str2nr(style),
        \ queue: get(a:opts, 'queue', get(g:, 'goda_voicevox#say_queue', 0))})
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

" The Go side calls it as the line {index} of the speech {id} starts to be
" heard, and with an {index} of -1 once the speech ends.
"
" Vim runs it as a command of the channel, after which the screen is not
" redrawn: the highlight would show only at the next redraw, as when the
" cursor moves.
function! goda_voicevox#_reading(id, index) abort
  if !has_key(s:speeches, a:id)
    return
  endif
  call s:reading(a:id, a:index)
  redraw
endfunction

function! s:reading(id, index) abort
  let speech = s:speeches[a:id]
  if a:index < 0
    call s:end_speech(a:id)
    return
  endif
  if speech.top == 0 || !bufloaded(speech.bufnr)
    return
  endif
  call s:clear_highlight(speech.bufnr)
  let lnum = speech.top + a:index
  if lnum > getbufinfo(speech.bufnr)[0].linecount
    return
  endif
  call s:highlight(speech.bufnr, lnum)
  if get(g:, 'goda_voicevox#follow', 0)
    call s:follow(speech.bufnr, lnum)
  endif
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

" The notifications of the binary may come before goda#request() returns:
" s:speeches is set before it.
function! s:speak(lines, top, mode, opts = {}) abort
  let queue = get(a:opts, 'queue', v:false) ? v:true : v:false
  if !queue
    call s:end_speeches()
  endif
  let s:last_id += 1
  let id = s:last_id
  let s:speeches[id] = #{bufnr: bufnr('%'), top: a:top}
  let speech = #{style: get(a:opts, 'style', s:style_id()), lines: a:lines,
        \ id: id, mode: a:mode, first: a:top, queue: queue}
  if !s:request('speak', speech)
    call s:end_speech(id)
  endif
endfunction

" The lines {first} to {last} of the current buffer and the mode of the
" binary's Shape for them: in code, the comments alone.
function! s:buffer_text(first, last) abort
  let mode = s:mode()
  if mode ==# 'comment'
    let comments = s:comments(a:first, a:last)
    if comments isnot v:null
      return [comments, mode]
    endif
    let mode = 'plain'
  endif
  return [getline(a:first, a:last), mode]
endfunction

let s:prose_filetypes = ['text', 'help', 'gitcommit', 'mail', 'rst', 'org',
      \ 'asciidoc', 'tex', 'plaintex']

function! s:mode() abort
  if !get(g:, 'goda_voicevox#shape', 1)
    return 'plain'
  endif
  let filetypes = split(&filetype, '\.')
  if index(filetypes, 'markdown') >= 0
    return 'markdown'
  endif
  let prose = get(g:, 'goda_voicevox#prose_filetypes', s:prose_filetypes)
  if empty(filetypes)
        \ || !empty(filter(copy(filetypes), {_, f -> index(prose, f) >= 0}))
    return 'plain'
  endif
  return 'comment'
endfunction

" The comments of the lines, one String for each line, or v:null when the
" buffer is not highlighted: then what is a comment is not known.  The
" comments of a line are split by "\x1f", for the binary to take the marks
" out of each.
function! s:comments(first, last) abort
  if has('nvim')
    let found = luaeval(
          \ 'require("goda_voicevox.comments").treesitter(_A[1], _A[2], _A[3])',
          \ [bufnr('%'), a:first, a:last])
    if found isnot v:null
      return found
    endif
  endif
  if !exists('b:current_syntax')
    return v:null
  endif
  let comments = []
  for lnum in range(a:first, a:last)
    let parts = []
    let part = ''
    let col = 1
    for ch in split(getline(lnum), '\zs')
      if s:is_comment(lnum, col)
        let part .= ch
      elseif part !=# ''
        call add(parts, part)
        let part = ''
      endif
      let col += strlen(ch)
    endfor
    call add(comments, join(part ==# '' ? parts : parts + [part], "\x1f"))
  endfor
  return comments
endfunction

" Most syntax files name their groups of comments "...Comment" and link
" them to Comment; a TODO in a comment is Todo.
function! s:is_comment(lnum, col) abort
  let id = synID(a:lnum, a:col, 1)
  return synIDattr(id, 'name') =~? 'comment'
        \ || synIDattr(synIDtrans(id), 'name') =~# '^\%(Comment\|Todo\|SpecialComment\)$'
endfunction

function! s:end_speech(id) abort
  let speech = remove(s:speeches, a:id)
  if speech.top > 0
    call s:clear_highlight(speech.bufnr)
  endif
endfunction

function! s:end_speeches() abort
  for id in keys(s:speeches)
    call s:end_speech(id)
  endfor
endfunction

" Text properties and extmarks are of the buffer, and move with its lines
" when they are edited, unlike matchaddpos() of a window.
function! s:highlight(bufnr, lnum) abort
  let len = strlen(getbufline(a:bufnr, a:lnum)[0])
  if has('nvim')
    call nvim_buf_set_extmark(a:bufnr, s:ns, a:lnum - 1, 0,
          \ #{end_col: len, hl_group: 'GodaVoicevoxReading'})
    return
  endif
  if empty(prop_type_get(s:prop))
    call prop_type_add(s:prop, #{highlight: 'GodaVoicevoxReading'})
  endif
  call prop_add(a:lnum, 1, #{type: s:prop, bufnr: a:bufnr, length: len})
endfunction

function! s:clear_highlight(bufnr) abort
  if a:bufnr == 0 || !bufloaded(a:bufnr)
    return
  endif
  if has('nvim')
    call nvim_buf_clear_namespace(a:bufnr, s:ns, 0, -1)
  elseif !empty(prop_type_get(s:prop))
    call prop_remove(#{type: s:prop, bufnr: a:bufnr, all: v:true})
  endif
endfunction

" The cursor of the current window is left where it is out of Normal mode,
" not to move it under what is being typed.
function! s:follow(bufnr, lnum) abort
  for winid in win_findbuf(a:bufnr)
    if winid == win_getid() && mode() !=# 'n'
      continue
    endif
    call win_execute(winid, 'call cursor(' . a:lnum . ', 1) | normal! zv')
  endfor
endfunction

function! s:request(method, ...) abort
  try
    call call('goda#request', ['voicevox', a:method, s:config()] + a:000)
    return v:true
  catch
    call s:error(v:exception)
    return v:false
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
        \ credit_file: get(g:, 'goda_voicevox#credit_file', 0) ? v:true : v:false,
        \ cache_size: get(g:, 'goda_voicevox#cache_size', 64),
        \ params: get(g:, 'goda_voicevox#params', {}),
        \ speaker_params: get(g:, 'goda_voicevox#speaker_params', {}),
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
