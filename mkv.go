package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const minMajor = 88

type Track struct {
	ID      int // mkvmerge track ID (0-based), what users type
	Number  int // Matroska track number, what mkvpropedit selects with track:@N
	Type    string
	Codec   string
	CodecID string
	Props   string // read-only summary: "1920x1080" or "48kHz 2ch"
	Lang    string
	Name    string
	Default bool
	Forced  bool
	Keep    bool
	HasTags bool
}

// Extra is a whole-file element that can only be kept or dropped.
type Extra struct {
	Count int // 0 = not in the file
	Keep  bool
}

type Attachment struct {
	ID   int // mkvmerge attachment ID (1-based)
	UID  uint64
	Name string
	MIME string
	Size int64
	Keep bool
}

type File struct {
	Path        string
	Format      string
	Matroska    bool
	Title       string
	Tracks      []Track
	Attachments []Attachment
	Chapters    Extra // Count = chapter entries
	GlobalTags  Extra // Count = tag entries
	TrackTags   Extra // Count = tracks that have tags
}

// tool finds an MKVToolNix binary: $MKVTOOLNIX_DIR, then PATH, then the default Windows install dir.
func tool(name string) (string, error) {
	exe := name
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if d := os.Getenv("MKVTOOLNIX_DIR"); d != "" {
		return filepath.Join(d, exe), nil
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			p := filepath.Join(os.Getenv(env), "MKVToolNix", exe)
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("%s not found: install MKVToolNix >= %d or set MKVTOOLNIX_DIR", name, minMajor)
}

var versionRe = regexp.MustCompile(`v(\d+)\.(\d+)`)

func parseVersion(out string) (major, minor int, ok bool) {
	m := versionRe.FindStringSubmatch(out)
	if m == nil {
		return 0, 0, false
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor, true
}

// checkVersion returns the `mkvmerge --version` line, or an error if too old.
func checkVersion() (string, error) {
	bin, err := tool("mkvmerge")
	if err != nil {
		return "", err
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("%s --version: %w", bin, err)
	}
	line := strings.TrimSpace(string(out))
	major, _, ok := parseVersion(line)
	if !ok {
		return line, fmt.Errorf("cannot parse version from %q", line)
	}
	if major < minMajor {
		return line, fmt.Errorf("MKVToolNix v%d found, need >= v%d", major, minMajor)
	}
	return line, nil
}

func identifyJSON(path string) ([]byte, error) {
	bin, err := tool("mkvmerge")
	if err != nil {
		return nil, err
	}
	out, err := exec.Command(bin, "-J", path).Output()
	if err != nil {
		return nil, fmt.Errorf("mkvmerge -J: %w", err)
	}
	return out, nil
}

func identify(path string) (*File, error) {
	out, err := identifyJSON(path)
	if err != nil {
		return nil, err
	}
	return parseIdentify(path, out)
}

func parseIdentify(path string, data []byte) (*File, error) {
	var j struct {
		Errors    []string `json:"errors"`
		Container struct {
			Recognized bool   `json:"recognized"`
			Supported  bool   `json:"supported"`
			Type       string `json:"type"`
			Properties struct {
				Title string `json:"title"`
			} `json:"properties"`
		} `json:"container"`
		Tracks []struct {
			ID    int    `json:"id"`
			Type  string `json:"type"`
			Codec string `json:"codec"`
			P     struct {
				Number   int    `json:"number"`
				CodecID  string `json:"codec_id"`
				Lang     string `json:"language"`
				LangIETF string `json:"language_ietf"`
				Name     string `json:"track_name"`
				Default  bool   `json:"default_track"`
				Forced   bool   `json:"forced_track"`
				Pixels   string `json:"pixel_dimensions"`
				Hz       int    `json:"audio_sampling_frequency"`
				Channels int    `json:"audio_channels"`
			} `json:"properties"`
		} `json:"tracks"`
		Attachments []struct {
			ID   int    `json:"id"`
			Name string `json:"file_name"`
			MIME string `json:"content_type"`
			Size int64  `json:"size"`
			P    struct {
				UID uint64 `json:"uid"`
			} `json:"properties"`
		} `json:"attachments"`
		Chapters []struct {
			N int `json:"num_entries"`
		} `json:"chapters"`
		GlobalTags []struct {
			N int `json:"num_entries"`
		} `json:"global_tags"`
		TrackTags []struct {
			TrackID int `json:"track_id"`
		} `json:"track_tags"`
	}
	if err := json.Unmarshal(data, &j); err != nil {
		return nil, fmt.Errorf("parse mkvmerge -J: %w", err)
	}
	if len(j.Errors) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(j.Errors, "; "))
	}
	if !j.Container.Supported {
		return nil, fmt.Errorf("%s: unsupported or unrecognized file", path)
	}
	f := &File{Path: path, Format: j.Container.Type, Matroska: j.Container.Type == "Matroska", Title: j.Container.Properties.Title}
	for _, t := range j.Tracks {
		lang := t.P.LangIETF
		if lang == "" {
			lang = t.P.Lang
		}
		var props []string
		if t.P.Pixels != "" {
			props = append(props, t.P.Pixels)
		}
		if t.P.Hz > 0 {
			props = append(props, strconv.FormatFloat(float64(t.P.Hz)/1000, 'f', -1, 64)+"kHz")
		}
		if t.P.Channels > 0 {
			props = append(props, strconv.Itoa(t.P.Channels)+"ch")
		}
		f.Tracks = append(f.Tracks, Track{
			ID: t.ID, Number: t.P.Number, Type: t.Type, Codec: t.Codec, CodecID: t.P.CodecID,
			Props: strings.Join(props, " "),
			Lang:  lang, Name: t.P.Name, Default: t.P.Default, Forced: t.P.Forced, Keep: true,
		})
	}
	for _, a := range j.Attachments {
		f.Attachments = append(f.Attachments, Attachment{ID: a.ID, UID: a.P.UID, Name: a.Name, MIME: a.MIME, Size: a.Size, Keep: true})
	}
	f.Chapters.Keep, f.GlobalTags.Keep, f.TrackTags.Keep = true, true, true
	for _, c := range j.Chapters {
		f.Chapters.Count += c.N
	}
	for _, g := range j.GlobalTags {
		f.GlobalTags.Count += g.N
	}
	for _, tt := range j.TrackTags {
		for i := range f.Tracks {
			if f.Tracks[i].ID == tt.TrackID && !f.Tracks[i].HasTags {
				f.Tracks[i].HasTags = true
				f.TrackTags.Count++
			}
		}
	}
	return f, nil
}

func dropped(e Extra) bool { return e.Count > 0 && !e.Keep }

type extraRow struct {
	Label string
	E     *Extra
}

// extras lists the chapters/tags present in f, in display order.
func (f *File) extras() []extraRow {
	var rows []extraRow
	for _, r := range []extraRow{
		{fmt.Sprintf("Chapters (%d entries)", f.Chapters.Count), &f.Chapters},
		{fmt.Sprintf("Global tags (%d)", f.GlobalTags.Count), &f.GlobalTags},
		{fmt.Sprintf("Track tags (%d tracks)", f.TrackTags.Count), &f.TrackTags},
	} {
		if r.E.Count > 0 {
			rows = append(rows, r)
		}
	}
	return rows
}

func b01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// mergeArgs remuxes f into out, keeping only tracks with Keep and applying their properties.
func mergeArgs(f *File, out string) []string {
	args := []string{"-o", out, "--title", f.Title}
	kept := map[string][]string{}
	all := map[string]int{}
	for _, t := range f.Tracks {
		all[t.Type]++
		if !t.Keep {
			continue
		}
		id := strconv.Itoa(t.ID)
		kept[t.Type] = append(kept[t.Type], id)
		args = append(args,
			"--language", id+":"+t.Lang,
			"--track-name", id+":"+t.Name,
			"--default-track-flag", id+":"+b01(t.Default),
			"--forced-display-flag", id+":"+b01(t.Forced))
	}
	for _, s := range [][3]string{
		{"video", "--video-tracks", "--no-video"},
		{"audio", "--audio-tracks", "--no-audio"},
		{"subtitles", "--subtitle-tracks", "--no-subtitles"},
		{"buttons", "--button-tracks", "--no-buttons"},
	} {
		switch k := kept[s[0]]; {
		case len(k) == all[s[0]]:
		case len(k) == 0:
			args = append(args, s[2])
		default:
			args = append(args, s[1], strings.Join(k, ","))
		}
	}
	var att []string
	for _, a := range f.Attachments {
		if a.Keep {
			att = append(att, strconv.Itoa(a.ID))
		}
	}
	switch {
	case len(att) == len(f.Attachments):
	case len(att) == 0:
		args = append(args, "--no-attachments")
	default:
		args = append(args, "--attachments", strings.Join(att, ","))
	}
	if dropped(f.Chapters) {
		args = append(args, "--no-chapters")
	}
	if dropped(f.GlobalTags) {
		args = append(args, "--no-global-tags")
	}
	if dropped(f.TrackTags) {
		args = append(args, "--no-track-tags")
	}
	return append(args, f.Path)
}

// propeditArgs edits f in place and removes dropped attachments, chapters and tags; only valid for Matroska with no dropped tracks.
func propeditArgs(f *File) []string {
	args := []string{f.Path, "--edit", "info"}
	if f.Title == "" {
		args = append(args, "--delete", "title")
	} else {
		args = append(args, "--set", "title="+f.Title)
	}
	for _, t := range f.Tracks {
		args = append(args, "--edit", "track:@"+strconv.Itoa(t.Number),
			"--set", "language="+t.Lang,
			"--set", "flag-default="+b01(t.Default),
			"--set", "flag-forced="+b01(t.Forced))
		if t.Name == "" {
			args = append(args, "--delete", "name")
		} else {
			args = append(args, "--set", "name="+t.Name)
		}
	}
	for _, a := range f.Attachments {
		if !a.Keep {
			args = append(args, "--delete-attachment", "="+strconv.FormatUint(a.UID, 10))
		}
	}
	// An empty file name after --chapters / --tags SELECTOR: removes those elements.
	if dropped(f.Chapters) {
		args = append(args, "--chapters", "")
	}
	if dropped(f.GlobalTags) {
		args = append(args, "--tags", "global:")
	}
	if dropped(f.TrackTags) {
		for _, t := range f.Tracks {
			if t.HasTags {
				args = append(args, "--tags", "track:@"+strconv.Itoa(t.Number)+":")
			}
		}
	}
	return args
}

var extByCodec = map[string]string{
	"S_TEXT/UTF8": "srt", "S_TEXT/ASS": "ass", "S_TEXT/SSA": "ssa", "S_TEXT/WEBVTT": "vtt",
	"S_HDMV/PGS": "sup", "S_VOBSUB": "sub",
	"V_MPEG4/ISO/AVC": "h264", "V_MPEGH/ISO/HEVC": "h265", "V_AV1": "ivf", "V_VP8": "ivf", "V_VP9": "ivf",
	"V_MPEG2": "m2v",
	"A_AAC":   "aac", "A_AC3": "ac3", "A_EAC3": "eac3", "A_DTS": "dts", "A_FLAC": "flac", "A_OPUS": "opus",
	"A_VORBIS": "ogg", "A_TRUEHD": "thd", "A_MPEG/L3": "mp3", "A_MPEG/L2": "mp2", "A_PCM/INT/LIT": "wav",
}

func extFor(codecID string) string {
	if e, ok := extByCodec[codecID]; ok {
		return e
	}
	if strings.HasPrefix(codecID, "A_AAC") {
		return "aac"
	}
	return "bin"
}

// extractPath names the output for track t: <dir>/<stem>.track<ID>.<lang>.<ext>.
func extractPath(f *File, t Track, dir string) string {
	if dir == "" {
		dir = filepath.Dir(f.Path)
	}
	stem := strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
	return filepath.Join(dir, fmt.Sprintf("%s.track%d.%s.%s", stem, t.ID, t.Lang, extFor(t.CodecID)))
}

func extractArgs(f *File, tracks []Track, dir string) []string {
	args := []string{f.Path, "tracks"}
	for _, t := range tracks {
		args = append(args, fmt.Sprintf("%d:%s", t.ID, extractPath(f, t, dir)))
	}
	return args
}

// run executes an MKVToolNix tool in --gui-mode, reporting progress percentages.
// Exit code 1 means warnings only and counts as success.
func run(ctx context.Context, name string, args []string, progress func(int)) (warnings []string, err error) {
	bin, err := tool(name)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, append([]string{"--gui-mode"}, args...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var msgs []string
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if p, ok := strings.CutPrefix(line, "#GUI#progress "); ok {
			if n, err := strconv.Atoi(strings.TrimSuffix(p, "%")); err == nil && progress != nil {
				progress(n)
			}
			continue
		}
		if m, ok := strings.CutPrefix(line, "#GUI#warning "); ok {
			msgs = append(msgs, "warning: "+m)
		} else if m, ok := strings.CutPrefix(line, "#GUI#error "); ok {
			msgs = append(msgs, "error: "+m)
		} else if strings.HasPrefix(line, "Error:") || strings.HasPrefix(line, "Warning:") {
			msgs = append(msgs, line)
		}
	}
	err = cmd.Wait()
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		err = nil
	}
	if err != nil {
		if ctx.Err() != nil {
			return msgs, ctx.Err()
		}
		return msgs, fmt.Errorf("%s failed: %v\n%s", name, err, strings.Join(msgs, "\n"))
	}
	return msgs, nil
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}

// checkOutput refuses to clobber the input or an existing file.
func checkOutput(in, out string, force bool) error {
	if samePath(in, out) {
		return fmt.Errorf("output %s is the input file", out)
	}
	if _, err := os.Stat(out); err == nil && !force {
		return fmt.Errorf("%s exists (use -f to overwrite)", out)
	}
	return nil
}
