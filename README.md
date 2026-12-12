# mkvtn-tui

Headless CLI + TUI for MKVToolNix (v88+). It drives `mkvmerge`, `mkvpropedit` and `mkvextract` directly; you don't need `mkvtoolnix-gui`. You get one static binary for Linux and Windows, and the TUI works over SSH.

## Install

```sh
sudo apt install mkvtoolnix        # Linux: backend only, no GUI
go install github.com/iamdoubz/mkvtn-tui@latest   # or grab a release binary
```

On Windows, install MKVToolNix normally. `C:\Program Files\MKVToolNix` is found automatically. To point at a portable copy, set `MKVTOOLNIX_DIR`.

## Use

```sh
mkvtn movie.mkv                                   # TUI
mkvtn info movie.mkv                              # track table (--json for raw mkvmerge -J)
mkvtn edit movie.mkv --lang 1=eng --default 2=0 --title "Movie"   # in place, instant
mkvtn remux movie.mkv -o out.mkv --drop 2,3 --name 1=Stereo       # new file
mkvtn edit movie.mkv --drop-att all                               # strip attachments in place
mkvtn remux movie.mkv -o out.mkv --drop-att all                   # or while remuxing
mkvtn extract movie.mkv 3 4 -d subs/              # -> subs/movie.track3.eng.srt ...
mkvtn version
```

Track and attachment IDs are mkvmerge's, as shown by `info`. `--drop-att` takes `all` or a list like `1,3`. Nothing overwrites the input file, and existing outputs are only overwritten when you pass `-f`.

TUI keys: `space` keep/drop (track or attachment), `a` toggle all attachments, `d` default, `f` forced, `l` language, `n` name, `t` title, `s` save in place, `r` remux, `x` extract, `o` open, `q` quit.
