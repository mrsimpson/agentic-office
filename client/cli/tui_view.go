package cli

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The layout of the session view. On a wide terminal the transcript and the panel (people, needs
// attention, artifacts, artifact log) stand side by side. On a small terminal the view shows only
// the transcript, and tab swaps it for the panel.

const (
	wideMinWidth  = 96
	wideMinHeight = 14
	// shownUtterances is how many utterances the transcript keeps, like the stage.
	shownUtterances = 500
)

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type tuiStyles struct {
	accent, dim, border, good, warn, bad color.Color
	speakers, logo                       []color.Color
	faint, label, key, title             lipgloss.Style
}

func newTUIStyles(dark bool) tuiStyles {
	ld := lipgloss.LightDark(dark)
	c := func(light, darkHex string) color.Color { return ld(lipgloss.Color(light), lipgloss.Color(darkHex)) }
	s := tuiStyles{
		accent: c("#5B3FD6", "#A78BFA"), dim: c("#6C6F85", "#7F849C"), border: c("#BCC0CC", "#45475A"),
		good: c("#16794C", "#3DDC97"), warn: c("#9A5B00", "#F4C356"), bad: c("#C2264B", "#FF5F7E"),
		speakers: []color.Color{c("#0B7285", "#56C8F4"), c("#A6400E", "#FFA657"), c("#16794C", "#7EE787"), c("#A61E86", "#F778BA"),
			c("#5B3FD6", "#A78BFA"), c("#8A6100", "#E3B341"), c("#1F5FBF", "#79C0FF"), c("#B3261E", "#FF7B72")},
	}
	s.logo = lipgloss.Blend1D(9, c("#5B3FD6", "#A78BFA"), c("#0B7285", "#56C8F4"), c("#16794C", "#3DDC97"))
	s.faint = lipgloss.NewStyle().Foreground(s.dim)
	s.label = lipgloss.NewStyle().Foreground(s.accent).Bold(true)
	s.key = lipgloss.NewStyle().Foreground(s.accent).Bold(true)
	s.title = lipgloss.NewStyle().Bold(true)
	return s
}

func (s tuiStyles) fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// clean makes a text of the session safe for one line of the terminal: control characters, which
// could carry escape sequences, become spaces.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return ' '
		}
		return r
	}, s)
}

// fit cuts or pads s to exactly w cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	if n := w - lipgloss.Width(s); n > 0 {
		s += strings.Repeat(" ", n)
	}
	return s
}

// spread puts left and right at the two ends of a line of w cells. left is cut first.
func spread(left, right string, w int) string {
	rw := lipgloss.Width(right)
	if rw >= w {
		return fit(right, w)
	}
	return fit(left, w-rw-1) + " " + right
}

func (m *sessionTUI) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "office · " + clean(m.sid)
	return v
}

func (m *sessionTUI) wide() bool { return m.w >= wideMinWidth && m.h >= wideMinHeight }

func (m *sessionTUI) render() string {
	w, h := m.w, m.h
	if w < 1 || h < 1 {
		return ""
	}
	var rows []string
	bodyH := h - 2
	switch {
	case h < 3:
		// No room for the header and the keys.
		rows, _ = m.transcript(w, h)
	case m.wide():
		pw := min(max(w/3, 32), 46)
		tl, above := m.transcript(w-pw-4, bodyH-2)
		foot := ""
		if above {
			foot = "↑ history · end returns"
		}
		left := m.sty.box("transcript", foot, tl, w-pw, bodyH)
		right := m.sty.box("session", "", m.panelLines(pw-4, bodyH-2), pw, bodyH)
		rows = append(rows, m.header(w))
		rows = append(rows, strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, right), "\n")...)
		rows = append(rows, m.footer(w, false))
	default:
		rows = append(rows, m.header(w))
		var body []string
		above := false
		if m.panel {
			body = m.panelLines(w-2, bodyH)
		} else {
			body, above = m.transcript(w-2, bodyH)
		}
		for _, l := range body {
			rows = append(rows, " "+fit(l, w-2))
		}
		rows = append(rows, m.footer(w, above))
	}
	for i := range rows {
		rows[i] = fit(rows[i], w)
	}
	screen := strings.Join(rows, "\n")
	var over string
	switch {
	case m.help:
		over = m.helpBox()
	case m.dialog != nil:
		over = m.dialogBox()
	}
	if over == "" {
		return screen
	}
	ow, oh := lipgloss.Size(over)
	x, y := max(0, (w-ow)/2), max(0, (h-oh)/2)
	return lipgloss.NewCompositor(lipgloss.NewLayer(screen), lipgloss.NewLayer(over).X(x).Y(y).Z(1)).Render()
}

// box draws a frame of w times h cells with a title in its upper edge and an optional note in
// its lower edge.
func (s tuiStyles) box(title, foot string, lines []string, w, h int) string {
	b := s.fg(s.border)
	iw := w - 4
	top := "╭─ " + title + " "
	top = b.Render("╭─ ") + s.label.Render(title) + b.Render(" "+strings.Repeat("─", max(0, w-lipgloss.Width(top)-1))+"╮")
	bottom := b.Render("╰" + strings.Repeat("─", max(0, w-2)) + "╯")
	if foot != "" && lipgloss.Width(foot)+6 <= w {
		bottom = b.Render("╰"+strings.Repeat("─", w-lipgloss.Width(foot)-5)+" ") + s.fg(s.warn).Render(foot) + b.Render(" ─╯")
	}
	out := []string{top}
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, b.Render("│")+" "+fit(l, iw)+" "+b.Render("│"))
	}
	return strings.Join(append(out, bottom), "\n")
}

func (m *sessionTUI) header(w int) string {
	s := m.sty
	var logo strings.Builder
	for i, r := range []rune("▞▚ office") {
		logo.WriteString(lipgloss.NewStyle().Bold(true).Foreground(s.logo[i%len(s.logo)]).Render(string(r)))
	}
	me := m.st.self()
	var mic string
	tag := func(text string, bg color.Color, fg string) string {
		return lipgloss.NewStyle().Bold(true).Background(bg).Foreground(lipgloss.Color(fg)).Render(" " + text + " ")
	}
	switch {
	case me.paused:
		mic = tag("MUTED", s.warn, "#000000")
	case m.ears && m.noSignal:
		mic = tag("NO SIGNAL", s.warn, "#000000")
	case m.ears:
		mic = tag("ON AIR", s.bad, "#FFFFFF")
	default:
		mic = tag("NO MIC", s.border, "#000000")
	}
	dot := "●"
	if m.frame/3%2 == 1 {
		dot = "○"
	}
	live := s.fg(s.bad).Bold(true).Render(dot + " LIVE")
	if m.stopped {
		live = s.fg(s.warn).Bold(true).Render("◌ LOG STOPPED")
	}
	clock := "--:--:--"
	if !m.st.started.IsZero() {
		d := max(0, m.now.Sub(m.st.started))
		clock = fmt.Sprintf("%02d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
	}
	people := s.faint.Render(fmt.Sprintf("◉ %d", m.st.present()))
	if n := len(m.st.attention()); n > 0 {
		// What needs attention shows also while the panel is hidden.
		mic = s.fg(s.warn).Bold(true).Render(fmt.Sprintf("! %d", n)) + "  " + mic
	}
	sid := s.title.Render(clean(m.sid))
	left := " " + logo.String() + s.faint.Render(" ▸ ") + sid
	// Drop the least important parts until the line fits.
	for _, right := range []string{
		people + "  " + live + " " + s.faint.Render(clock) + "  " + mic + " ",
		live + " " + s.faint.Render(clock) + "  " + mic + " ",
		live + "  " + mic + " ",
		mic + " ",
	} {
		if lipgloss.Width(left)+lipgloss.Width(right)+1 <= w {
			return spread(left, right, w)
		}
	}
	return spread(" "+sid, mic, w)
}

func (m *sessionTUI) footer(w int, above bool) string {
	s := m.sty
	if m.banner != "" {
		c, mark := s.good, "✓ "
		if m.bannerBad {
			c, mark = s.bad, "✗ "
		}
		return " " + s.fg(c).Bold(true).Render(mark) + s.fg(c).Render(clean(m.banner))
	}
	hint := func(k, label string) string { return s.key.Render(k) + " " + s.faint.Render(label) }
	mute := "mute"
	if m.st.self().paused {
		mute = "unmute"
	}
	full := []string{hint("m", mute), hint("o", "off record"), hint("j", "join cmd"), hint("g", "invite")}
	if len(m.st.waiting) > 0 {
		full = append(full, lipgloss.NewStyle().Bold(true).Foreground(s.warn).Render("a admit"))
	}
	full = append(full, hint("p", "portal"))
	short := []string{hint("m", mute)}
	if len(m.st.waiting) > 0 {
		short = append(short, full[len(full)-2])
	}
	if !m.wide() {
		panel := "panel"
		if m.panel {
			panel = "chat"
		}
		full, short = append(full, hint("tab", panel)), append(short, hint("tab", panel))
	}
	full = append(full, hint("l", "leave"), hint("q", "quit"), hint("?", "keys"))
	short = append(short, hint("q", "quit"), hint("?", "keys"))
	right := ""
	if above {
		right = s.fg(s.warn).Render("↑ history") + " "
	}
	for _, hs := range [][]string{full, short, {hint("?", "keys")}} {
		left := " " + strings.Join(hs, "  ")
		if lipgloss.Width(left)+lipgloss.Width(right)+1 <= w {
			return spread(left, right, w)
		}
	}
	return " " + s.key.Render("?")
}

func (m *sessionTUI) speaker(p *partState) lipgloss.Style {
	for i, q := range m.st.parts {
		if q == p {
			return lipgloss.NewStyle().Foreground(m.sty.speakers[i%len(m.sty.speakers)])
		}
	}
	return lipgloss.NewStyle()
}

// transcript returns h lines of the transcript for a width of w cells, and whether newer lines
// are below them: the member scrolled up.
func (m *sessionTUI) transcript(w, h int) ([]string, bool) {
	if w < 1 || h < 1 {
		return nil, false
	}
	if m.linesRev != m.st.rev || m.linesW != w {
		before := len(m.lines)
		m.lines, m.linesRev, m.linesW = m.layout(w), m.st.rev, w
		if m.scroll > 0 {
			// The member reads older lines: keep them in place while new ones arrive.
			m.scroll += len(m.lines) - before
		}
	}
	m.scroll = max(0, min(m.scroll, len(m.lines)-h))
	end := len(m.lines) - m.scroll
	out := append([]string(nil), m.lines[max(0, end-h):end]...)
	for len(out) < h {
		out = append(out, "")
	}
	return out, m.scroll > 0
}

// layout lays out the transcript as a chat: the name of the speaker, then the sentences with a
// bar in the colour of the speaker.
func (m *sessionTUI) layout(w int) []string {
	s := m.sty
	st := m.st
	if len(st.utts) == 0 && len(st.pending) == 0 {
		return []string{"", s.faint.Render("Nobody has said anything yet."), "",
			s.faint.Render("Speak with --mic, or write in another terminal:"), s.faint.Render(`office say "hello"`)}
	}
	var out []string
	var last *partState
	head := func(p *partState, at time.Time) {
		if last == p {
			return
		}
		if last != nil {
			out = append(out, "")
		}
		last = p
		name := m.speaker(p).Bold(true).Render(clean(p.name))
		switch {
		case p.agent:
			name += s.faint.Render(" ◆ agent")
		case p.guest:
			name += s.faint.Render(" guest")
		}
		if !at.IsZero() {
			name += s.faint.Render("  " + at.Local().Format("15:04"))
		}
		out = append(out, name)
	}
	say := func(p *partState, text string, style lipgloss.Style) {
		bar := m.speaker(p).Render("▎")
		for _, l := range strings.Split(ansi.Wrap(clean(text), max(1, w-2), ""), "\n") {
			out = append(out, bar+" "+style.Render(l))
		}
	}
	for _, u := range st.utts[max(0, len(st.utts)-shownUtterances):] {
		head(u.who, u.at)
		switch {
		case u.offTheRecord:
			say(u.who, "░░ off the record ░░", s.faint)
		case u.corrected:
			say(u.who, u.text+"  ✎ "+u.correctedBy.name, lipgloss.NewStyle())
		default:
			say(u.who, u.text, lipgloss.NewStyle())
		}
	}
	for _, p := range st.pending {
		head(st.self(), time.Time{})
		mark := " …"
		if p.final {
			mark = " ↑"
		}
		say(st.self(), p.text+mark, s.faint.Italic(true))
	}
	return out
}

// panelLines returns the panel: people, what needs attention, artifacts and the artifact log.
func (m *sessionTUI) panelLines(w, h int) []string {
	if w < 1 || h < 1 {
		return nil
	}
	s := m.sty
	st := m.st
	var out []string
	section := func(title string) {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, s.label.Render(strings.ToUpper(title)))
	}
	section(fmt.Sprintf("people %d", st.present()))
	// The member first, then those who are in the session, then those who left.
	out = append(out, m.person(st.self(), w))
	for _, gone := range []bool{false, true} {
		for _, p := range st.parts {
			if p.left == gone && p.id != st.me {
				out = append(out, m.person(p, w))
			}
		}
	}
	if att := st.attention(); len(att) > 0 || (m.ears && m.noSignal) {
		section("needs attention")
		for _, a := range att {
			out = append(out, s.fg(s.warn).Render("! "+clean(a)))
		}
		if m.ears && m.noSignal {
			out = append(out, s.fg(s.warn).Render("! the microphone is silent"))
		}
	}
	section("artifacts")
	for _, a := range append([]string{minutesArtifact}, st.arts...) {
		focused := a == st.focus || (a == minutesArtifact && st.focus == "")
		if focused {
			out = append(out, s.fg(s.accent).Bold(true).Render("▸ "+clean(artifactLabel(a))))
		} else {
			out = append(out, "  "+clean(artifactLabel(a)))
		}
	}
	if m.ears && m.earsNote != "" {
		section("ears")
		out = append(out, s.faint.Render(clean(m.earsNote)))
	}
	if len(st.artLog) > 0 && len(out)+3 <= h {
		section("artifact log")
		// The newest first, as many as fit.
		for i := len(st.artLog) - 1; i >= 0 && len(out) < h; i-- {
			e := st.artLog[i]
			out = append(out, s.faint.Render(e.at.Local().Format("15:04")+" ")+m.speaker(e.who).Render(clean(e.who.name))+
				s.faint.Render(" "+e.verb+" ")+clean(artifactLabel(e.path)))
		}
	}
	for i := range out {
		out[i] = fit(out[i], w)
	}
	if len(out) > h {
		out = out[:h]
		out[h-1] = fit(s.faint.Render("…"), w)
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out
}

// person is the line of one participant: a sign, the name and what the participant does.
func (m *sessionTUI) person(p *partState, w int) string {
	s := m.sty
	sign, status := s.faint.Render("○"), s.faint.Render("no mic")
	a := p.activity
	switch {
	case p.left:
		sign, status = s.faint.Render("·"), s.faint.Render("left")
	case p.imported:
		sign, status = s.faint.Render("·"), s.faint.Render("imported")
	case p.agent && a != nil && a.Working:
		what := "working"
		if a.Tool != "" {
			what = clean(a.Tool)
		}
		sign, status = s.fg(s.accent).Render("◆"), s.fg(s.accent).Render(spinner[m.frame%len(spinner)]+" "+what)
	case p.agent && a != nil && a.UnspokenReply:
		sign, status = s.fg(s.warn).Render("◆"), s.fg(s.warn).Render("unspoken reply")
	case p.agent:
		sign, status = s.fg(s.accent).Render("◆"), s.faint.Render("agent")
	case p.paused:
		sign, status = s.fg(s.warn).Render("◌"), s.fg(s.warn).Render("muted")
	case p.captured:
		sign, status = s.fg(s.good).Render("◉"), s.fg(s.good).Render("on air")
	}
	name := m.speaker(p).Render(clean(p.name))
	if p.left {
		name = s.faint.Render(clean(p.name))
	}
	switch {
	case p.id == m.st.me:
		name += s.faint.Render(" (you)")
	case p.guest:
		name += s.faint.Render(" guest")
	}
	if p.hand > 0 {
		status = s.fg(s.warn).Bold(true).Render(fmt.Sprintf("⚑%d ", p.hand)) + status
	}
	return spread(sign+" "+name, status, w)
}

// overlay draws a dialog: a title, lines of text and the keys that answer it.
func (m *sessionTUI) overlay(title string, edge color.Color, body []string, keys string) string {
	w := min(m.w-2, 58)
	if w < 12 {
		return ""
	}
	var lines []string
	lines = append(lines, m.sty.title.Render(title), "")
	for _, b := range body {
		lines = append(lines, strings.Split(ansi.Wrap(b, w-6, ""), "\n")...)
	}
	if keys != "" {
		lines = append(lines, "", keys)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(edge).Padding(1, 2).Width(w).Render(strings.Join(lines, "\n"))
}

func (m *sessionTUI) dialogBox() string {
	s := m.sty
	k := func(key, label string) string { return s.key.Render(key) + " " + label }
	switch d := m.dialog; d.kind {
	case dialogQuit:
		body := []string{"You stay in the session: the others still see you."}
		if m.ears {
			body = append(body, "Your microphone stops with this view.")
		}
		body = append(body, "To leave the session, press n and then l.")
		return m.overlay("Quit the view?", s.warn, body, k("y", "quit")+"    "+k("n", "stay"))
	case dialogLeave:
		return m.overlay("Leave the session?", s.bad, []string{"You leave " + clean(m.sid) + ".",
			"If you are the last human member, the session ends for everyone."}, k("y", "leave")+"    "+k("n", "stay"))
	case dialogAdmit:
		name := clean(d.guest.name)
		return m.overlay("Let "+name+" in?", s.accent, []string{name + " waits to join as a guest."},
			k("y", "admit")+"    "+k("r", "send away")+"    "+k("n", "later"))
	}
	return ""
}

func (m *sessionTUI) helpBox() string {
	s := m.sty
	row := func(key, label string) string { return fit(s.key.Render(key), 9) + label }
	return m.overlay("Keys", s.accent, []string{
		row("m", "mute or unmute yourself"),
		row("o", "mark your last sentence off the record"),
		row("j", "copy the join command for this session"),
		row("g", "copy an invitation link for one guest"),
		row("a", "admit a guest who waits"),
		row("p", "open the portal in the browser"),
		row("tab", "show the panel or the chat (small terminal)"),
		row("↑ ↓", "scroll; page up, page down, home, end"),
		row("l", "leave the session"),
		row("q", "quit this view and stay in the session"),
	}, s.faint.Render("any key closes"))
}
