package app

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

func diagMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Здраве на дисковете (SMART)", Desc: "Пита всеки диск как е: повредени сектори, износване на SSD, температура, часове работа. Безопасно, само чете.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Здраве на дисковете", healthText)) }},
		{Label: "Тест на процесора (натоварване)", Desc: "Натоварва процесора на 100% и следи температурата и честотата. Показва дали прегрява или сваля скоростта. Спира с Esc.",
			Action: func() tea.Cmd { return needTool("stress-ng", func() tea.Cmd { return ui.Push(newStress()) }) }},
		{Label: "Бърз тест на RAM (без рестарт)", Desc: "Проверява свободната памет за грешки (10–30 минути). За пълен тест ползвай Memtest86+ отдолу.",
			Action: func() tea.Cmd { return needTool("memtester", quickRAMTest) }},
		{Label: "Пълен тест на RAM (Memtest86+)", Desc: "Най-сигурният тест на паметта. Компютърът се рестартира и тръгва Memtest86+ от флашката.",
			Action: func() tea.Cmd { return ui.Push(ui.Static("Memtest86+", memtestText)) }},
		{Label: "Скорост на диск (четене)", Desc: "Мери колко бързо се чете от диска. Нищо не записва.",
			Action: func() tea.Cmd {
				return ui.Push(diskPicker("Скорост на диск", "Избери диск за тест на скоростта (само четене):", false, diskSpeed))
			}},
		{Label: "Проверка за повредени сектори", Desc: "Прочита целия диск сектор по сектор (само четене, безопасно). Отнема от 30 минути до няколко часа.",
			Action: func() tea.Cmd {
				return ui.Push(diskPicker("Повредени сектори", "Избери диск за проверка (само четене — нищо не се трие):", true, badblocksScan))
			}},
		{Label: "Вграден тест на диска (SMART тест)", Desc: "Казва на диска сам да се провери (около 2 минути). После виж резултата в \"Здраве на дисковете\".",
			Action: func() tea.Cmd {
				return ui.Push(diskPicker("SMART тест", "Избери диск:", true, smartShortTest))
			}},
		{Label: "Хардуерни грешки в системния дневник", Desc: "Търси съобщения за грешки при четене от диск, RAM (MCE), USB и др. от това включване.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Хардуерни грешки", hwErrorsText)) }},
	}
	return ui.NewMenu("Диагностика", "Тестове на хардуера. Нищо от тук не трие данни.", items)
}

func healthText(w int) string {
	disks := hw.ReadDisks()
	if len(disks) == 0 {
		return ui.WarnStyle.Render("Не виждам дискове.")
	}
	if !sys.Has("smartctl") {
		return ui.WarnStyle.Render("Липсва smartctl.")
	}
	boot := hw.BootMedium()
	var b strings.Builder
	for _, d := range disks {
		if d.Path == boot {
			continue
		}
		h := hw.ReadHealth(d.Path)
		b.WriteString(ui.Heading.Render(d.Title()) + "\n")
		switch h.Level {
		case 0:
			b.WriteString("  " + ui.TagOK() + " Дискът е здрав.\n")
		case 1:
			b.WriteString("  " + ui.TagWarn() + " Има признаци за износване.\n")
		case 2:
			b.WriteString("  " + ui.TagBad() + " " + ui.BadStyle.Render("Дискът е в лошо състояние — копирай важните данни!") + "\n")
		default:
			b.WriteString("  " + ui.TagInfo() + " Не може да се провери: " + h.Err + "\n")
		}
		for _, p := range h.Problems {
			b.WriteString("    - " + p + "\n")
		}
		for _, n := range h.Notes {
			b.WriteString("    " + ui.Dim.Render(n) + "\n")
		}
		if h.TempC > 0 {
			b.WriteString("    " + ui.Dim.Render(fmt.Sprintf("Температура: %d°C", h.TempC)) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(ui.Dim.Render("Ако е в лошо състояние: ползвай \"Спасяване на данни\" > \"Копирай целия диск (ddrescue)\" — чете внимателно, без да го натоварва.") + "\n")
	return b.String()
}

// --- Тест на процесора ---

type stressScreen struct {
	*ui.Text
	cmd     *exec.Cmd
	start   time.Time
	maxT    float64
	minMHz  int
	maxMHz  int
	samples int
	hot     int
}

func newStress() ui.Screen {
	s := &stressScreen{start: time.Now()}
	cpu := hw.ReadCPU()
	prev := hw.ReadCPUStat()
	dur := 5 * time.Minute
	s.Text = ui.NewLive("Тест на процесора", time.Second, func(w int) string {
		cur := hw.ReadCPUStat()
		load := hw.LoadBetween(prev, cur)
		prev = cur
		temps := hw.ReadTemps()
		t := hw.CPUTempMax(temps)
		mhz := hw.ReadCoreMHz()
		avg := 0
		for _, m := range mhz {
			avg += m
		}
		if len(mhz) > 0 {
			avg /= len(mhz)
		}
		el := time.Since(s.start)
		if el > 5*time.Second { // първите секунди не се броят
			s.samples++
			if t > s.maxT {
				s.maxT = t
			}
			if s.minMHz == 0 || avg < s.minMHz {
				s.minMHz = avg
			}
			if avg > s.maxMHz {
				s.maxMHz = avg
			}
			if t >= 95 {
				s.hot++
			}
		}
		running := s.cmd != nil && s.cmd.ProcessState == nil && el < dur+2*time.Second
		var b strings.Builder
		if running {
			b.WriteString(ui.WarnStyle.Render(fmt.Sprintf("ТЕСТЪТ ВЪРВИ: %s от %s", el.Truncate(time.Second), dur)) + "   (Esc спира)\n\n")
		} else {
			b.WriteString(ui.OKStyle.Render("Тестът приключи.") + "\n\n")
		}
		b.WriteString(fmt.Sprintf("  %-20s %s %3.0f%%\n", "Натоварване:", ui.Bar(load, 30), load))
		if t >= 0 {
			b.WriteString(fmt.Sprintf("  %-20s %s   (най-висока: %.0f°C)\n", "Температура:", ui.TempStyle(t).Render(fmt.Sprintf("%.0f°C", t)), s.maxT))
		} else {
			b.WriteString(fmt.Sprintf("  %-20s %s\n", "Температура:", ui.Dim.Render("няма датчик")))
		}
		b.WriteString(fmt.Sprintf("  %-20s %d MHz   (макс. за процесора: %d MHz)\n", "Средна честота:", avg, cpu.MaxMHz))
		b.WriteString("\n" + ui.Heading.Render("Присъда (до момента)") + "\n")
		b.WriteString("  " + stressVerdict(s, cpu) + "\n")
		b.WriteString("\n" + ui.Dim.Render("Ако компютърът се изключи сам по време на теста — прегрява сериозно или захранването е слабо.") + "\n")
		return b.String()
	})
	return s
}

func stressVerdict(s *stressScreen, cpu hw.CPU) string {
	if s.samples < 10 {
		return ui.Dim.Render("изчаквам поне 15 секунди...")
	}
	var out []string
	switch {
	case s.maxT < 0:
		out = append(out, ui.TagInfo()+" Няма датчик за температура.")
	case s.maxT >= 98 || s.hot > 20:
		out = append(out, ui.TagBad()+" Прегрява! Почисти от прах, смени термопастата, провери вентилатора.")
	case s.maxT >= 90:
		out = append(out, ui.TagWarn()+" Много топло под натоварване. Добре е да се почисти охлаждането.")
	default:
		out = append(out, ui.TagOK()+fmt.Sprintf(" Температурата е нормална (до %.0f°C).", s.maxT))
	}
	if cpu.BaseMHz > 0 && s.minMHz > 0 && s.minMHz < cpu.BaseMHz*85/100 {
		out = append(out, ui.TagWarn()+fmt.Sprintf(" Честотата пада до %d MHz — под базовата (%d). Процесорът се бави, за да не прегрее (throttling) или е ограничен от захранването.", s.minMHz, cpu.BaseMHz))
	}
	return strings.Join(out, "\n  ")
}

func (s *stressScreen) Init() tea.Cmd {
	s.cmd = exec.Command("stress-ng", "--cpu", "0", "--cpu-method", "matrixprod", "--timeout", "300s", "--quiet")
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := s.cmd.Start(); err != nil {
		s.cmd = nil
	} else {
		go s.cmd.Wait()
	}
	s.start = time.Now()
	return s.Text.Init()
}

func (s *stressScreen) stop() {
	if s.cmd != nil && s.cmd.Process != nil {
		syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM)
	}
}

// Close спира теста, когато екранът се затвори.
func (s *stressScreen) Close() { s.stop() }

func (s *stressScreen) Update(msg tea.Msg) (ui.Screen, tea.Cmd) {
	_, cmd := s.Text.Update(msg)
	return s, cmd
}

func (s *stressScreen) Help() string { return "Esc: спри теста и се върни" }

// --- RAM ---

func quickRAMTest() tea.Cmd {
	free := int64(0)
	for _, line := range strings.Split(sys.Read("/proc/meminfo"), "\n") {
		if strings.HasPrefix(line, "MemAvailable:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				free, _ = strconv.ParseInt(f[1], 10, 64)
			}
		}
	}
	mb := free / 1024 * 80 / 100 // 80% от свободната
	mb -= 300
	if mb < 64 {
		return ui.Result("Тест на RAM", false, "Няма достатъчно свободна памет за тест.")
	}
	msg := fmt.Sprintf("Ще проверя %d MB от паметта (колкото е свободна). Отнема 10–30 минути.\n"+
		"Ако видиш FAILURE — паметта има грешки. Можеш да спреш с Ctrl+C.\n\n"+
		"Съвет: ако има грешки и модулите са повече от един, тествай ги поотделно (вади ги един по един), за да намериш лошия.", mb)
	return ui.Push(ui.NewConfirm("Тест на RAM", msg, false, func() tea.Cmd {
		return ui.Exec("Тест на RAM — "+strconv.FormatInt(mb, 10)+" MB", "memtester", fmt.Sprintf("%dM", mb), "1")
	}))
}

const memtestText = `Memtest86+ е най-надеждният тест на RAM паметта. Работи без Windows и без Linux — директно с паметта.

Как:
  1. Рестартирай компютъра (от главното меню > Изключване > Рестарт).
  2. Когато се появи менюто на флашката, избери "Тест на паметта (Memtest86+)".
  3. Остави го поне 1 пълно преминаване (Pass: 1) — от 20 минути до 2 часа.
  4. Ако долу се появят червени редове с грешки (Errors > 0) — паметта е повредена.

Ако има грешки и модулите са повече от един — тествай ги поотделно, за да намериш лошия.
Спира се с Esc (компютърът се рестартира).

Забележка: при някои компютри със Secure Boot Memtest86+ може да не тръгне — тогава временно изключи Secure Boot.`

// --- Дискове ---

func diskSpeed(d hw.Disk) tea.Cmd {
	line := fmt.Sprintf("echo 'Чета 2 GB от началото на диска...'; dd if=%s of=/dev/null bs=4M count=512 iflag=direct status=progress 2>&1 | tail -n 3; "+
		"echo; echo 'Ориентир: HDD 80–200 MB/s, SATA SSD 450–550 MB/s, NVMe 1500–7000 MB/s, USB 2.0 ~35 MB/s.'", ui.Q(d.Path))
	return ui.ExecShell("Скорост на "+d.Path, line)
}

func badblocksScan(d hw.Disk) tea.Cmd {
	msg := "Ще прочета целия диск " + d.Title() + " сектор по сектор. НИЩО НЕ СЕ ЗАПИСВА.\n\n" +
		"Отнема дълго (1 TB HDD ≈ 2–3 часа). Можеш да спреш с Ctrl+C.\n" +
		"Накрая: \"Pass completed, 0 bad blocks found\" = дискът е наред. Ако броят е над 0 — дискът има повредени места."
	return ui.Push(ui.NewConfirm("Повредени сектори", msg, false, func() tea.Cmd {
		return ui.Exec("Проверка за повредени сектори на "+d.Path+" (само четене)", "badblocks", "-sv", "-b", "4096", "-c", "1024", d.Path)
	}))
}

func smartShortTest(d hw.Disk) tea.Cmd {
	return ui.Async("SMART тест", func() (bool, string) {
		ok, out := run("smartctl", "-t", "short", d.Path)
		if !ok {
			return false, "Дискът не прие теста:\n\n" + out
		}
		return true, "Тестът започна на " + d.Path + ". Изчакай около 2 минути и отвори \"Здраве на дисковете\".\n" +
			"Подробният резултат се вижда в края на \"smartctl -a\" (Self-test log)."
	})
}

func hwErrorsText(w int) string {
	out, err := sys.RunQ("dmesg", "--level=emerg,alert,crit,err", "--ctime")
	if err != nil {
		if !sys.IsRoot() {
			return "Нужен е root."
		}
		return "Не мога да прочета дневника: " + err.Error()
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	type group struct {
		name, explain string
		keys          []string
		hits          []string
	}
	groups := []*group{
		{name: "Грешки при четене/запис на диск", explain: "Дискът или кабелът има проблем. Провери \"Здраве на дисковете\".",
			keys: []string{"I/O error", "Medium Error", "UNC", "failed command: READ", "blk_update_request", "critical medium error"}},
		{name: "Хардуерни грешки на процесора/RAM (MCE)", explain: "Процесорът е засякъл грешка — често е RAM, прегряване или нестабилен овърклок (XMP).",
			keys: []string{"Machine check", "mce:", "MCE", "Hardware Error", "EDAC"}},
		{name: "USB проблеми", explain: "Устройство на USB не отговаря — смени порта или кабела.",
			keys: []string{"usb", "xhci"}},
		{name: "Видеокарта", explain: "Проблем с драйвера/видеокартата (в тази система — не значи, че и в Windows).",
			keys: []string{"amdgpu", "nouveau", "i915", "drm"}},
		{name: "Фърмуер (обикновено безобидно)", explain: "Липсващ фърмуер или дребни грешки в BIOS таблиците (ACPI). Почти винаги може да се игнорира.",
			keys: []string{"firmware", "ACPI", "Firmware Bug"}},
	}
	var other []string
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		matched := false
		for _, g := range groups {
			for _, k := range g.keys {
				if strings.Contains(l, k) {
					g.hits = append(g.hits, l)
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			other = append(other, l)
		}
	}
	var b strings.Builder
	total := 0
	for _, g := range groups {
		total += len(g.hits)
	}
	if total == 0 && len(other) == 0 {
		return ui.TagOK() + " Няма записани хардуерни грешки от това включване."
	}
	for i, g := range groups {
		if len(g.hits) == 0 {
			continue
		}
		tag := ui.TagWarn()
		if i >= 3 {
			tag = ui.TagInfo()
		}
		if i == 0 || i == 1 {
			tag = ui.TagBad()
		}
		b.WriteString(tag + " " + ui.Bold.Render(fmt.Sprintf("%s (%d)", g.name, len(g.hits))) + "\n   " + g.explain + "\n")
		for j, h := range g.hits {
			if j >= 5 {
				b.WriteString(ui.Dim.Render(fmt.Sprintf("   ... и още %d", len(g.hits)-5)) + "\n")
				break
			}
			b.WriteString(ui.Dim.Render("   "+h) + "\n")
		}
		b.WriteString("\n")
	}
	if len(other) > 0 {
		b.WriteString(ui.TagInfo() + " " + ui.Bold.Render(fmt.Sprintf("Други (%d)", len(other))) + "\n")
		for j, h := range other {
			if j >= 10 {
				break
			}
			b.WriteString(ui.Dim.Render("   "+h) + "\n")
		}
	}
	return b.String()
}
