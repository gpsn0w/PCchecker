// Package ui е текстовият интерфейс: стек от екрани, менюта, прозорци с текст, въпроси.
package ui

import (
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Screen е един екран от стека.
type Screen interface {
	Title() string
	Init() tea.Cmd
	Update(msg tea.Msg) (Screen, tea.Cmd)
	View(w, h int) string
	Help() string
}

type pushMsg struct{ s Screen }
type popMsg struct{ n int }
type replaceMsg struct{ s Screen }
type quitAskMsg struct{}

// Push отваря нов екран отгоре.
func Push(s Screen) tea.Cmd { return func() tea.Msg { return pushMsg{s} } }

// Pop затваря текущия екран.
func Pop() tea.Cmd { return func() tea.Msg { return popMsg{1} } }

// PopN затваря n екрана.
func PopN(n int) tea.Cmd { return func() tea.Msg { return popMsg{n} } }

// Replace сменя текущия екран с нов.
func Replace(s Screen) tea.Cmd { return func() tea.Msg { return replaceMsg{s} } }

// App е главният модел.
type App struct {
	stack  []Screen
	w, h   int
	header string
	OnQuit func() tea.Cmd // какво да стане при "Изход" от главното меню
}

// New прави приложение с главно меню.
func New(root Screen, header string) *App {
	return &App{stack: []Screen{root}, header: header, w: 80, h: 24}
}

func (a *App) top() Screen { return a.stack[len(a.stack)-1] }

// Init стартира главния екран.
func (a *App) Init() tea.Cmd { return a.top().Init() }

// Update обработва съобщенията.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = m.Width, m.Height
	case tea.KeyMsg:
		if m.String() == "ctrl+c" {
			if len(a.stack) > 1 {
				for len(a.stack) > 1 {
					closeScreen(a.top())
					a.stack = a.stack[:len(a.stack)-1]
				}
				return a, refreshCmd(a.top())
			}
			return a, nil
		}
		if m.String() == "ctrl+q" {
			return a, tea.Quit
		}
	case pushMsg:
		a.stack = append(a.stack, m.s)
		return a, m.s.Init()
	case popMsg:
		n := m.n
		for n > 0 && len(a.stack) > 1 {
			closeScreen(a.top())
			a.stack = a.stack[:len(a.stack)-1]
			n--
		}
		return a, refreshCmd(a.top())
	case replaceMsg:
		a.stack[len(a.stack)-1] = m.s
		return a, m.s.Init()
	}
	s, cmd := a.top().Update(msg)
	a.stack[len(a.stack)-1] = s
	return a, cmd
}

// Closer е екран, който трябва да спре нещо, когато го затворим (напр. тест).
type Closer interface{ Close() }

func closeScreen(s Screen) {
	if c, ok := s.(Closer); ok {
		c.Close()
	}
}

// Refresher е екран, който иска да се обнови, когато се върнем към него.
type Refresher interface{ OnReturn() tea.Cmd }

func refreshCmd(s Screen) tea.Cmd {
	if r, ok := s.(Refresher); ok {
		return r.OnReturn()
	}
	return nil
}

// View рисува заглавие, текущия екран и помощ долу.
func (a *App) View() string {
	s := a.top()
	var crumbs []string
	for _, x := range a.stack {
		crumbs = append(crumbs, x.Title())
	}
	head := HeaderStyle.Width(a.w).Render(" " + a.header)
	path := CrumbStyle.Width(a.w).Render(" " + strings.Join(crumbs, " > "))
	help := s.Help()
	if len(a.stack) > 1 && !strings.Contains(help, "Esc") {
		help += "   Esc назад"
	}
	foot := FooterStyle.Width(a.w).Render(" " + help)
	bodyH := a.h - lipgloss.Height(head) - lipgloss.Height(path) - lipgloss.Height(foot) - 1
	if bodyH < 3 {
		bodyH = 3
	}
	body := s.View(a.w-2, bodyH)
	body = lipgloss.NewStyle().Height(bodyH).MaxHeight(bodyH).PaddingLeft(1).Render(body)
	return head + "\n" + path + "\n" + body + "\n" + foot
}

// ExecDoneMsg идва след като външна програма приключи.
type ExecDoneMsg struct{ Err error }

// Exec пуска външна програма на целия екран (менюто се скрива) и чака Enter след нея.
// title се показва отгоре, преди програмата да тръгне.
func Exec(title string, name string, args ...string) tea.Cmd {
	return ExecShell(title, shellQuote(append([]string{name}, args...)))
}

// ExecShell е като Exec, но приема цял shell ред.
func ExecShell(title, line string) tea.Cmd {
	script := "clear; printf '\\033[1;36m== %s ==\\033[0m\\n\\n' " + shellQuote([]string{title}) + "; " + line +
		"; rc=$?; echo; if [ $rc -ne 0 ]; then printf '\\033[1;33m(програмата завърши с код %s)\\033[0m\\n' $rc; fi; " +
		"printf '\\033[1;32mНатисни Enter, за да се върнеш в менюто...\\033[0m'; read _"
	c := exec.Command("/bin/bash", "-c", script)
	return tea.ExecProcess(c, func(err error) tea.Msg { return ExecDoneMsg{err} })
}

// ExecRaw пуска интерактивна програма без пауза след нея (напр. mc, nmtui, bash).
func ExecRaw(name string, args ...string) tea.Cmd {
	c := exec.Command(name, args...)
	return tea.ExecProcess(c, func(err error) tea.Msg { return ExecDoneMsg{err} })
}

func shellQuote(a []string) string {
	var out []string
	for _, s := range a {
		out = append(out, "'"+strings.ReplaceAll(s, "'", `'\''`)+"'")
	}
	return strings.Join(out, " ")
}

// Q е shellQuote за един аргумент (за външни пакети).
func Q(s string) string { return shellQuote([]string{s}) }
