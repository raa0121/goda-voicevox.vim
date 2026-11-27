if exists('g:loaded_goda_voicevox')
  finish
endif
let g:loaded_goda_voicevox = 1

" Only commands and mappings: autoload/goda_voicevox.vim, and goda.vim with
" it, are read by their first use.
" No -bar: the text may have a "|".
command! -range -nargs=* GodaVoicevoxSpeak
      \ call goda_voicevox#speak(<line1>, <line2>, <q-args>)
command! -bar -range -nargs=1 -complete=file GodaVoicevoxSave
      \ call goda_voicevox#save(<line1>, <line2>, <q-args>)
command! -bar -nargs=? -complete=customlist,goda_voicevox#complete_speaker
      \ GodaVoicevoxSpeaker call goda_voicevox#set_speaker(<q-args>)
command! -bar GodaVoicevoxStop call goda_voicevox#stop()
command! -bar GodaVoicevoxBuild call goda_voicevox#build()

nnoremap <silent> <Plug>(goda-voicevox-speak)
      \ <Cmd>call goda_voicevox#speak(line('.'), line('.'))<CR>
xnoremap <silent> <Plug>(goda-voicevox-speak)
      \ <Cmd>call goda_voicevox#speak_visual()<CR><Esc>
nnoremap <silent> <Plug>(goda-voicevox-stop)
      \ <Cmd>call goda_voicevox#stop()<CR>
