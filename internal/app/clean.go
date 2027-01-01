package app

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

//go:embed assets/pochisti-windows.ps1
var debloatPS1 string

//go:embed assets/POCHISTI-WINDOWS.bat
var debloatBAT string

func cleanMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Провери за вируси (ClamAV)", Desc: "Сканира дисковете на компютъра, без Windows да работи — вирусите не могат да се скрият. Само показва, нищо не трие. С интернет първо обновява базата.",
			Action: func() tea.Cmd { return needTool("clamscan", virusScan) }},
		{Label: "Какво тръгва с Windows", Desc: "Показва програмите, които се пускат автоматично с Windows, и отбелязва подозрителните (от временни папки, скриптове и т.н.).",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Тръгва с Windows", startupText)) }},
		{Label: "Сложи скрипт за почистване в Windows", Desc: "Слага на работния плот на Windows скрипт, който при пускане маха рекламите, ненужните приложения и телеметрията — пита за всяка стъпка.",
			Action: func() tea.Cmd {
				return ui.Push(partPicker("Скрипт за почистване", "Избери дяла с Windows (обикновено най-големият NTFS):",
					func(p hw.Disk) bool { return p.FSType == "ntfs" }, placeDebloat))
			}},
	}
	return ui.NewMenu("Почистване", "Вируси, ненужни програми и боклуци в Windows.", items)
}

// openAllReadOnly отваря всички дялове с данни само за четене и връща къде са.
func openAllReadOnly() (dirs []string, notes []string) {
	bm := hw.BootMedium()
	for _, p := range hw.Partitions(hw.ReadDisks()) {
		if bm != "" && strings.HasPrefix(p.Path, bm) {
			continue
		}
		if p.FSType == "BitLocker" {
			notes = append(notes, p.Path+": криптиран с BitLocker — отключи го първо (Спасяване на данни)")
			continue
		}
		if !isSource(p) || smallSystemPart(p) {
			continue
		}
		if p.Mountpoint != "" {
			dirs = append(dirs, p.Mountpoint)
			continue
		}
		d, err := mountPart(p, false)
		if err != nil {
			notes = append(notes, p.Path+": "+err.Error())
			continue
		}
		dirs = append(dirs, d)
	}
	// и отключените BitLocker дялове
	m, _ := filepath.Glob(mntRoot + "/bitlk-*")
	for _, d := range m {
		if !contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func virusScan() tea.Cmd {
	dirs, notes := openAllReadOnly()
	if len(dirs) == 0 {
		return ui.Result("Проверка за вируси", false, "Няма дялове за проверка.\n"+strings.Join(notes, "\n"))
	}
	msg := "Ще проверя:\n  " + strings.Join(dirs, "\n  ") + "\n\n"
	if len(notes) > 0 {
		msg += "Пропускам:\n  " + strings.Join(notes, "\n  ") + "\n\n"
	}
	msg += "Първо ще обновя базата с вируси (трябва интернет — виж раздел Мрежа). Без интернет ползвам базата от флашката, ако я има.\n" +
		"Проверката може да отнеме от 30 минути до няколко часа. Спира се с Ctrl+C. НИЩО НЕ СЕ ТРИЕ — само показва намереното."
	return ui.Push(ui.NewConfirm("Проверка за вируси", msg, false, func() tea.Cmd {
		args := ""
		for _, d := range dirs {
			args += " " + ui.Q(d)
		}
		log := "/tmp/virusi-" + time.Now().Format("20060102-1504") + ".txt"
		line := "echo 'Обновявам базата...'; freshclam --quiet --stdout 2>&1 | tail -n 3 || true; " +
			"if ! ls /var/lib/clamav/*.c?d >/dev/null 2>&1; then echo 'Няма база с вируси — свържи се с интернет и опитай пак.'; exit 1; fi; " +
			"echo; echo 'Сканирам... (показват се само заразените файлове)'; " +
			"clamscan -r -i --max-filesize=200M --max-scansize=400M --exclude-dir='System Volume Information' --log=" + ui.Q(log) + args + "; " +
			"echo; echo 'Пълният списък е записан в " + log + "'; " +
			"echo 'Ако има намерени: изтрий ги от Windows със собствения антивирус (Windows Defender > Пълно сканиране) или ги изтрий ръчно, ако знаеш какво са.'"
		return ui.ExecShell("Проверка за вируси", line)
	}))
}

// --- Какво тръгва с Windows ---

var regLineRe = regexp.MustCompile(`^"(.*?)"="(.*)"$`)

func hiveRun(hive, key string) [][2]string {
	out, err := sys.RunQ("hivexget", hive, key)
	if err != nil {
		return nil
	}
	var res [][2]string
	for _, l := range strings.Split(out, "\n") {
		if m := regLineRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			res = append(res, [2]string{m[1], strings.ReplaceAll(m[2], `\\`, `\`)})
		}
	}
	return res
}

// findWindows връща къде са отворени Windows дяловете (с папка Windows\System32).
func findWindows() []string {
	dirs, _ := openAllReadOnly()
	var win []string
	for _, d := range dirs {
		if sys.Exists(filepath.Join(d, "Windows", "System32", "config", "SOFTWARE")) {
			win = append(win, d)
		}
	}
	return win
}

func suspicious(cmd string) string {
	l := strings.ToLower(cmd)
	switch {
	case strings.Contains(l, `\appdata\local\temp\`) || strings.Contains(l, `\windows\temp\`):
		return "пуска се от временна папка"
	case strings.Contains(l, "powershell") && (strings.Contains(l, "-enc") || strings.Contains(l, "-e ") || strings.Contains(l, "hidden")):
		return "скрит/кодиран PowerShell"
	case strings.Contains(l, "mshta") || strings.Contains(l, "wscript") || strings.Contains(l, "cscript") || strings.HasSuffix(l, ".vbs") || strings.HasSuffix(l, ".js"):
		return "скрипт"
	case strings.Contains(l, `\users\public\`) || strings.Contains(l, `\programdata\`) && !strings.Contains(l, `\microsoft\`):
		return "необичайна папка"
	case strings.Contains(l, "rundll32") && !strings.Contains(l, `\system32\`):
		return "rundll32 с чужд файл"
	}
	return ""
}

func startupText(w int) string {
	if !sys.Has("hivexget") {
		return "Липсва hivexget."
	}
	wins := findWindows()
	if len(wins) == 0 {
		return ui.WarnStyle.Render("Не намирам Windows.") + "\n\nАко дискът е с BitLocker — първо го отключи (Спасяване на данни)."
	}
	var b strings.Builder
	nSus := 0
	item := func(name, cmd string) {
		s := suspicious(cmd)
		if s != "" {
			nSus++
			b.WriteString("  " + ui.TagWarn() + " " + ui.Bold.Render(name) + "  " + ui.WarnStyle.Render("("+s+")") + "\n")
		} else {
			b.WriteString("  " + ui.Bold.Render(name) + "\n")
		}
		b.WriteString("     " + ui.Dim.Render(cmd) + "\n")
	}
	for _, win := range wins {
		b.WriteString(ui.Heading.Render("Windows на "+win) + "\n\n")
		sw := filepath.Join(win, "Windows", "System32", "config", "SOFTWARE")
		b.WriteString(ui.Bold.Render("За всички потребители:") + "\n")
		for _, k := range []string{`Microsoft\Windows\CurrentVersion\Run`, `Microsoft\Windows\CurrentVersion\RunOnce`, `WOW6432Node\Microsoft\Windows\CurrentVersion\Run`} {
			for _, e := range hiveRun(sw, k) {
				item(e[0], e[1])
			}
		}
		listStartupFolder(filepath.Join(win, "ProgramData", "Microsoft", "Windows", "Start Menu", "Programs", "StartUp"), item)
		users, _ := filepath.Glob(filepath.Join(win, "Users", "*"))
		for _, u := range users {
			name := filepath.Base(u)
			if name == "Public" || name == "Default" || name == "Default User" || name == "All Users" {
				continue
			}
			nt := filepath.Join(u, "NTUSER.DAT")
			if !sys.Exists(nt) {
				continue
			}
			b.WriteString("\n" + ui.Bold.Render("Потребител "+name+":") + "\n")
			for _, k := range []string{`Software\Microsoft\Windows\CurrentVersion\Run`, `Software\Microsoft\Windows\CurrentVersion\RunOnce`} {
				for _, e := range hiveRun(nt, k) {
					item(e[0], e[1])
				}
			}
			listStartupFolder(filepath.Join(u, "AppData", "Roaming", "Microsoft", "Windows", "Start Menu", "Programs", "Startup"), item)
		}
		b.WriteString("\n")
	}
	head := ui.TagOK() + " Нищо подозрително на пръв поглед.\n\n"
	if nSus > 0 {
		head = ui.TagWarn() + fmt.Sprintf(" %d подозрителни записа. Не значи задължително вирус — провери името в интернет.\n\n", nSus)
	}
	return head + b.String() + ui.Dim.Render("Изключват се от Windows: Ctrl+Shift+Esc > Стартиране > десен бутон > Забрани. Или със скрипта за почистване.") + "\n"
}

func listStartupFolder(dir string, item func(string, string)) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), "desktop.ini") {
			continue
		}
		item(e.Name(), "(папка Startup) "+filepath.Join(dir, e.Name()))
	}
}

// --- Скрипт за почистване ---

func placeDebloat(p hw.Disk) tea.Cmd {
	return ui.Async("Скрипт за почистване", func() (bool, string) {
		// ако е отворен само за четене — затвори и отвори за запис
		if p.Mountpoint != "" && !strings.Contains(p.Mountpoint, "zapis-") {
			sys.RunQ("umount", p.Mountpoint)
			p.Mountpoint = ""
		}
		dir, err := mountPart(p, true)
		if err != nil {
			return false, "Не мога да отворя Windows за запис: " + err.Error()
		}
		users, _ := filepath.Glob(filepath.Join(dir, "Users", "*", "Desktop"))
		var placed []string
		for _, d := range users {
			u := filepath.Base(filepath.Dir(d))
			if u == "Public" || u == "Default" || u == "Default User" || u == "All Users" {
				continue
			}
			target := filepath.Join(d, "PCchecker-pochistvane")
			if err := os.MkdirAll(target, 0o755); err != nil {
				continue
			}
			ps := "\ufeff" + strings.ReplaceAll(strings.ReplaceAll(debloatPS1, "\r\n", "\n"), "\n", "\r\n")
			bat := strings.ReplaceAll(strings.ReplaceAll(debloatBAT, "\r\n", "\n"), "\n", "\r\n")
			if os.WriteFile(filepath.Join(target, "pochisti-windows.ps1"), []byte(ps), 0o644) == nil &&
				os.WriteFile(filepath.Join(target, "POCHISTI-WINDOWS.bat"), []byte(bat), 0o644) == nil {
				placed = append(placed, u)
			}
		}
		sys.RunQ("sync")
		sys.RunQ("umount", dir)
		if len(placed) == 0 {
			return false, "Не намерих потребители в Windows (папка Users\\...\\Desktop)."
		}
		return true, "Сложих папка \"PCchecker-pochistvane\" на работния плот на: " + strings.Join(placed, ", ") + "\n\n" +
			"Какво да направиш:\n  1. Извади флашката и пусни Windows.\n  2. Отвори папката на работния плот.\n" +
			"  3. Десен бутон на POCHISTI-WINDOWS.bat > Изпълни като администратор.\n  4. Отговаряй с d (да) или n (не) на всеки въпрос.\n\n" +
			"Първата стъпка прави точка за възстановяване — ако нещо не ти хареса, можеш да върнеш всичко."
	})
}
