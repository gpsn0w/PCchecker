package ui

import "github.com/charmbracelet/lipgloss"

// Цветовете са от основните 16 — работят на всеки монитор и в текстовия режим на Linux.
var (
	ColOK    = lipgloss.Color("10") // зелено
	ColWarn  = lipgloss.Color("11") // жълто
	ColBad   = lipgloss.Color("9")  // червено
	ColInfo  = lipgloss.Color("14") // синьо-зелено
	ColDim   = lipgloss.Color("8")
	ColTitle = lipgloss.Color("15")

	HeaderStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("6"))
	CrumbStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	FooterStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("7"))

	Bold     = lipgloss.NewStyle().Bold(true)
	Dim      = lipgloss.NewStyle().Foreground(ColDim)
	Heading  = lipgloss.NewStyle().Bold(true).Foreground(ColInfo)
	Selected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("14"))
	Normal   = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	Box      = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(ColDim).Padding(0, 1)

	OKStyle   = lipgloss.NewStyle().Bold(true).Foreground(ColOK)
	WarnStyle = lipgloss.NewStyle().Bold(true).Foreground(ColWarn)
	BadStyle  = lipgloss.NewStyle().Bold(true).Foreground(ColBad)
	InfoStyle = lipgloss.NewStyle().Bold(true).Foreground(ColInfo)
)

// Етикети като светофар. Пишем ги с думи, не само с цвят — по-ясно е.
func TagOK() string   { return OKStyle.Render("[ ДОБРЕ ]") }
func TagWarn() string { return WarnStyle.Render("[ВНИМАНИЕ]") }
func TagBad() string  { return BadStyle.Render("[ПРОБЛЕМ]") }
func TagInfo() string { return InfoStyle.Render("[ ИНФО  ]") }

// Bar рисува лента [#####-----] за проценти.
func Bar(pct float64, width int) string {
	if width < 3 {
		width = 3
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	n := int(pct / 100 * float64(width))
	full := ""
	for i := 0; i < width; i++ {
		if i < n {
			full += "#"
		} else {
			full += "-"
		}
	}
	st := OKStyle
	if pct >= 90 {
		st = BadStyle
	} else if pct >= 70 {
		st = WarnStyle
	}
	return "[" + st.Render(full[:n]) + Dim.Render(full[n:]) + "]"
}

// TempStyle оцветява температура.
func TempStyle(c float64) lipgloss.Style {
	switch {
	case c >= 90:
		return BadStyle
	case c >= 75:
		return WarnStyle
	}
	return OKStyle
}
