package app

import (
	"fmt"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

func repairMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Поправи NTFS дял (Windows)", Desc: "Когато Windows дял не се отваря или пише, че е \"dirty\"/повреден. Оправя основни грешки и казва на Windows да се провери сам при следващото пускане.",
			Action: func() tea.Cmd {
				return ui.Push(partPicker("Поправи NTFS", "Избери Windows дяла:", func(p hw.Disk) bool { return p.FSType == "ntfs" }, ntfsFix))
			}},
		{Label: "Ред на зареждане (UEFI)", Desc: "Показва от какво тръгва компютърът и позволява да сложиш Windows Boot Manager първи — помага, когато след Linux/флашка Windows не тръгва сам.",
			Action: func() tea.Cmd { return needTool("efibootmgr", func() tea.Cmd { return ui.Push(bootOrderMenu()) }) }},
		{Label: "Windows не тръгва — какво да правя", Desc: "Стъпка по стъпка: автоматична поправка, безопасен режим, поправка на зареждането от инсталационна флашка.",
			Action: func() tea.Cmd { return ui.Push(ui.Static("Windows не тръгва", winBootHelp)) }},
		{Label: "Син екран — какво значи кодът", Desc: "Най-честите кодове (CRITICAL_PROCESS_DIED, INACCESSIBLE_BOOT_DEVICE...) с обяснение и какво да пробваш.",
			Action: func() tea.Cmd { return ui.Push(ui.Static("Синият екран", bsodHelp)) }},
	}
	return ui.NewMenu("Поправка", "Поправки на файлове и зареждане. Преди всяка промяна ще те питам.", items)
}

func ntfsFix(p hw.Disk) tea.Cmd {
	if p.Mountpoint != "" {
		return ui.Result("Поправи NTFS", false, "Дялът е отворен в "+p.Mountpoint+". Първо \"Затвори всички дискове\" от Спасяване на данни.")
	}
	msg := "Ще пусна ntfsfix на " + p.Path + " (" + sys.HumanBytes(p.Size) + ").\n\n" +
		"Това оправя основни грешки и маркира дяла, така че Windows да пусне пълна проверка (chkdsk) при следващото стартиране.\n" +
		"Ако дискът е повреден физически (виж \"Здраве на дисковете\") — ПЪРВО копирай данните!"
	return ui.Push(ui.NewConfirm("Поправи NTFS", msg, false, func() tea.Cmd {
		return ui.Exec("ntfsfix "+p.Path, "ntfsfix", "-d", p.Path)
	}))
}

var bootEntryRe = regexp.MustCompile(`^Boot([0-9A-Fa-f]{4})(\*?)\s+(.*?)(\t|\s{2,}|$)`)

func bootOrderMenu() ui.Screen {
	return ui.NewLoadingMenu("Ред на зареждане", true, func() ([]ui.Item, string) {
		out, err := sys.RunQ("efibootmgr")
		if err != nil {
			return nil, "Не мога да прочета реда на зареждане (компютърът е в Legacy режим или няма достъп): " + err.Error()
		}
		order := ""
		var items []ui.Item
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "BootOrder:") {
				order = strings.TrimSpace(strings.TrimPrefix(line, "BootOrder:"))
			}
			m := bootEntryRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			num, active, name := m[1], m[2] == "*", strings.TrimSpace(m[3])
			label := num + "  " + name
			if !active {
				label += "  (изключен)"
			}
			items = append(items, ui.Item{Label: label, Desc: "Enter: сложи го ПЪРВИ в реда на зареждане.",
				Action: func() tea.Cmd { return setFirst(num, name, order) }})
		}
		intro := "Сегашен ред: " + order + "\nИзбери кое да е първо (обикновено \"Windows Boot Manager\"):"
		return items, intro
	})
}

func setFirst(num, name, order string) tea.Cmd {
	var rest []string
	for _, o := range strings.Split(order, ",") {
		if o = strings.TrimSpace(o); o != "" && !strings.EqualFold(o, num) {
			rest = append(rest, o)
		}
	}
	newOrder := strings.Join(append([]string{num}, rest...), ",")
	return ui.Push(ui.NewConfirm("Ред на зареждане", fmt.Sprintf("Да сложа \"%s\" първи?\nНов ред: %s\n\nМоже да се върне по същия начин или от BIOS.", name, newOrder), false,
		func() tea.Cmd {
			return ui.Async("Ред на зареждане", func() (bool, string) {
				ok, out := run("efibootmgr", "-o", newOrder)
				if !ok {
					return false, out
				}
				return true, "Готово. При следващото включване първо ще тръгне \"" + name + "\"."
			})
		}))
}

const winBootHelp = `Windows не тръгва? Пробвай в този ред:

1. ПРОВЕРИ ДИСКА. Тук: Диагностика > Здраве на дисковете. Ако дискът е в лошо състояние — първо копирай данните (Спасяване на данни), после поправяй.

2. АВТОМАТИЧНА ПОПРАВКА. Включи и изключи компютъра 3 пъти по време на логото на Windows (задръж бутона). Третия път Windows сам отваря "Автоматична поправка" > Разширени опции > Поправка при стартиране.

3. БЕЗОПАСЕН РЕЖИМ. Пак от Разширени опции > Настройки за стартиране > Рестартиране > 4. Оттам махни последната програма/драйвер, които си инсталирал.

4. ВРЪЩАНЕ НАЗАД. Разширени опции > Възстановяване на системата (ако има точки) или Деинсталиране на актуализации.

5. ПОПРАВКА НА ЗАРЕЖДАНЕТО (от инсталационна флашка на Windows):
   - Направи флашка с "Media Creation Tool" от microsoft.com на друг компютър.
   - Тръгни от нея > Поправи компютъра > Отстраняване на неизправности > Команден ред.
   - Напиши:   bootrec /scanos
               bootrec /rebuildbcd
   - При UEFI, ако не помогне: намери EFI дяла (diskpart > list vol — малкия FAT32), дай му буква и напиши:
               bcdboot C:\Windows /s S: /f UEFI
     (C: е Windows, S: е буквата на EFI дяла)

6. ПРОВЕРКА НА СИСТЕМНИТЕ ФАЙЛОВЕ (от същия команден ред):
               sfc /scannow /offbootdir=C:\ /offwindir=C:\Windows
               chkdsk C: /f

Ако нищо не помогне — спаси файловете с тази флашка и преинсталирай Windows.`

const bsodHelp = `Най-честите сини екрани и какво значат:

INACCESSIBLE_BOOT_DEVICE
  Windows не вижда диска си. Честа причина: сменен SATA режим в BIOS (AHCI/RAID) или нулиран BIOS. Върни режима, както беше. Друга причина: умиращ диск.

CRITICAL_PROCESS_DIED
  Повредени системни файлове или диск. Провери здравето на диска, после sfc /scannow.

MEMORY_MANAGEMENT / PAGE_FAULT_IN_NONPAGED_AREA / IRQL_NOT_LESS_OR_EQUAL
  Най-често RAM памет или драйвер. Пусни теста на RAM. Ако си включил XMP — изключи го и пробвай пак.

WHEA_UNCORRECTABLE_ERROR / MACHINE_CHECK_EXCEPTION
  Хардуерна грешка: прегряване, нестабилен овърклок/XMP, слабо захранване, понякога процесор. Пусни теста на процесора и гледай температурата.

VIDEO_TDR_FAILURE / VIDEO_SCHEDULER_INTERNAL_ERROR
  Видеокартата или драйверът ѝ. Преинсталирай драйвера (с DDU в безопасен режим), провери температурата на видеокартата.

KERNEL_DATA_INPAGE_ERROR / NTFS_FILE_SYSTEM
  Проблем при четене от диска. Почти винаги диск или кабел. Провери здравето на диска веднага.

DRIVER_POWER_STATE_FAILURE
  Драйвер не се събужда от сън. Обнови драйверите, изключи "бързо стартиране".

SYSTEM_SERVICE_EXCEPTION
  Драйвер или антивирусна програма. Спомни си какво е инсталирано наскоро.

Кодът се вижда и на снимката на синия екран (QR кода води към сайта на Microsoft).`
