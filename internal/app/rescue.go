package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

func rescueMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Копирай файлове от компютъра", Desc: "Най-честото: Windows не тръгва, а трябват снимките и документите. Отваря дисковете САМО ЗА ЧЕТЕНЕ и копираш на външен диск/флашка.",
			Action: func() tea.Cmd { return ui.Push(copyWizard()) }},
		{Label: "Отвори криптиран диск (BitLocker)", Desc: "Много лаптопи с Windows 11 са криптирани. Трябва ключът за възстановяване (48 цифри) от account.microsoft.com.",
			Action: func() tea.Cmd { return ui.Push(bitlockerPicker()) }},
		{Label: "Възстанови изтрити файлове (PhotoRec)", Desc: "Търси изтрити снимки, видеа, документи дори след форматиране. Записва ги на ДРУГ диск.",
			Action: func() tea.Cmd { return ui.Push(photorecScreen()) }},
		{Label: "Възстанови изгубен дял (TestDisk)", Desc: "Когато дискът изведнъж е \"празен\" или иска форматиране — TestDisk търси изгубените дялове.",
			Action: func() tea.Cmd { return ui.Push(testdiskGuide()) }},
		{Label: "Копирай целия диск (ddrescue)", Desc: "За умиращ диск: копира всичко, което се чете, първо лесните места, после пробва повредените. Най-безопасният начин.",
			Action: func() tea.Cmd { return ui.Push(ddrescueSource()) }},
		{Label: "Отвори файлов мениджър", Desc: "Midnight Commander — два панела за копиране (F5), местене (F6), изтриване (F8).",
			Action: func() tea.Cmd { return needTool("mc", func() tea.Cmd { return mcCmd(mntRoot, mntRoot) }) }},
		{Label: "Затвори всички дискове (безопасно махане)", Desc: "Записва всичко докрай и затваря отворените дискове. Направи го преди да извадиш външния диск.",
			Action: func() tea.Cmd { return ui.Async("Затваряне", unmountAll) }},
	}
	return ui.NewMenu("Спасяване на данни", "Всичко тук чете от компютъра без да променя нищо по него.", items)
}

func mcCmd(left, right string) tea.Cmd {
	return ui.ExecRaw("mc", "--nosubshell", left, right)
}

func isSource(p hw.Disk) bool {
	switch p.FSType {
	case "ntfs", "vfat", "exfat", "ext4", "ext3", "ext2", "btrfs", "xfs", "hfsplus":
		return true
	}
	return false
}

func isTarget(p hw.Disk) bool {
	switch p.FSType {
	case "ntfs", "vfat", "exfat", "ext4":
		return true
	}
	return false
}

// copyWizard: 1) отваря всички дялове само за четене, 2) избираш къде да копираш, 3) mc.
func copyWizard() ui.Screen {
	return ui.NewLoadingMenu("Копирай файлове", true, func() ([]ui.Item, string) {
		var opened, failed, locked []string
		for _, p := range hw.Partitions(hw.ReadDisks()) {
			if p.Path == "" || strings.HasPrefix(p.Path, hw.BootMedium()) && hw.BootMedium() != "" {
				continue
			}
			if p.FSType == "BitLocker" {
				locked = append(locked, p.Path)
				continue
			}
			if !isSource(p) || smallSystemPart(p) {
				continue
			}
			if p.Mountpoint != "" {
				opened = append(opened, fmt.Sprintf("%s  ->  %s", p.Path, p.Mountpoint))
				continue
			}
			dir, err := mountPart(p, false)
			if err != nil {
				failed = append(failed, p.Path+": "+err.Error())
				continue
			}
			opened = append(opened, fmt.Sprintf("%s  ->  %s  (%s %s)", p.Path, dir, p.FSType, sys.HumanBytes(p.Size)))
		}
		var b strings.Builder
		b.WriteString(ui.Bold.Render("Стъпка 1 от 2: ") + "отворих дисковете на компютъра САМО ЗА ЧЕТЕНЕ:\n")
		if len(opened) == 0 {
			b.WriteString("  " + ui.WarnStyle.Render("няма отворени дялове") + "\n")
		}
		for _, o := range opened {
			b.WriteString("  " + o + "\n")
		}
		for _, f := range failed {
			b.WriteString("  " + ui.WarnStyle.Render(f) + "\n")
		}
		if len(locked) > 0 {
			b.WriteString("  " + ui.WarnStyle.Render("Криптирани с BitLocker (първо ги отключи от предишното меню): "+strings.Join(locked, ", ")) + "\n")
		}
		b.WriteString("\n" + ui.Bold.Render("Стъпка 2 от 2: ") + "включи външния диск или флашка и избери КЪДЕ да копираш:")
		var items []ui.Item
		for _, p := range hw.Partitions(hw.ReadDisks()) {
			p := p
			if !isTarget(p) || smallSystemPart(p) || p.Path == "" {
				continue
			}
			if bm := hw.BootMedium(); bm != "" && strings.HasPrefix(p.Path, bm) {
				continue
			}
			label := fmt.Sprintf("%-15s %9s  %-6s %s", p.Path, sys.HumanBytes(p.Size), p.FSType, partDesc(p))
			items = append(items, ui.Item{Label: label,
				Desc:   "Ще отворя този дял ЗА ЗАПИС и ще пусна файловия мениджър: вляво са дисковете на компютъра, вдясно — този дял.",
				Action: func() tea.Cmd { return openTargetAndMC(p) }})
		}
		items = append(items, ui.Item{Label: "[ Обнови списъка — току-що включих диск ]",
			Desc: "Включи външния диск, изчакай 5 секунди и натисни Enter тук.", Action: func() tea.Cmd { return ui.Replace(copyWizard()) }})
		items = append(items, ui.Item{Label: "[ Само разгледай, без копиране ]",
			Desc: "Отваря файловия мениджър само с дисковете на компютъра.", Action: func() tea.Cmd { return mcCmd(mntRoot, mntRoot) }})
		return items, b.String()
	})
}

func smallSystemPart(p hw.Disk) bool {
	l := strings.ToLower(p.PartLabel + " " + p.Label)
	if p.FSType == "vfat" && p.Size < 1100*1000*1000 && (strings.Contains(l, "efi") || p.Size < 600*1000*1000) {
		return true
	}
	return strings.Contains(l, "microsoft reserved") || strings.Contains(l, "recovery") && p.Size < 3*1000*1000*1000
}

func openTargetAndMC(p hw.Disk) tea.Cmd {
	dir, err := mountPart(p, true)
	if err != nil {
		return ui.Result("Не мога да отворя за запис", false, err.Error())
	}
	help := "Файловият мениджър (Midnight Commander):\n\n" +
		"  ВЛЯВО:  дисковете на компютъра (/mnt/sda2 и т.н.)\n" +
		"  ВДЯСНО: " + dir + " — тук копираш\n\n" +
		"  Tab        — смяна на панела\n" +
		"  Enter      — влизане в папка ( .. = назад)\n" +
		"  Insert     — маркирай файл/папка (може няколко)\n" +
		"  F5         — КОПИРАЙ маркираното в другия панел\n" +
		"  F10        — изход\n\n" +
		"Снимките и документите на Windows обикновено са в:\n" +
		"  Users > <името> > Desktop, Documents, Pictures, Downloads, Videos\n\n" +
		"След копиране: \"Затвори всички дискове\" преди да извадиш външния диск!"
	t := ui.Static("Как се копира", help+"\n\n"+ui.OKStyle.Render("Натисни M, за да отвориш файловия мениджър."))
	t.Keys = map[string]func() tea.Cmd{
		"m": func() tea.Cmd { return mcCmd(mntRoot, dir) },
		"M": func() tea.Cmd { return mcCmd(mntRoot, dir) },
	}
	t.Extra = "M: отвори мениджъра"
	return ui.Push(t)
}

func bitlockerPicker() ui.Screen {
	return partPicker("BitLocker", "Избери криптирания дял (обикновено най-големият):",
		func(p hw.Disk) bool { return p.FSType == "BitLocker" },
		func(p hw.Disk) tea.Cmd {
			msg := "Въведи ключа за възстановяване на BitLocker (48 цифри, може с тирета или интервали).\n\n" +
				"Къде е ключът:\n" +
				"  - на друг телефон/компютър отвори  account.microsoft.com/devices/recoverykey  и влез с акаунта на собственика;\n" +
				"  - разпечатан или записан на флашка при настройката;\n" +
				"  - при фирмени компютри — при IT отдела.\n\n" +
				"Ключът се търси по \"Key ID\" — първите 8 знака, които Windows показва на синия екран на BitLocker.\n" +
				ui.Dim.Render("Дискът се отваря САМО ЗА ЧЕТЕНЕ. Може и с паролата на BitLocker, ако има такава.")
			return ui.Push(ui.NewInput("Ключ за BitLocker", msg, "123456-123456-123456-...", false, func(key string) tea.Cmd {
				return ui.Async("BitLocker", func() (bool, string) {
					d, err := unlockBitLocker(p, normalizeRecoveryKey(key))
					if err != nil {
						return false, err.Error() + "\n\nПровери цифрите и опитай пак."
					}
					dir, err := mountPart(d, false)
					if err != nil {
						return false, "Отключен, но не се отваря: " + err.Error()
					}
					return true, "Дискът е отключен и отворен САМО ЗА ЧЕТЕНЕ в " + dir + ".\n\n" +
						"Сега отиди в \"Копирай файлове от компютъра\", за да копираш нещата на външен диск."
				})
			}).WithValidate(func(s string) string {
				if len(strings.TrimSpace(s)) < 4 {
					return "Твърде кратко."
				}
				return ""
			}))
		})
}

func photorecGuide(w int) string {
	return `PhotoRec търси изтрити файлове по съдържанието им — работи дори след форматиране или когато дискът е "RAW".

ВАЖНО: възстановените файлове трябва да се запишат на ДРУГ диск (външен), никога на същия!

Стъпки:
  1. Включи външен диск.
  2. Отиди в "Копирай файлове от компютъра" и избери външния диск — така той се отваря за запис (в /mnt/zapis-...). Излез от мениджъра с F10.
  3. Върни се тук и натисни P.
  4. В PhotoRec (английски е):
       - избери диска, от който търсиш > Proceed
       - избери дяла (или "No partition" за целия диск) > Search
       - тип: "Other" (за NTFS/FAT/exFAT)
       - "Free" = само изтритото (по-бързо), "Whole" = целия дял
       - избери папка на външния диск (/mnt/zapis-...) и натисни C
  5. Чакай — може да отнеме часове. Файловете излизат с номера вместо имена (recup_dir.1, ...).

` + ui.OKStyle.Render("Натисни P, за да пуснеш PhotoRec.")
}

func photorecScreen() ui.Screen {
	t := ui.NewText("PhotoRec", photorecGuide)
	t.Keys = map[string]func() tea.Cmd{
		"p": func() tea.Cmd { return ui.ExecRaw("photorec", "/log") },
		"P": func() tea.Cmd { return ui.ExecRaw("photorec", "/log") },
	}
	t.Extra = "P: пусни PhotoRec"
	return t
}

func testdiskGuide() ui.Screen {
	t := ui.Static("TestDisk", `TestDisk намира изгубени дялове и може да ги върне. Полезно, когато:
  - дискът изведнъж е "празен" или Windows иска да го форматира;
  - изтрил си дял по погрешка.

ВНИМАНИЕ: ако само искаш да СПАСИШ файлове — по-безопасно е "Копирай целия диск (ddrescue)" първо, или PhotoRec.
TestDisk записва на диска САМО ако избереш "Write" накрая. Дотогава само търси.

Стъпки (английски е):
  1. Create (нов дневник) > избери диска > Proceed
  2. Тип на таблицата — обикновено се познава сам (Intel = MBR, EFI GPT = GPT) > Enter
  3. Analyse > Quick Search
  4. Ако види изгубения дял (зелен ред) — с P виждаш файловете вътре (и може да ги копираш с C)
  5. Само ако си сигурен: Enter > Write > Y — записва дяловете обратно

`+ui.OKStyle.Render("Натисни T, за да пуснеш TestDisk."))
	t.Keys = map[string]func() tea.Cmd{
		"t": func() tea.Cmd { return ui.ExecRaw("testdisk", "/log") },
		"T": func() tea.Cmd { return ui.ExecRaw("testdisk", "/log") },
	}
	t.Extra = "T: пусни TestDisk"
	return t
}

func ddrescueSource() ui.Screen {
	return diskPicker("ddrescue: откъде", "Избери УМИРАЩИЯ диск, от който копираш (той само се чете):", true, func(src hw.Disk) tea.Cmd {
		return ui.Push(ui.NewMenu("ddrescue: накъде", "Копирам от: "+src.Title()+"\n\nКъде да запиша копието?", []ui.Item{
			{Label: "Във файл (образ) на външен диск", Desc: "Най-безопасно: целият диск става един файл .img на външния диск. Трябва място поне колкото целия диск.",
				Action: func() tea.Cmd { return ui.Push(ddrescueToImage(src)) }},
			{Label: "Директно на друг диск (клониране)", Desc: "Всичко на целевия диск ще бъде ИЗТРИТО и заменено с копие. Целевият диск трябва да е поне толкова голям.",
				Action: func() tea.Cmd { return ui.Push(ddrescueToDisk(src)) }},
		}))
	})
}

func ddrescueToImage(src hw.Disk) ui.Screen {
	return ui.NewLoadingMenu("ddrescue: избери диск за образа", true, func() ([]ui.Item, string) {
		var items []ui.Item
		for _, p := range hw.Partitions(hw.ReadDisks()) {
			p := p
			if !isTarget(p) || strings.HasPrefix(p.Path, src.Path) || smallSystemPart(p) {
				continue
			}
			if bm := hw.BootMedium(); bm != "" && strings.HasPrefix(p.Path, bm) {
				continue
			}
			label := fmt.Sprintf("%-15s %9s  %-6s %s", p.Path, sys.HumanBytes(p.Size), p.FSType, partDesc(p))
			desc := "Трябва място: " + sys.HumanBytes(src.Size)
			if p.FSType == "vfat" && src.Size > 4*1000*1000*1000 {
				desc += "\n" + ui.WarnStyle.Render("FAT32 не може да държи файл над 4 GB — избери NTFS/exFAT/ext4 диск.")
			}
			items = append(items, ui.Item{Label: label, Desc: desc, Action: func() tea.Cmd {
				dir, err := mountPart(p, true)
				if err != nil {
					return ui.Result("Грешка", false, err.Error())
				}
				base := filepath.Join(dir, "spaseno-"+filepath.Base(src.Path)+"-"+time.Now().Format("20060102-1504"))
				img, mapf := base+".img", base+".map"
				return ui.Push(ui.NewConfirm("ddrescue", fmt.Sprintf("Ще копирам %s във файл:\n  %s\n\nМоже да отнеме много часове при повреден диск. "+
					"Ако спреш (Ctrl+C), после може да продължиш със същия .map файл.\n\nДискът-източник само се чете.", src.Title(), img), false,
					func() tea.Cmd {
						line := fmt.Sprintf("ddrescue -d -n %s %s %s && echo && echo 'Първо минаване готово, сега пробвам повредените места (3 пъти)...' && ddrescue -d -r3 %s %s %s; sync",
							ui.Q(src.Path), ui.Q(img), ui.Q(mapf), ui.Q(src.Path), ui.Q(img), ui.Q(mapf))
						return ui.ExecShell("ddrescue: "+src.Path+" -> "+img, line)
					}))
			}})
		}
		intro := "Избери външен диск, на който да запиша образа (включи го, ако не е):"
		if len(items) == 0 {
			intro += "\n\n" + ui.WarnStyle.Render("Няма подходящ диск. Включи външен диск и влез пак.")
		}
		return items, intro
	})
}

func ddrescueToDisk(src hw.Disk) ui.Screen {
	return diskPicker("ddrescue: целеви диск", "Избери диска, върху който да запиша копието. ВСИЧКО НА НЕГО ЩЕ БЪДЕ ИЗТРИТО:", true, func(dst hw.Disk) tea.Cmd {
		if dst.Path == src.Path {
			return ui.Result("Грешка", false, "Не може източникът и целта да са един и същ диск.")
		}
		if dst.Size < src.Size {
			return ui.Result("Грешка", false, fmt.Sprintf("Целевият диск (%s) е по-малък от източника (%s).", sys.HumanBytes(dst.Size), sys.HumanBytes(src.Size)))
		}
		msg := fmt.Sprintf("ОТ:  %s\nКЪМ: %s\n\nВСИЧКО НА %s ЩЕ БЪДЕ ИЗТРИТО ЗАВИНАГИ и заменено с копие на %s.", src.Title(), dst.Title(), dst.Path, src.Path)
		return ui.Push(ui.NewConfirm("Клониране", msg, true, func() tea.Cmd {
			mapf := "/tmp/ddrescue-" + filepath.Base(src.Path) + ".map"
			line := fmt.Sprintf("ddrescue -f -d -n %s %s %s && ddrescue -f -d -r3 %s %s %s; sync",
				ui.Q(src.Path), ui.Q(dst.Path), ui.Q(mapf), ui.Q(src.Path), ui.Q(dst.Path), ui.Q(mapf))
			return ui.ExecShell("Клониране "+src.Path+" -> "+dst.Path, line)
		}))
	})
}
