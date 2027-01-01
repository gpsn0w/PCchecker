package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

// diskPicker показва списък с дискове за избор. skipBoot махa флашката с PCchecker.
func diskPicker(title, intro string, skipBoot bool, onPick func(hw.Disk) tea.Cmd) ui.Screen {
	return ui.NewLoadingMenu(title, true, func() ([]ui.Item, string) {
		boot := hw.BootMedium()
		var items []ui.Item
		for _, d := range hw.ReadDisks() {
			d := d
			if skipBoot && d.Path == boot {
				continue
			}
			var parts []string
			for _, p := range d.Children {
				if p.FSType != "" {
					parts = append(parts, fsName(p.FSType)+" "+sys.HumanBytes(p.Size))
				}
			}
			desc := "Дялове: " + strings.Join(parts, ", ")
			if len(parts) == 0 {
				desc = "Няма разпознати дялове."
			}
			if d.Serial != "" {
				desc += "\nСериен номер: " + d.Serial
			}
			items = append(items, ui.Item{Label: d.Title(), Desc: desc, Action: func() tea.Cmd { return onPick(d) }})
		}
		if len(items) == 0 {
			intro += "\n\n" + ui.WarnStyle.Render("Не виждам дискове. Ако има вътрешен диск — провери SATA режима в BIOS (RAID/RST).")
		}
		return items, intro
	})
}

// partPicker показва дялове за избор. filter решава кои да влязат.
func partPicker(title, intro string, filter func(hw.Disk) bool, onPick func(hw.Disk) tea.Cmd) ui.Screen {
	return ui.NewLoadingMenu(title, true, func() ([]ui.Item, string) {
		boot := hw.BootMedium()
		var items []ui.Item
		for _, d := range hw.ReadDisks() {
			if d.Path == boot {
				continue
			}
			for _, p := range d.Children {
				p := p
				if filter != nil && !filter(p) {
					continue
				}
				label := fmt.Sprintf("%-15s %9s  %-9s %s", p.Path, sys.HumanBytes(p.Size), fsName(p.FSType), partDesc(p))
				desc := "На диск: " + d.Title()
				if p.Mountpoint != "" {
					desc += "\nОтворен в: " + p.Mountpoint
				}
				items = append(items, ui.Item{Label: label, Desc: desc, Action: func() tea.Cmd { return onPick(p) }})
			}
		}
		if len(items) == 0 {
			intro += "\n\n" + ui.WarnStyle.Render("Няма подходящи дялове.")
		}
		return items, intro
	})
}

// needTool проверява дали програмата я има; ако не — показва съобщение.
func needTool(name string, then func() tea.Cmd) tea.Cmd {
	if !sys.Has(name) {
		return ui.Result("Липсва програма", false, "Програмата \""+name+"\" я няма в тази система.")
	}
	return then()
}

// run пуска команда и връща (успех, текст) — за ui.Async.
func run(name string, args ...string) (bool, string) {
	out, err := sys.RunQ(name, args...)
	if err != nil {
		return false, strings.TrimSpace(out + "\n" + err.Error())
	}
	return true, strings.TrimSpace(out)
}
