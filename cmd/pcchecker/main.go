// PCchecker — bootable инструмент за компютри на български.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/app"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

var version = "dev"

func main() {
	report := flag.Bool("report", false, "отпечатай пълния доклад и излез")
	ver := flag.Bool("version", false, "покажи версията")
	flag.Parse()
	app.Version = version

	if *ver {
		fmt.Println("PCchecker", version)
		return
	}
	if *report {
		fmt.Print(app.PlainReport())
		return
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Внимание: без root част от информацията липсва (RAM модули, SMART, дискове).")
	}
	a := ui.New(app.MainMenu(), app.Header())
	p := tea.NewProgram(a, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Грешка:", err)
		os.Exit(1)
	}
}
