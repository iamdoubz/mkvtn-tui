package main

import (
	"context"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
)

const usage = `mkvtn - headless CLI/TUI for MKVToolNix (>= v88)

Usage:
  mkvtn [tui] [FILE]                 interactive TUI
  mkvtn info [--json] FILE           list tracks (IDs are mkvmerge track IDs)
  mkvtn edit FILE [track opts]       edit header in place (mkvpropedit, Matroska only, fast)
  mkvtn remux FILE -o OUT [--drop IDS] [track opts] [-f]
                                     write a new file (mkvmerge)
  mkvtn extract FILE [-d DIR] [-f] ID...
                                     extract tracks (mkvextract)
  mkvtn version                      show detected MKVToolNix

Track opts (repeatable, ID=VALUE):
  --lang 1=eng   --name 1="Commentary"   --default 1=1   --forced 2=0   --title "Movie"
  --drop-att all | --drop-att 1,3   remove attachments (IDs from info)
  --drop-chapters   --drop-global-tags   --drop-track-tags

Set MKVTOOLNIX_DIR to use binaries from a specific directory.
`

// kv collects repeated ID=VALUE flags.
type kv []string

func (k *kv) String() string     { return strings.Join(*k, ",") }
func (k *kv) Set(s string) error { *k = append(*k, s); return nil }

type trackOpts struct {
	lang, name, def, forced  kv
	title, dropAtt           *string
	dropChap, dropGT, dropTT *bool
}

func addTrackOpts(fs *flag.FlagSet) *trackOpts {
	o := &trackOpts{}
	fs.Var(&o.lang, "lang", "ID=LANG")
	fs.Var(&o.name, "name", "ID=NAME")
	fs.Var(&o.def, "default", "ID=0|1")
	fs.Var(&o.forced, "forced", "ID=0|1")
	o.title = fs.String("title", "\x00", "segment title")
	o.dropAtt = fs.String("drop-att", "", "attachment IDs to remove, or all")
	o.dropChap = fs.Bool("drop-chapters", false, "remove chapters")
	o.dropGT = fs.Bool("drop-global-tags", false, "remove global tags")
	o.dropTT = fs.Bool("drop-track-tags", false, "remove track tags")
	return o
}

func findTrack(f *File, id string) (*Track, error) {
	n, err := strconv.Atoi(id)
	if err == nil {
		for i := range f.Tracks {
			if f.Tracks[i].ID == n {
				return &f.Tracks[i], nil
			}
		}
	}
	return nil, fmt.Errorf("no track with ID %q", id)
}

func dropAttachments(f *File, spec string) error {
	if spec == "" {
		return nil
	}
	ids := map[string]bool{}
	for _, id := range strings.Split(spec, ",") {
		ids[strings.TrimSpace(id)] = true
	}
	for i := range f.Attachments {
		if a := &f.Attachments[i]; spec == "all" || ids[strconv.Itoa(a.ID)] {
			a.Keep = false
			delete(ids, strconv.Itoa(a.ID))
		}
	}
	if spec != "all" && len(ids) > 0 {
		return fmt.Errorf("--drop-att: no attachment with ID %s", strings.Join(slices.Sorted(maps.Keys(ids)), ","))
	}
	return nil
}

func (o *trackOpts) apply(f *File) error {
	if *o.title != "\x00" {
		f.Title = *o.title
	}
	if err := dropAttachments(f, *o.dropAtt); err != nil {
		return err
	}
	f.Chapters.Keep = f.Chapters.Keep && !*o.dropChap
	f.GlobalTags.Keep = f.GlobalTags.Keep && !*o.dropGT
	f.TrackTags.Keep = f.TrackTags.Keep && !*o.dropTT
	set := func(list kv, fn func(*Track, string) error) error {
		for _, s := range list {
			id, val, ok := strings.Cut(s, "=")
			if !ok {
				return fmt.Errorf("%q: want ID=VALUE", s)
			}
			t, err := findTrack(f, id)
			if err != nil {
				return err
			}
			if err := fn(t, val); err != nil {
				return err
			}
		}
		return nil
	}
	if err := set(o.lang, func(t *Track, v string) error { t.Lang = v; return nil }); err != nil {
		return err
	}
	if err := set(o.name, func(t *Track, v string) error { t.Name = v; return nil }); err != nil {
		return err
	}
	if err := set(o.def, func(t *Track, v string) (err error) { t.Default, err = strconv.ParseBool(v); return }); err != nil {
		return err
	}
	return set(o.forced, func(t *Track, v string) (err error) { t.Forced, err = strconv.ParseBool(v); return })
}

// parse lets flags appear before or after positional args.
func parse(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for {
		fs.Parse(args) // ExitOnError
		args = fs.Args()
		if len(args) == 0 {
			return pos
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "mkvtn:", err)
	os.Exit(1)
}

func one(pos []string, what string) string {
	if len(pos) != 1 {
		die(fmt.Errorf("%s: expected exactly one FILE", what))
	}
	return pos[0]
}

func cliProgress(p int) { fmt.Fprintf(os.Stderr, "\rprogress %3d%%", p) }

func runCLI(ctx context.Context, name string, args []string) {
	warns, err := run(ctx, name, args, cliProgress)
	fmt.Fprintln(os.Stderr)
	for _, w := range warns {
		fmt.Fprintln(os.Stderr, w)
	}
	if err != nil {
		die(err)
	}
}

func main() {
	args := os.Args[1:]
	cmd := "tui"
	if len(args) > 0 {
		switch args[0] {
		case "tui", "info", "edit", "remux", "extract", "version":
			cmd, args = args[0], args[1:]
		case "-h", "--help", "help":
			fmt.Print(usage)
			return
		}
	}

	ver, err := checkVersion()
	if cmd == "version" {
		// Go stamps the git tag (or a dated pseudo-version with the commit, +dirty if modified).
		if bi, ok := debug.ReadBuildInfo(); ok {
			fmt.Println("mkvtn", bi.Main.Version)
		}
		fmt.Println(ver)
		if err != nil {
			die(err)
		}
		return
	}
	if err != nil {
		die(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }

	switch cmd {
	case "tui":
		pos := parse(fs, args)
		if len(pos) > 1 {
			die(fmt.Errorf("tui: at most one FILE"))
		}
		path := ""
		if len(pos) == 1 {
			path = pos[0]
		}
		if err := runTUI(path); err != nil {
			die(err)
		}

	case "info":
		asJSON := fs.Bool("json", false, "raw mkvmerge -J output")
		path := one(parse(fs, args), cmd)
		if *asJSON {
			out, err := identifyJSON(path)
			if err != nil {
				die(err)
			}
			os.Stdout.Write(out)
			return
		}
		f, err := identify(path)
		if err != nil {
			die(err)
		}
		fmt.Printf("%s  [%s]  title: %q\n", f.Path, f.Format, f.Title)
		fmt.Printf("%-3s %-10s %-22s %-14s %-8s %-4s %-4s %s\n", "ID", "TYPE", "CODEC", "PROPERTIES", "LANG", "DEF", "FRC", "NAME")
		for _, t := range f.Tracks {
			fmt.Printf("%-3d %-10s %-22s %-14s %-8s %-4s %-4s %s\n", t.ID, t.Type, t.Codec, t.Props, t.Lang, yn(t.Default), yn(t.Forced), t.Name)
		}
		if ex := f.extras(); len(ex) > 0 {
			fmt.Println()
			for _, r := range ex {
				fmt.Println(r.Label)
			}
		}
		if len(f.Attachments) > 0 {
			fmt.Printf("\n%-3s %-24s %-10s %s\n", "AID", "MIME", "SIZE", "NAME")
			for _, a := range f.Attachments {
				fmt.Printf("%-3d %-24s %-10d %s\n", a.ID, a.MIME, a.Size, a.Name)
			}
		}

	case "edit":
		o := addTrackOpts(fs)
		path := one(parse(fs, args), cmd)
		f, err := identify(path)
		if err != nil {
			die(err)
		}
		if !f.Matroska {
			die(fmt.Errorf("%s is %s, in-place edit needs Matroska; use remux", path, f.Format))
		}
		if err := o.apply(f); err != nil {
			die(err)
		}
		runCLI(ctx, "mkvpropedit", propeditArgs(f))

	case "remux":
		o := addTrackOpts(fs)
		out := fs.String("o", "", "output file (required)")
		drop := fs.String("drop", "", "comma-separated track IDs to remove")
		force := fs.Bool("f", false, "overwrite existing output")
		path := one(parse(fs, args), cmd)
		if *out == "" {
			die(fmt.Errorf("remux: -o OUT is required"))
		}
		if err := checkOutput(path, *out, *force); err != nil {
			die(err)
		}
		f, err := identify(path)
		if err != nil {
			die(err)
		}
		if *drop != "" {
			for _, id := range strings.Split(*drop, ",") {
				t, err := findTrack(f, strings.TrimSpace(id))
				if err != nil {
					die(err)
				}
				t.Keep = false
			}
		}
		if err := o.apply(f); err != nil {
			die(err)
		}
		runCLI(ctx, "mkvmerge", mergeArgs(f, *out))

	case "extract":
		dir := fs.String("d", "", "output directory (default: next to FILE)")
		force := fs.Bool("f", false, "overwrite existing outputs")
		pos := parse(fs, args)
		if len(pos) < 2 {
			die(fmt.Errorf("extract: need FILE and at least one track ID"))
		}
		f, err := identify(pos[0])
		if err != nil {
			die(err)
		}
		var tracks []Track
		for _, id := range pos[1:] {
			t, err := findTrack(f, id)
			if err != nil {
				die(err)
			}
			if err := checkOutput(f.Path, extractPath(f, *t, *dir), *force); err != nil {
				die(err)
			}
			tracks = append(tracks, *t)
		}
		runCLI(ctx, "mkvextract", extractArgs(f, tracks, *dir))
		for _, t := range tracks {
			fmt.Println(extractPath(f, t, *dir))
		}
	}
}

func yn(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
