package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sampleJSON = `{"container":{"recognized":true,"supported":true,"type":"Matroska","properties":{"title":"Movie"}},
"errors":[],"tracks":[
{"id":0,"type":"video","codec":"AVC/H.264/MPEG-4p10","properties":{"number":1,"codec_id":"V_MPEG4/ISO/AVC","pixel_dimensions":"1920x1080","language":"und","default_track":true}},
{"id":1,"type":"audio","codec":"AAC","properties":{"number":2,"codec_id":"A_AAC","audio_sampling_frequency":44100,"audio_channels":6,"language":"eng","language_ietf":"en","default_track":true}},
{"id":2,"type":"audio","codec":"AC-3","properties":{"number":3,"codec_id":"A_AC3","audio_sampling_frequency":48000,"audio_channels":2,"language":"ger","track_name":"Commentary"}},
{"id":3,"type":"subtitles","codec":"SubRip/SRT","properties":{"number":4,"codec_id":"S_TEXT/UTF8","language":"eng","forced_track":true}}],
"attachments":[{"id":1,"file_name":"a.ttf","content_type":"font/ttf","size":5,"properties":{"uid":12255991739493791108}},
{"id":2,"file_name":"b.txt","content_type":"text/plain","size":6,"properties":{"uid":7}}],
"chapters":[{"num_entries":12}],"global_tags":[{"num_entries":3}],
"track_tags":[{"num_entries":2,"track_id":1},{"num_entries":1,"track_id":3}]}`

func TestAll(t *testing.T) {
	if maj, min, ok := parseVersion("mkvmerge v88.0 ('All I Know') 64-bit"); !ok || maj != 88 || min != 0 {
		t.Fatalf("parseVersion: %d %d %v", maj, min, ok)
	}

	f, err := parseIdentify("in.mkv", []byte(sampleJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Tracks) != 4 || f.Tracks[1].Lang != "en" || f.Tracks[2].Name != "Commentary" || !f.Tracks[3].Forced || !f.Matroska {
		t.Fatalf("parseIdentify: %+v", f)
	}

	for i, want := range []string{"1920x1080", "44.1kHz 6ch", "48kHz 2ch", ""} {
		if f.Tracks[i].Props != want {
			t.Errorf("track %d Props = %q, want %q", i, f.Tracks[i].Props, want)
		}
	}
	if len(f.Attachments) != 2 || f.Attachments[0].UID != 12255991739493791108 {
		t.Fatalf("attachments: %+v", f.Attachments)
	}
	f.Attachments[0].Keep = false
	f.Tracks[2].Keep = false
	f.Tracks[3].Keep = false
	got := strings.Join(mergeArgs(f, "out.mkv"), " ")
	for _, want := range []string{"-o out.mkv", "--audio-tracks 1 ", "--no-subtitles", "--default-track-flag 1:1", "--title Movie", "--attachments 2 "} {
		if !strings.Contains(got, want) {
			t.Errorf("mergeArgs missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "--video-tracks") || strings.Contains(got, "2:") {
		t.Errorf("mergeArgs selected untouched/dropped tracks: %s", got)
	}

	f.Title = ""
	got = strings.Join(propeditArgs(f), " ")
	for _, want := range []string{"--delete title", "--edit track:@3 --set language=ger", "--set name=Commentary", "track:@4 --set language=eng --set flag-default=0 --set flag-forced=1 --delete name", "--delete-attachment =12255991739493791108"} {
		if !strings.Contains(got, want) {
			t.Errorf("propeditArgs missing %q in %s", want, got)
		}
	}

	f.Attachments[1].Keep = false
	if got := strings.Join(mergeArgs(f, "o"), " "); !strings.Contains(got, "--no-attachments") {
		t.Errorf("mergeArgs all attachments dropped: %s", got)
	}

	if p := extractPath(f, f.Tracks[3], "x"); p != filepath.Join("x", "in.track3.eng.srt") {
		t.Errorf("extractPath: %s", p)
	}
	if f.Chapters.Count != 12 || f.GlobalTags.Count != 3 || f.TrackTags.Count != 2 || !f.Tracks[3].HasTags || f.Tracks[0].HasTags || len(f.extras()) != 3 {
		t.Fatalf("chapters/tags: %+v %+v %+v", f.Chapters, f.GlobalTags, f.TrackTags)
	}
	if got := strings.Join(mergeArgs(f, "o"), " "); strings.Contains(got, "--no-chapters") || strings.Contains(got, "tags") {
		t.Errorf("mergeArgs dropped kept chapters/tags: %s", got)
	}
	f.Chapters.Keep, f.GlobalTags.Keep, f.TrackTags.Keep = false, false, false
	got = strings.Join(mergeArgs(f, "o"), " ")
	for _, want := range []string{"--no-chapters", "--no-global-tags", "--no-track-tags"} {
		if !strings.Contains(got, want) {
			t.Errorf("mergeArgs missing %q in %s", want, got)
		}
	}
	pe := propeditArgs(f)
	got = strings.Join(pe, " ")
	for _, want := range []string{"--tags global:", "--tags track:@2: --tags track:@4:"} {
		if !strings.Contains(got, want) {
			t.Errorf("propeditArgs missing %q in %s", want, got)
		}
	}
	if !slices.Contains(pe, "--chapters") || pe[slices.Index(pe, "--chapters")+1] != "" {
		t.Errorf("propeditArgs: want --chapters followed by empty arg: %q", pe)
	}

	if checkOutput("a/in.mkv", "a/../a/in.mkv", true) == nil {
		t.Error("checkOutput allowed overwriting input")
	}
}
