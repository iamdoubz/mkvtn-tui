package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const sampleJSON = `{"container":{"recognized":true,"supported":true,"type":"Matroska","properties":{"title":"Movie"}},
"errors":[],"tracks":[
{"id":0,"type":"video","codec":"AVC/H.264/MPEG-4p10","properties":{"number":1,"codec_id":"V_MPEG4/ISO/AVC","language":"und","default_track":true}},
{"id":1,"type":"audio","codec":"AAC","properties":{"number":2,"codec_id":"A_AAC","language":"eng","language_ietf":"en","default_track":true}},
{"id":2,"type":"audio","codec":"AC-3","properties":{"number":3,"codec_id":"A_AC3","language":"ger","track_name":"Commentary"}},
{"id":3,"type":"subtitles","codec":"SubRip/SRT","properties":{"number":4,"codec_id":"S_TEXT/UTF8","language":"eng","forced_track":true}}],
"attachments":[{"id":1,"file_name":"a.ttf","content_type":"font/ttf","size":5,"properties":{"uid":12255991739493791108}},
{"id":2,"file_name":"b.txt","content_type":"text/plain","size":6,"properties":{"uid":7}}]}`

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
	if checkOutput("a/in.mkv", "a/../a/in.mkv", true) == nil {
		t.Error("checkOutput allowed overwriting input")
	}
}
