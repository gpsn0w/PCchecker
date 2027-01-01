package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Confirm е въпрос преди опасно действие: трябва да се напише "da".
type Confirm struct {
	title  string
	msg    string
	danger bool
	in     textinput.Model
	onYes  func() tea.Cmd
	wrong  bool
}

// NewConfirm прави въпрос. danger=true оцветява в червено.
func NewConfirm(title, msg string, danger bool, onYes func() tea.Cmd) *Confirm {
	in := textinput.New()
	in.Placeholder = "da"
	in.CharLimit = 8
	in.Focus()
	return &Confirm{title: title, msg: msg, danger: danger, in: in, onYes: onYes}
}

func (c *Confirm) Title() string { return c.title }
func (c *Confirm) Init() tea.Cmd { return textinput.Blink }
func (c *Confirm) Help() string {
	return "напиши da и Enter за ДА   Esc: откажи"
}

func (c *Confirm) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc":
			return c, Pop()
		case "enter":
			v := strings.ToLower(strings.TrimSpace(c.in.Value()))
			if v == "da" || v == "да" || v == "yes" || v == "y" || v == "д" {
				return c, tea.Sequence(Pop(), c.onYes())
			}
			c.wrong = true
			c.in.SetValue("")
			return c, nil
		}
	}
	var cmd tea.Cmd
	c.in, cmd = c.in.Update(msg)
	return c, cmd
}

func (c *Confirm) View(w, h int) string {
	st := WarnStyle
	head := "ВНИМАНИЕ"
	if c.danger {
		st = BadStyle
		head = "ОПАСНО — ПРОЧЕТИ ВНИМАТЕЛНО"
	}
	var b strings.Builder
	b.WriteString(st.Render(head) + "\n\n")
	b.WriteString(lipgloss.NewStyle().Width(w).Render(c.msg) + "\n\n")
	b.WriteString(Bold.Render("Сигурен ли си? Напиши ") + OKStyle.Render("da") + Bold.Render(" и натисни Enter. За отказ — Esc.") + "\n\n")
	b.WriteString("  > " + c.in.View() + "\n")
	if c.wrong {
		b.WriteString("\n" + WarnStyle.Render("Не е \"da\" — нищо не направих. Напиши da или натисни Esc."))
	}
	return b.String()
}

// Input пита за текст (напр. ключ за BitLocker или адрес).
type Input struct {
	title    string
	msg      string
	in       textinput.Model
	onSubmit func(string) tea.Cmd
	err      string
	validate func(string) string // връща грешка или ""
}

// NewInput прави поле за въвеждане.
func NewInput(title, msg, placeholder string, secret bool, onSubmit func(string) tea.Cmd) *Input {
	in := textinput.New()
	in.Placeholder = placeholder
	in.CharLimit = 200
	in.Width = 60
	if secret {
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = '*'
	}
	in.Focus()
	return &Input{title: title, msg: msg, in: in, onSubmit: onSubmit}
}

// WithValidate добавя проверка на въведеното.
func (i *Input) WithValidate(f func(string) string) *Input { i.validate = f; return i }

// WithValue попълва начална стойност.
func (i *Input) WithValue(v string) *Input { i.in.SetValue(v); return i }

func (i *Input) Title() string { return i.title }
func (i *Input) Init() tea.Cmd { return textinput.Blink }
func (i *Input) Help() string  { return "пиши и натисни Enter   Esc: откажи" }

func (i *Input) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc":
			return i, Pop()
		case "enter":
			v := strings.TrimSpace(i.in.Value())
			if i.validate != nil {
				if e := i.validate(v); e != "" {
					i.err = e
					return i, nil
				}
			}
			return i, tea.Sequence(Pop(), i.onSubmit(v))
		}
	}
	var cmd tea.Cmd
	i.in, cmd = i.in.Update(msg)
	return i, cmd
}

func (i *Input) View(w, h int) string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Width(w).Render(i.msg) + "\n\n")
	b.WriteString("  > " + i.in.View() + "\n")
	if i.err != "" {
		b.WriteString("\n" + WarnStyle.Render(i.err))
	}
	b.WriteString("\n\n" + Dim.Render("Клавиатурата е на латиница (английска подредба)."))
	return b.String()
}

// Result показва резултата от действие (успех/грешка) като текстов екран.
func Result(title string, ok bool, msg string) tea.Cmd {
	head := TagOK() + " Готово"
	if !ok {
		head = TagBad() + " Не стана"
	}
	return Push(Static(title, head+"\n\n"+msg))
}

// Async пуска дълга Go функция и после показва резултата ѝ.
func Async(title string, f func() (bool, string)) tea.Cmd {
	return Push(NewText(title, func(int) string {
		ok, msg := f()
		head := TagOK() + " Готово"
		if !ok {
			head = TagBad() + " Не стана"
		}
		return head + "\n\n" + msg
	}))
}
