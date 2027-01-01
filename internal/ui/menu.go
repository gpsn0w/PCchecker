package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Item е ред от меню.
type Item struct {
	Label  string
	Desc   string         // кратко обяснение, показва се под менюто
	Action func() tea.Cmd // какво да стане при Enter
	Value  any            // за списъци за избор
}

// Menu е списък за избор.
type Menu struct {
	title   string
	intro   string
	items   []Item
	cursor  int
	offset  int
	loader  func() ([]Item, string) // ако е зададен: зарежда редовете асинхронно (items, intro)
	loading bool
	reload  bool // зареди отново, когато се върнем
}

type menuLoadedMsg struct {
	m     *Menu
	items []Item
	intro string
}

// NewMenu прави меню с фиксирани редове.
func NewMenu(title, intro string, items []Item) *Menu {
	return &Menu{title: title, intro: intro, items: items}
}

// NewLoadingMenu прави меню, чиито редове се зареждат (напр. списък с дискове).
// reload=true: зарежда пак всеки път, когато се върнеш към него.
func NewLoadingMenu(title string, reload bool, loader func() ([]Item, string)) *Menu {
	return &Menu{title: title, loader: loader, loading: true, reload: reload}
}

func (m *Menu) Title() string { return m.title }

func (m *Menu) load() tea.Cmd {
	if m.loader == nil {
		return nil
	}
	m.loading = true
	return func() tea.Msg {
		it, intro := m.loader()
		return menuLoadedMsg{m, it, intro}
	}
}

func (m *Menu) Init() tea.Cmd { return m.load() }

// OnReturn презарежда, ако е нужно.
func (m *Menu) OnReturn() tea.Cmd {
	if m.reload {
		return m.load()
	}
	return nil
}

func (m *Menu) Help() string {
	return "стрелки: избор   Enter: отвори   1-9: бърз избор"
}

func (m *Menu) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch k := msg.(type) {
	case menuLoadedMsg:
		if k.m == m {
			m.items, m.intro, m.loading = k.items, k.intro, false
			if m.cursor >= len(m.items) {
				m.cursor = 0
			}
		}
	case tea.KeyMsg:
		switch k.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			} else {
				m.cursor = len(m.items) - 1
			}
		case "down", "j", "tab":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			} else {
				m.cursor = 0
			}
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = len(m.items) - 1
		case "esc", "backspace", "left":
			return m, Pop()
		case "enter", "right", " ":
			return m, m.run()
		default:
			s := k.String()
			if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
				i := int(s[0] - '1')
				if i < len(m.items) {
					m.cursor = i
					return m, m.run()
				}
			}
			if s == "0" && len(m.items) >= 10 {
				m.cursor = 9
				return m, m.run()
			}
		}
	}
	return m, nil
}

func (m *Menu) run() tea.Cmd {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return nil
	}
	it := m.items[m.cursor]
	if it.Action == nil {
		return nil
	}
	return it.Action()
}

func (m *Menu) View(w, h int) string {
	var b strings.Builder
	if m.intro != "" {
		b.WriteString(lipgloss.NewStyle().Width(w).Render(m.intro))
		b.WriteString("\n\n")
	}
	if m.loading {
		b.WriteString(InfoStyle.Render("Зареждам... (до няколко секунди)"))
		return b.String()
	}
	if len(m.items) == 0 {
		b.WriteString(WarnStyle.Render("Няма какво да се покаже тук."))
		return b.String()
	}
	used := lipgloss.Height(b.String())
	// място за описанието долу
	desc := ""
	if d := m.items[m.cursor].Desc; d != "" {
		desc = Box.Width(w - 4).Render(d)
	}
	avail := h - used - lipgloss.Height(desc) - 1
	if avail < 3 {
		avail = 3
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+avail {
		m.offset = m.cursor - avail + 1
	}
	end := m.offset + avail
	if end > len(m.items) {
		end = len(m.items)
	}
	for i := m.offset; i < end; i++ {
		num := "  "
		if i < 9 {
			num = fmt.Sprintf("%d.", i+1)
		} else if i == 9 {
			num = "0."
		}
		line := fmt.Sprintf(" %s %s ", num, m.items[i].Label)
		if i == m.cursor {
			b.WriteString(Selected.Render(">" + line))
		} else {
			b.WriteString(Normal.Render(" " + line))
		}
		b.WriteString("\n")
	}
	if end < len(m.items) {
		b.WriteString(Dim.Render(fmt.Sprintf("   ... още %d надолу", len(m.items)-end)) + "\n")
	}
	if desc != "" {
		b.WriteString("\n" + desc)
	}
	return b.String()
}

// Items дава достъп до редовете (за тестове).
func (m *Menu) Items() []Item { return m.items }
