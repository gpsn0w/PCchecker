package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/bios"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

// Version се задава при билд.
var Version = "dev"

// MainMenu е главното меню.
func MainMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Процесор и хардуер", Desc: "Какво има в компютъра: процесор (като CPU-Z), RAM, дънна платка, видео, дискове, температури, батерия.",
			Action: func() tea.Cmd { return ui.Push(hwMenu()) }},
		{Label: "BIOS съветник", Desc: "Проверява BIOS настройките и обяснява на прост език какво да промениш (XMP, Secure Boot, TPM...). Как се влиза в BIOS.",
			Action: func() tea.Cmd { return ui.Push(biosMenu()) }},
		{Label: "Диагностика", Desc: "Здраве на дисковете, тест на процесора (прегряване), тест на RAM, скорост и повредени сектори.",
			Action: func() tea.Cmd { return ui.Push(diagMenu()) }},
		{Label: "Спасяване на данни", Desc: "Копирай файлове от компютър, който не тръгва. Отключи BitLocker. Възстанови изтрити файлове.",
			Action: func() tea.Cmd { return ui.Push(rescueMenu()) }},
		{Label: "Поправка", Desc: "Поправка на Windows дял, ред на зареждане, какво да правиш, когато Windows не тръгва, кодове на син екран.",
			Action: func() tea.Cmd { return ui.Push(repairMenu()) }},
		{Label: "Почистване", Desc: "Проверка за вируси, какво тръгва с Windows, скрипт за махане на реклами и ненужни програми.",
			Action: func() tea.Cmd { return ui.Push(cleanMenu()) }},
		{Label: "Мрежа", Desc: "Интернет, Wi-Fi, тест на скоростта, устройства в мрежата.",
			Action: func() tea.Cmd { return ui.Push(netMenu()) }},
		{Label: "Запиши доклад", Desc: "Записва всичко за компютъра (хардуер, здраве на дисковете, BIOS проверки) в текстов файл на флашка или диск.",
			Action: func() tea.Cmd { return ui.Push(reportMenu()) }},
		{Label: "Команден ред (за напреднали)", Desc: "Linux терминал. Напиши exit, за да се върнеш в менюто.",
			Action: func() tea.Cmd { return ui.ExecRaw("bash", "-l") }},
		{Label: "Изключи / рестартирай", Desc: "Изключване или рестарт на компютъра. Не забравяй да извадиш флашката, ако искаш да тръгне Windows.",
			Action: func() tea.Cmd { return ui.Push(powerMenu()) }},
	}
	intro := "Добре дошъл! Избери със стрелките и натисни Enter (или натисни номера).\n" + ui.Dim.Render("Нищо не се променя по компютъра, без да те питам.")
	return ui.NewMenu("Главно меню", intro, items)
}

// Header е заглавният ред.
func Header() string {
	b := hw.ReadBoard()
	c := hw.ReadCPU()
	s := "PCchecker " + Version + " — инструмент за компютри"
	if n := b.Name(); n != "" {
		s += "   |   " + n
	}
	if c.Model != "" {
		s += "   |   " + c.Model
	}
	return s
}

func powerMenu() ui.Screen {
	return ui.NewMenu("Изключване", "Преди изключване затварям отворените дискове.", []ui.Item{
		{Label: "Изключи компютъра", Action: func() tea.Cmd {
			unmountAll()
			return ui.ExecRaw("systemctl", "poweroff")
		}},
		{Label: "Рестартирай", Desc: "Ако искаш Memtest86+ — избери го от менюто на флашката при рестарта.", Action: func() tea.Cmd {
			unmountAll()
			return ui.ExecRaw("systemctl", "reboot")
		}},
		{Label: "Рестартирай направо в BIOS", Desc: "Само при UEFI компютри: рестартира и отваря BIOS настройките автоматично — без да търсиш клавиша.", Action: func() tea.Cmd {
			if !sys.Exists("/sys/firmware/efi") {
				return ui.Result("BIOS", false, "Компютърът е в Legacy режим — натисни клавиша за BIOS при включване (виж BIOS съветника).")
			}
			unmountAll()
			return ui.ExecRaw("systemctl", "reboot", "--firmware-setup")
		}},
	})
}

// --- Доклад ---

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// PlainReport прави пълния доклад като чист текст.
func PlainReport() string {
	var b strings.Builder
	sec := func(t, body string) {
		b.WriteString("\n==================== " + t + " ====================\n\n")
		b.WriteString(ansiRe.ReplaceAllString(body, ""))
		b.WriteString("\n")
	}
	b.WriteString("PCchecker " + Version + " — доклад от " + time.Now().Format("02.01.2006 15:04") + "\n")
	sec("ОБОБЩЕНИЕ", summaryText(100))
	sec("ПРОЦЕСОР", cpuText(hw.ReadCPU(), 0, 100))
	sec("RAM", memText(100))
	sec("ДЪННА ПЛАТКА И BIOS", boardText(100))
	sec("ВИДЕО", gpuText(100))
	sec("ДИСКОВЕ", disksText(100))
	sec("ЗДРАВЕ НА ДИСКОВЕТЕ", healthText(100))
	sec("BIOS СЪВЕТНИК", advisorText(100))
	sec("ТЕМПЕРАТУРИ", tempsText(100))
	sec("БАТЕРИЯ", batteryText(100))
	_ = bios.OK
	return b.String()
}

func reportMenu() ui.Screen {
	return ui.NewLoadingMenu("Запиши доклад", true, func() ([]ui.Item, string) {
		items := []ui.Item{{Label: "Покажи доклада тук", Desc: "Само го показва на екрана.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Доклад", func(int) string { return PlainReport() })) }}}
		bm := hw.BootMedium()
		for _, p := range hw.Partitions(hw.ReadDisks()) {
			p := p
			if !isTarget(p) || smallSystemPart(p) || (bm != "" && strings.HasPrefix(p.Path, bm)) {
				continue
			}
			label := fmt.Sprintf("Запиши на %-12s %9s  %-6s %s", p.Path, sys.HumanBytes(p.Size), p.FSType, partDesc(p))
			items = append(items, ui.Item{Label: label, Desc: "Записва файл pcchecker-doklad-....txt в основната папка на този дял.",
				Action: func() tea.Cmd { return ui.Async("Доклад", func() (bool, string) { return saveReport(p) }) }})
		}
		return items, "Къде да запиша доклада? (включи флашка, ако искаш на нея)"
	})
}

func saveReport(p hw.Disk) (bool, string) {
	if p.Mountpoint != "" && !strings.Contains(p.Mountpoint, "zapis-") {
		sys.RunQ("umount", p.Mountpoint)
		p.Mountpoint = ""
	}
	dir, err := mountPart(p, true)
	if err != nil {
		return false, err.Error()
	}
	name := "pcchecker-doklad-" + safeName(hw.ReadBoard().Name()) + "-" + time.Now().Format("20060102-1504") + ".txt"
	path := filepath.Join(dir, name)
	txt := strings.ReplaceAll(PlainReport(), "\n", "\r\n") // да се чете добре и в Notepad
	if err := os.WriteFile(path, []byte("\ufeff"+txt), 0o644); err != nil {
		return false, err.Error()
	}
	sys.RunQ("sync")
	return true, "Записах: " + name + "\nна " + p.Path + ".\n\nПреди да извадиш флашката — \"Спасяване на данни > Затвори всички дискове\"."
}

var unsafeRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeName(s string) string {
	s = unsafeRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		s = "pc"
	}
	return s
}
