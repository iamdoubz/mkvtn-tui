package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type progressMsg int
type doneMsg struct {
	warns  []string
	err    error
	reload bool
}

type model struct {
	f        *File
	cur      int // rows are tracks, then attachments
	input    textinput.Model
	inputFor string // "" when not prompting: open, lang, name, title, remux
	running  string
	pct      int
	cancel   context.CancelFunc
	events   chan tea.Msg
	status   string
}

func runTUI(path string) error {
	m := &model{input: textinput.New()}
	if path != "" {
		m.open(path)
	}
	if m.f == nil {
		m.prompt("open", "File: ", path)
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

func (m *model) open(path string) {
	f, err := identify(path)
	if err != nil {
		m.status = "error: " + err.Error()
		return
	}
	m.f, m.cur, m.status = f, 0, ""
}

func (m *model) prompt(purpose, label, value string) tea.Cmd {
	m.inputFor = purpose
	m.input.Prompt = label
	m.input.SetValue(value)
	m.input.CursorEnd()
	return m.input.Focus()
}

func (m *model) Init() tea.Cmd {
	if m.inputFor != "" {
		return m.input.Focus()
	}
	return nil
}

func wait(ch chan tea.Msg) tea.Cmd { return func() tea.Msg { return <-ch } }

func (m *model) start(label, tool string, args []string, reload bool) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.running, m.pct, m.cancel, m.status = label, 0, cancel, ""
	m.events = make(chan tea.Msg, 16)
	go func() {
		warns, err := run(ctx, tool, args, func(p int) {
			select { // ponytail: drop progress updates if the UI lags, the next one catches up
			case m.events <- progressMsg(p):
			default:
			}
		})
		m.events <- doneMsg{warns, err, reload}
	}()
	return wait(m.events)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case progressMsg:
		m.pct = int(msg)
		return m, wait(m.events)
	case doneMsg:
		m.cancel()
		label := m.running
		m.running = ""
		if msg.err != nil {
			m.status = label + " failed: " + msg.err.Error()
		} else {
			m.status = label + " done"
			if msg.reload {
				m.open(m.f.Path)
			}
		}
		if len(msg.warns) > 0 {
			m.status += "\n" + strings.Join(msg.warns, "\n")
		}
		return m, nil
	case tea.KeyPressMsg:
		if m.running != "" {
			if k := msg.String(); k == "ctrl+c" || k == "esc" {
				m.cancel()
			}
			return m, nil
		}
		if m.inputFor != "" {
			return m.updateInput(msg)
		}
		return m.updateList(msg)
	}
	if m.inputFor != "" {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *model) updateInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		if m.f == nil {
			return m, tea.Quit
		}
		m.inputFor = ""
		return m, nil
	case "enter":
		v, purpose := strings.TrimSpace(m.input.Value()), m.inputFor
		m.inputFor = ""
		switch purpose {
		case "open":
			m.open(v)
			if m.f == nil {
				return m, m.prompt("open", "File: ", v)
			}
		case "lang":
			m.f.Tracks[m.cur].Lang = v
		case "name":
			m.f.Tracks[m.cur].Name = v
		case "title":
			m.f.Title = v
		case "remux":
			if err := checkOutput(m.f.Path, v, false); err != nil {
				m.status = "error: " + err.Error()
				return m, nil
			}
			return m, m.start("remux", "mkvmerge", mergeArgs(m.f, v), false)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *model) updateList(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := m.f
	ex := f.extras()
	nt, ne := len(f.Tracks), len(ex)
	rows := nt + ne + len(f.Attachments)
	var t *Track // nil when the cursor is not on a track
	if m.cur < nt {
		t = &f.Tracks[m.cur]
	}
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "o":
		return m, m.prompt("open", "File: ", f.Path)
	case "up", "k":
		m.cur = max(m.cur-1, 0)
	case "down", "j":
		m.cur = max(min(m.cur+1, rows-1), 0)
	case "space":
		switch i := m.cur; {
		case i < nt:
			t.Keep = !t.Keep
		case i < nt+ne:
			ex[i-nt].E.Keep = !ex[i-nt].E.Keep
		case i < rows:
			f.Attachments[i-nt-ne].Keep = !f.Attachments[i-nt-ne].Keep
		}
	case "a":
		if len(f.Attachments) > 0 {
			keep := !f.Attachments[0].Keep
			for i := range f.Attachments {
				f.Attachments[i].Keep = keep
			}
		}
	case "t":
		return m, m.prompt("title", "Title: ", f.Title)
	case "r":
		stem := strings.TrimSuffix(f.Path, filepath.Ext(f.Path))
		return m, m.prompt("remux", "Remux to: ", stem+".remux.mkv")
	case "s":
		if !f.Matroska {
			m.status = "in-place save needs Matroska; use r to remux"
			return m, nil
		}
		for _, tr := range f.Tracks {
			if !tr.Keep {
				m.status = "removing tracks needs a remux; use r"
				return m, nil
			}
		}
		return m, m.start("save", "mkvpropedit", propeditArgs(f), true)
	}
	if t == nil {
		return m, nil
	}
	switch msg.String() {
	case "d":
		t.Default = !t.Default
	case "f":
		t.Forced = !t.Forced
	case "l":
		return m, m.prompt("lang", "Language (e.g. eng, en-US): ", t.Lang)
	case "n":
		return m, m.prompt("name", "Track name: ", t.Name)
	case "x":
		out := extractPath(f, *t, "")
		if err := checkOutput(f.Path, out, false); err != nil {
			m.status = "error: " + err.Error()
			return m, nil
		}
		return m, m.start("extract → "+out, "mkvextract", extractArgs(f, []Track{*t}, ""), false)
	}
	return m, nil
}

func check(b bool, s string) string {
	if b {
		return s
	}
	return strings.Repeat(" ", len(s))
}

func cursor(on bool) string { return check(on, ">") + " " }

func (m *model) View() tea.View {
	var b strings.Builder
	if m.f != nil {
		fmt.Fprintf(&b, "%s  [%s]\nTitle: %s\n\n", m.f.Path, m.f.Format, m.f.Title)
		fmt.Fprintf(&b, "   KEEP ID  %-10s %-20s %-14s %-8s DEF FRC NAME\n", "TYPE", "CODEC", "PROPERTIES", "LANG")
		for i, t := range m.f.Tracks {
			fmt.Fprintf(&b, "%s [%s]  %-3d %-10s %-20.20s %-14s %-8s  %s   %s  %s\n",
				cursor(i == m.cur), check(t.Keep, "x"), t.ID, t.Type, t.Codec, t.Props, t.Lang, check(t.Default, "*"), check(t.Forced, "*"), t.Name)
		}
		nt, ex := len(m.f.Tracks), m.f.extras()
		if len(ex) > 0 {
			b.WriteString("\n   KEEP CHAPTERS & TAGS\n")
			for i, r := range ex {
				fmt.Fprintf(&b, "%s [%s]  %s\n", cursor(nt+i == m.cur), check(r.E.Keep, "x"), r.Label)
			}
		}
		if len(m.f.Attachments) > 0 {
			fmt.Fprintf(&b, "\n   KEEP AID %-24s %-10s NAME\n", "MIME", "SIZE")
			for i, a := range m.f.Attachments {
				fmt.Fprintf(&b, "%s [%s]  %-3d %-24.24s %-10d %s\n",
					cursor(nt+len(ex)+i == m.cur), check(a.Keep, "x"), a.ID, a.MIME, a.Size, a.Name)
			}
		}
		b.WriteString("\n")
	}
	switch {
	case m.running != "":
		n := m.pct / 5
		fmt.Fprintf(&b, "%s [%s%s] %d%%   (esc to cancel)\n", m.running, strings.Repeat("#", n), strings.Repeat(".", 20-n), m.pct)
	case m.inputFor != "":
		b.WriteString(m.input.View() + "\n(enter ok, esc cancel)\n")
	default:
		b.WriteString("space keep/drop  a all attachments  d default  f forced  l lang  n name  t title\n" +
			"s save in place  r remux to new file  x extract track  o open  q quit\n")
	}
	if m.status != "" {
		b.WriteString("\n" + m.status + "\n")
	}
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}
