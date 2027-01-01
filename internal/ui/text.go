package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Text е екран с превъртащ се текст. Съдържанието се пресмята асинхронно
// и (ако Every > 0) се обновява на всеки Every.
type Text struct {
	title   string
	gen     func(w int) string
	Every   time.Duration
	vp      viewport.Model
	content string
	loading bool
	w, h    int
	ready   bool
	id      int
	Keys    map[string]func() tea.Cmd // допълнителни клавиши, напр. "s": запази
	Extra   string                    // допълнителна помощ
}

var textSeq int

type textMsg struct {
	id  int
	out string
}
type tickMsg struct{ id int }

// NewText прави екран с текст. gen получава ширината и връща текста.
func NewText(title string, gen func(w int) string) *Text {
	textSeq++
	return &Text{title: title, gen: gen, loading: true, id: textSeq}
}

// NewLive прави екран, който се обновява всяка секунда.
func NewLive(title string, every time.Duration, gen func(w int) string) *Text {
	t := NewText(title, gen)
	t.Every = every
	return t
}

// Static прави екран с готов текст.
func Static(title, body string) *Text {
	return NewText(title, func(int) string { return body })
}

func (t *Text) Title() string { return t.title }

func (t *Text) compute() tea.Cmd {
	w := t.w
	if w <= 0 {
		w = 78
	}
	id := t.id
	gen := t.gen
	return func() tea.Msg { return textMsg{id, gen(w)} }
}

func (t *Text) Init() tea.Cmd { return t.compute() }

func (t *Text) Help() string {
	h := "стрелки/PgUp/PgDn: превъртане   Esc: назад"
	if t.Every > 0 {
		h = "обновява се на живо   " + h
	}
	if t.Extra != "" {
		h = t.Extra + "   " + h
	}
	return h
}

func (t *Text) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch m := msg.(type) {
	case textMsg:
		if m.id != t.id {
			return t, nil
		}
		t.loading = false
		t.content = m.out
		t.setContent()
		if t.Every > 0 {
			id := t.id
			return t, tea.Tick(t.Every, func(time.Time) tea.Msg { return tickMsg{id} })
		}
		return t, nil
	case tickMsg:
		if m.id == t.id {
			return t, t.compute()
		}
		return t, nil
	case tea.KeyMsg:
		switch m.String() {
		case "esc", "q", "backspace", "left", "enter":
			t.id = -1 // спира обновяването
			return t, Pop()
		}
		if f, ok := t.Keys[m.String()]; ok {
			return t, f()
		}
		var cmd tea.Cmd
		t.vp, cmd = t.vp.Update(msg)
		return t, cmd
	}
	return t, nil
}

func (t *Text) setContent() {
	if !t.ready {
		return
	}
	off := t.vp.YOffset
	t.vp.SetContent(lipgloss.NewStyle().Width(t.w).Render(t.content))
	t.vp.SetYOffset(off)
}

func (t *Text) View(w, h int) string {
	if !t.ready || w != t.w || h != t.h {
		t.w, t.h = w, h
		t.vp = viewport.New(w, h)
		t.ready = true
		t.setContent()
	}
	if t.loading {
		return InfoStyle.Render("Събирам информация... (до няколко секунди)")
	}
	v := t.vp.View()
	if t.vp.TotalLineCount() > h {
		pct := int(t.vp.ScrollPercent() * 100)
		lines := strings.Split(v, "\n")
		if len(lines) > 0 {
			lines[len(lines)-1] = Dim.Render("--- стрелка надолу за още (" + itoa(pct) + "%) ---")
		}
		v = strings.Join(lines, "\n")
	}
	return v
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
