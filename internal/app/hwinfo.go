// Package app съдържа разделите на менюто.
package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

func hwMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Обобщение", Desc: "Всичко важно за компютъра на един екран: модел, процесор, RAM, видео, дискове.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Обобщение", summaryText)) }},
		{Label: "Процесор (на живо)", Desc: "Като CPU-Z: модел, ядра, честоти на всяко ядро, кеш, инструкции, температура и натоварване.",
			Action: func() tea.Cmd { return ui.Push(cpuLive()) }},
		{Label: "RAM памет", Desc: "Всеки слот: размер, вид (DDR4/DDR5), производител, модел, скорост сега и максимална.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("RAM памет", memText)) }},
		{Label: "Дънна платка и BIOS", Desc: "Производител, модел, версия и дата на BIOS-а.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Дънна платка и BIOS", boardText)) }},
		{Label: "Видеокарта", Desc: "Вградена и отделна видеокарта, драйвер.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Видеокарта", gpuText)) }},
		{Label: "Дискове", Desc: "Всички дискове и дялове: вид (SSD/HDD/NVMe), размер, файлова система.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Дискове", disksText)) }},
		{Label: "Температури (на живо)", Desc: "Всички датчици: процесор, видеокарта, дискове.",
			Action: func() tea.Cmd { return ui.Push(ui.NewLive("Температури", time.Second, tempsText)) }},
		{Label: "Батерия", Desc: "Само за лаптопи: колко е износена батерията и колко цикъла има.",
			Action: func() tea.Cmd { return ui.Push(ui.NewLive("Батерия", 2*time.Second, batteryText)) }},
		{Label: "Всички устройства (подробно)", Desc: "Пълен списък с PCI и USB устройствата — за напреднали.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Всички устройства", devicesText)) }},
	}
	return ui.NewMenu("Процесор и хардуер", "Информация за всичко в компютъра. Нищо не се променя.", items)
}

func row(k, v string) string {
	if v == "" {
		v = ui.Dim.Render("—")
	}
	return fmt.Sprintf("  %-22s %s\n", k+":", v)
}

func summaryText(w int) string {
	var b strings.Builder
	board := hw.ReadBoard()
	cpu := hw.ReadCPU()
	mem := hw.ReadMemory()
	b.WriteString(ui.Heading.Render("Компютър") + "\n")
	kind := board.ChassisType
	b.WriteString(row("Модел", board.Name()))
	b.WriteString(row("Вид", kind))
	b.WriteString("\n" + ui.Heading.Render("Процесор") + "\n")
	b.WriteString(row("Модел", cpu.Model))
	b.WriteString(row("Ядра / нишки", fmt.Sprintf("%d / %d", cpu.Cores, cpu.Threads)))
	if cpu.MaxMHz > 0 {
		b.WriteString(row("Макс. честота", fmt.Sprintf("%.2f GHz", float64(cpu.MaxMHz)/1000)))
	}
	b.WriteString("\n" + ui.Heading.Render("RAM") + "\n")
	b.WriteString(row("Общо", sys.HumanBytesBin(mem.TotalKB*1024)+" (вижда системата)"))
	for _, d := range mem.Installed() {
		b.WriteString(row(orStr(d.Locator, "слот"), fmt.Sprintf("%s %s %d MT/s %s", sys.HumanBytesBin(d.SizeMB*1024*1024), d.Type, d.ConfiguredMT, d.Manufacturer)))
	}
	b.WriteString("\n" + ui.Heading.Render("Видео") + "\n")
	gpus := hw.ReadGPUs()
	if len(gpus) == 0 {
		b.WriteString(row("Видеокарта", "не е открита"))
	}
	for _, g := range gpus {
		b.WriteString(row(g.Vendor, g.Name))
	}
	b.WriteString("\n" + ui.Heading.Render("Дискове") + "\n")
	for _, d := range hw.ReadDisks() {
		b.WriteString("  " + d.Title() + "\n")
	}
	b.WriteString("\n" + ui.Heading.Render("BIOS") + "\n")
	b.WriteString(row("Версия", board.BIOSVersion+"  "+board.BIOSDate))
	return b.String()
}

func orStr(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func cpuLive() ui.Screen {
	cpu := hw.ReadCPU()
	prev := hw.ReadCPUStat()
	return ui.NewLive("Процесор", time.Second, func(w int) string {
		cur := hw.ReadCPUStat()
		load := hw.LoadBetween(prev, cur)
		prev = cur
		return cpuText(cpu, load, w)
	})
}

func cpuText(cpu hw.CPU, load float64, w int) string {
	var b strings.Builder
	b.WriteString(ui.Heading.Render("Процесор") + "\n")
	b.WriteString(row("Модел", cpu.Model))
	b.WriteString(row("Производител", cpu.VendorName()))
	b.WriteString(row("Фамилия/модел/степинг", fmt.Sprintf("%d / %d / %d", cpu.Family, cpu.ModelNum, cpu.Stepping)))
	b.WriteString(row("Микрокод", cpu.Microcode))
	sock := ""
	if cpu.Sockets > 1 {
		sock = fmt.Sprintf(" (%d процесора)", cpu.Sockets)
	}
	b.WriteString(row("Ядра / нишки", fmt.Sprintf("%d ядра / %d нишки%s", cpu.Cores, cpu.Threads, sock)))
	if cpu.Threads > cpu.Cores {
		b.WriteString(row("", ui.Dim.Render("Hyper-Threading/SMT е включен (по 2 нишки на ядро)")))
	}
	if cpu.BaseMHz > 0 {
		b.WriteString(row("Базова честота", fmt.Sprintf("%.2f GHz", float64(cpu.BaseMHz)/1000)))
	}
	if cpu.MaxMHz > 0 {
		b.WriteString(row("Макс. (турбо)", fmt.Sprintf("%.2f GHz", float64(cpu.MaxMHz)/1000)))
	}
	if cpu.MinMHz > 0 {
		b.WriteString(row("Мин. (пестене)", fmt.Sprintf("%.2f GHz", float64(cpu.MinMHz)/1000)))
	}
	var caches []string
	for _, c := range cpu.Caches {
		t := ""
		switch c.Type {
		case "Data":
			t = " данни"
		case "Instruction":
			t = " инстр."
		}
		cnt := ""
		if c.Count > 1 {
			cnt = fmt.Sprintf("%d x ", c.Count)
		}
		caches = append(caches, fmt.Sprintf("L%d%s: %s%s", c.Level, t, cnt, c.Size))
	}
	b.WriteString(row("Кеш", strings.Join(caches, ", ")))

	b.WriteString("\n" + ui.Heading.Render("Натоварване и температура") + "\n")
	barW := w - 40
	if barW > 40 {
		barW = 40
	}
	b.WriteString(fmt.Sprintf("  %-22s %s %3.0f%%\n", "Натоварване:", ui.Bar(load, barW), load))
	temps := hw.ReadTemps()
	shown := 0
	for _, t := range temps {
		if !strings.HasPrefix(t.Label, "Процесор") {
			continue
		}
		if shown >= 6 {
			break
		}
		shown++
		b.WriteString(fmt.Sprintf("  %-22s %s\n", t.Label+":", ui.TempStyle(t.C).Render(fmt.Sprintf("%.0f°C", t.C))))
	}
	if shown == 0 {
		b.WriteString(row("Температура", ui.Dim.Render("няма датчик")))
	}

	mhz := hw.ReadCoreMHz()
	if len(mhz) > 0 {
		b.WriteString("\n" + ui.Heading.Render("Честота на всяка нишка (сега)") + "\n")
		max := cpu.MaxMHz
		if max == 0 {
			for _, m := range mhz {
				if m > max {
					max = m
				}
			}
		}
		cols := 2
		if w < 70 {
			cols = 1
		}
		bw := 14
		for i, m := range mhz {
			pct := 0.0
			if max > 0 {
				pct = float64(m) / float64(max) * 100
			}
			b.WriteString(fmt.Sprintf("  #%-3d %5d MHz %s", i, m, ui.Bar(pct, bw)))
			if (i+1)%cols == 0 || i == len(mhz)-1 {
				b.WriteString("\n")
			} else {
				b.WriteString("    ")
			}
		}
	}

	b.WriteString("\n" + ui.Heading.Render("Поддържани инструкции") + "\n")
	for _, f := range cpu.Features() {
		mark := ui.OKStyle.Render("да ")
		if !f.Has {
			mark = ui.Dim.Render("не ")
		}
		b.WriteString(fmt.Sprintf("  %-10s %s %s\n", f.Name, mark, ui.Dim.Render(f.Info)))
	}
	if len(cpu.Bugs) > 0 {
		b.WriteString("\n" + ui.Dim.Render("Известни хардуерни уязвимости (закърпени от Windows/Linux): "+strings.Join(cpu.Bugs, ", ")) + "\n")
	}
	if cpu.Driver != "" {
		b.WriteString(ui.Dim.Render(fmt.Sprintf("Управление на честотата: %s / %s", cpu.Driver, cpu.Governor)) + "\n")
	}
	return b.String()
}

func memText(w int) string {
	mem := hw.ReadMemory()
	var b strings.Builder
	b.WriteString(row("Общо (вижда системата)", sys.HumanBytesBin(mem.TotalKB*1024)))
	if mem.NoDMI {
		b.WriteString("\n" + ui.WarnStyle.Render("Подробностите за модулите не могат да се прочетат (трябва dmidecode и root).") + "\n")
		return b.String()
	}
	inst := mem.Installed()
	b.WriteString(row("Слотове", fmt.Sprintf("%d заети от %d", len(inst), mem.SlotCount)))
	if mem.MaxGB > 0 {
		b.WriteString(row("Макс. за платката", fmt.Sprintf("%d GB (според BIOS)", mem.MaxGB)))
	}
	for _, d := range mem.Slots {
		b.WriteString("\n" + ui.Heading.Render("Слот "+orStr(d.Locator, "?")+"  "+ui.Dim.Render(d.Bank)) + "\n")
		if d.SizeMB == 0 {
			b.WriteString("  " + ui.Dim.Render("празен") + "\n")
			continue
		}
		b.WriteString(row("Размер", sys.HumanBytesBin(d.SizeMB*1024*1024)))
		b.WriteString(row("Вид", strings.TrimSpace(d.Type+" "+d.FormFactor)))
		b.WriteString(row("Производител", d.Manufacturer))
		b.WriteString(row("Модел", d.PartNumber))
		cur := fmt.Sprintf("%d MT/s", d.ConfiguredMT)
		if d.RatedMT > 0 && float64(d.ConfiguredMT) < float64(d.RatedMT)*0.92 {
			cur = ui.WarnStyle.Render(cur) + "  (по-бавно от възможното — виж BIOS съветника)"
		}
		b.WriteString(row("Скорост сега", cur))
		if d.RatedMT > 0 {
			b.WriteString(row("Макс. скорост", fmt.Sprintf("%d MT/s (по %s)", d.RatedMT, d.RatedFrom)))
		}
		b.WriteString(row("Напрежение", d.Voltage))
		if d.Rank != "" {
			b.WriteString(row("Ранк", d.Rank))
		}
	}
	b.WriteString("\n" + ui.Dim.Render("MT/s = милиона трансфера в секунда. DDR4-3200 = 3200 MT/s (понякога се пише 1600 MHz — същото е).") + "\n")
	return b.String()
}

func boardText(w int) string {
	bd := hw.ReadBoard()
	var b strings.Builder
	b.WriteString(ui.Heading.Render("Компютър") + "\n")
	b.WriteString(row("Производител", bd.SysVendor))
	b.WriteString(row("Модел", bd.Product))
	b.WriteString(row("Версия", bd.Version))
	b.WriteString(row("Вид", bd.ChassisType))
	b.WriteString(row("Сериен номер", bd.Serial))
	b.WriteString("\n" + ui.Heading.Render("Дънна платка") + "\n")
	b.WriteString(row("Производител", bd.BoardVendor))
	b.WriteString(row("Модел", bd.BoardName))
	b.WriteString("\n" + ui.Heading.Render("BIOS") + "\n")
	b.WriteString(row("Производител", bd.BIOSVendor))
	b.WriteString(row("Версия", bd.BIOSVersion))
	b.WriteString(row("Дата", bd.BIOSDate))
	mode := "Legacy (стар)"
	if sys.Exists("/sys/firmware/efi") {
		mode = "UEFI"
	}
	b.WriteString(row("Режим", mode))
	return b.String()
}

func gpuText(w int) string {
	gpus := hw.ReadGPUs()
	if len(gpus) == 0 {
		return "Не е открита видеокарта (или няма lspci)."
	}
	var b strings.Builder
	for i, g := range gpus {
		b.WriteString(ui.Heading.Render(fmt.Sprintf("Видеокарта %d", i+1)) + "\n")
		b.WriteString(row("Производител", g.Vendor))
		b.WriteString(row("Модел", g.Name))
		b.WriteString(row("Драйвер (тук)", g.Driver))
		b.WriteString(row("Слот", g.Slot))
		b.WriteString("\n")
	}
	if len(gpus) > 1 {
		b.WriteString(ui.Dim.Render("Има две видеокарти: обикновено вградена (в процесора) и отделна. При лаптопите отделната се включва само в игри.") + "\n")
	}
	return b.String()
}

func disksText(w int) string {
	disks := hw.ReadDisks()
	if len(disks) == 0 {
		return ui.WarnStyle.Render("Не виждам нито един диск.") + "\n\nАко компютърът има диск, провери в BIOS SATA режима (RAID/RST пречи) — виж BIOS съветника."
	}
	boot := hw.BootMedium()
	var b strings.Builder
	for _, d := range disks {
		title := d.Title()
		if d.Path == boot {
			title += ui.Dim.Render("  (това е флашката с PCchecker)")
		}
		b.WriteString(ui.Heading.Render(title) + "\n")
		if d.Serial != "" {
			b.WriteString(ui.Dim.Render("  сериен: "+d.Serial) + "\n")
		}
		if len(d.Children) == 0 {
			b.WriteString("  " + ui.Dim.Render("няма дялове (празен диск)") + "\n")
		}
		for _, p := range d.Children {
			b.WriteString(fmt.Sprintf("  %-16s %10s  %-8s %s\n", p.Path, sys.HumanBytes(p.Size), fsName(p.FSType), partDesc(p)))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func fsName(fs string) string {
	switch fs {
	case "":
		return "—"
	case "BitLocker":
		return "BitLocker"
	}
	return fs
}

// partDesc описва какво вероятно е дялът.
func partDesc(p hw.Disk) string {
	l := strings.ToLower(p.PartLabel + " " + p.Label)
	switch {
	case p.FSType == "vfat" && (strings.Contains(l, "efi") || p.Size < 1100*1000*1000):
		return "дял за зареждане (EFI)"
	case strings.Contains(l, "microsoft reserved"):
		return "резервиран от Windows"
	case strings.Contains(l, "recovery") || strings.Contains(l, "winre"):
		return "възстановяване на Windows"
	case p.FSType == "BitLocker":
		return "криптиран с BitLocker (трябва ключ)"
	case p.FSType == "ntfs":
		return "Windows / данни " + p.Label
	case p.FSType == "swap":
		return "swap (Linux)"
	case strings.HasPrefix(p.FSType, "ext") || p.FSType == "btrfs" || p.FSType == "xfs":
		return "Linux " + p.Label
	case p.FSType == "exfat" || p.FSType == "vfat":
		return "флашка/карта " + p.Label
	case p.FSType == "apfs" || p.FSType == "hfsplus":
		return "Mac"
	}
	return p.Label
}

func tempsText(w int) string {
	ts := hw.ReadTemps()
	if len(ts) == 0 {
		return ui.WarnStyle.Render("Не намирам датчици за температура.") + "\n\nПри някои компютри (особено по-стари или виртуални) няма достъпни датчици."
	}
	var b strings.Builder
	for _, t := range ts {
		v := ui.TempStyle(t.C).Render(fmt.Sprintf("%5.1f°C", t.C))
		extra := ""
		if t.Crit > 0 {
			extra = ui.Dim.Render(fmt.Sprintf("  (критично: %.0f°C)", t.Crit))
		}
		b.WriteString(fmt.Sprintf("  %-28s %s%s\n", t.Label, v, extra))
	}
	b.WriteString("\n" + ui.Dim.Render("Ориентир за процесор: до 60°C спокойно, до 85°C под натоварване е нормално, над 95°C е прегряване.") + "\n")
	fans := readFans()
	if len(fans) > 0 {
		b.WriteString("\n" + ui.Heading.Render("Вентилатори") + "\n")
		for _, f := range fans {
			b.WriteString("  " + f + "\n")
		}
	}
	return b.String()
}

func readFans() []string {
	var out []string
	mons, _ := globSorted("/sys/class/hwmon/hwmon*/fan*_input")
	for _, f := range mons {
		v := sys.ReadInt(f)
		if v < 0 {
			continue
		}
		label := sys.Read(strings.TrimSuffix(f, "_input") + "_label")
		if label == "" {
			label = strings.TrimSuffix(lastPart(f), "_input")
		}
		state := fmt.Sprintf("%d об/мин", v)
		if v == 0 {
			state = ui.Dim.Render("спрян / не е свързан")
		}
		out = append(out, fmt.Sprintf("%-20s %s", label, state))
	}
	return out
}

func batteryText(w int) string {
	bats, _ := globSorted("/sys/class/power_supply/BAT*")
	if len(bats) == 0 {
		return "Няма батерия (настолен компютър)."
	}
	var b strings.Builder
	for _, p := range bats {
		r := func(n string) string { return sys.Read(p + "/" + n) }
		ri := func(n string) int64 { return sys.ReadInt(p + "/" + n) }
		b.WriteString(ui.Heading.Render("Батерия "+lastPart(p)) + "\n")
		b.WriteString(row("Производител", r("manufacturer")))
		b.WriteString(row("Модел", r("model_name")))
		b.WriteString(row("Вид", r("technology")))
		b.WriteString(row("Заряд", r("capacity")+"%"))
		b.WriteString(row("Състояние", batStatus(r("status"))))
		full, design := ri("energy_full"), ri("energy_full_design")
		unit := "Wh"
		if full <= 0 {
			full, design = ri("charge_full"), ri("charge_full_design")
			unit = "Ah"
		}
		if full > 0 && design > 0 {
			pct := float64(full) / float64(design) * 100
			st := ui.OKStyle
			if pct < 50 {
				st = ui.BadStyle
			} else if pct < 75 {
				st = ui.WarnStyle
			}
			b.WriteString(row("Здраве", st.Render(fmt.Sprintf("%.0f%%", pct))+fmt.Sprintf("  (%.1f от %.1f %s когато е нова)", float64(full)/1e6, float64(design)/1e6, unit)))
		}
		if c := ri("cycle_count"); c > 0 {
			b.WriteString(row("Цикли", fmt.Sprint(c)))
		}
		b.WriteString("\n")
	}
	b.WriteString(ui.Dim.Render("Здраве над 80% е добре. Под 50% батерията трябва да се смени.") + "\n")
	return b.String()
}

func batStatus(s string) string {
	switch s {
	case "Charging":
		return "зарежда се"
	case "Discharging":
		return "на батерия"
	case "Full":
		return "пълна"
	case "Not charging":
		return "не се зарежда (на зарядно)"
	}
	return s
}

func devicesText(w int) string {
	var b strings.Builder
	b.WriteString(ui.Heading.Render("PCI устройства") + "\n")
	if out, err := sys.RunQ("lspci"); err == nil {
		b.WriteString(out)
	}
	b.WriteString("\n" + ui.Heading.Render("USB устройства") + "\n")
	if out, err := sys.RunQ("lsusb"); err == nil {
		b.WriteString(out)
	}
	return b.String()
}

func lastPart(p string) string {
	i := strings.LastIndex(p, "/")
	return p[i+1:]
}

func globSorted(pat string) ([]string, error) {
	m, err := filepathGlob(pat)
	sort.Strings(m)
	return m, err
}
