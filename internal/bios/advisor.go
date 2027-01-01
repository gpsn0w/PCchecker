package bios

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/sys"
)

// Level е "светофарът" на една проверка.
type Level int

const (
	OK Level = iota
	Info
	Warn
	Bad
)

// Finding е резултат от една проверка.
type Finding struct {
	Level   Level
	Title   string // кратко: "Скорост на RAM"
	Found   string // какво видяхме
	Explain string // какво значи, с прости думи
	Fix     string // какво да направиш
	Where   string // къде е в BIOS
}

// Context са данните, от които зависят проверките (за да могат да се тестват).
type Context struct {
	CPU    hw.CPU
	Mem    hw.Memory
	Board  hw.Board
	PCI    []hw.PCIDevice
	Temps  []hw.Temp
	Vendor string
	Laptop bool
	Now    time.Time
}

// Gather събира данните от истинската машина.
func Gather() Context {
	b := hw.ReadBoard()
	return Context{
		CPU:    hw.ReadCPU(),
		Mem:    hw.ReadMemory(),
		Board:  b,
		PCI:    hw.ReadPCI(),
		Temps:  hw.ReadTemps(),
		Vendor: b.Vendor(),
		Laptop: b.IsLaptop(),
		Now:    time.Now(),
	}
}

// Check пуска всички проверки.
func Check(c Context) []Finding {
	var f []Finding
	f = append(f, checkBootMode(c))
	f = append(f, checkSecureBoot(c))
	f = append(f, checkTPM(c))
	f = append(f, checkVirt(c))
	f = append(f, checkRAMSpeed(c)...)
	f = append(f, checkRAMChannels(c)...)
	f = append(f, checkSATA(c)...)
	f = append(f, checkNVMeLink()...)
	f = append(f, checkBIOSAge(c)...)
	f = append(f, checkTemp(c)...)
	f = append(f, checkBattery()...)
	f = append(f, checkWin11(c))
	return f
}

func isUEFI() bool { return sys.Exists("/sys/firmware/efi") }

func checkBootMode(c Context) Finding {
	if isUEFI() {
		return Finding{Level: OK, Title: "Режим на зареждане",
			Found:   "UEFI (модерният режим)",
			Explain: "Компютърът се зарежда по съвременния начин. Така трябва да е за Windows 10/11."}
	}
	return Finding{Level: Warn, Title: "Режим на зареждане",
		Found: "Legacy / CSM (старият режим)",
		Explain: "Компютърът се зарежда по стария начин (като преди 2012 г.). Windows 11 иска UEFI, " +
			"а Secure Boot не работи в този режим. При много стари компютри (преди ~2011 г.) друг режим няма и това е нормално.",
		Fix: "Внимание: ако Windows вече е инсталиран в Legacy режим, след смяната няма да тръгне! " +
			"Първо в Windows пусни \"mbr2gpt /convert /allowFullOS\" от администраторски команден ред, чак после смени режима в BIOS.",
		Where: Where(SetBootMode, c.Vendor, false)}
}

// SecureBootState чете EFI променливата SecureBoot: 1 = вкл., 0 = изкл., -1 = не се знае.
func SecureBootState() int {
	m, _ := filepath.Glob("/sys/firmware/efi/efivars/SecureBoot-*")
	if len(m) == 0 {
		return -1
	}
	b, err := os.ReadFile(m[0])
	if err != nil || len(b) < 5 {
		return -1
	}
	return int(b[4])
}

func setupMode() bool {
	m, _ := filepath.Glob("/sys/firmware/efi/efivars/SetupMode-*")
	if len(m) == 0 {
		return false
	}
	b, err := os.ReadFile(m[0])
	return err == nil && len(b) >= 5 && b[4] == 1
}

func checkSecureBoot(c Context) Finding {
	if !isUEFI() {
		return Finding{Level: Info, Title: "Secure Boot", Found: "няма (компютърът е в Legacy режим)",
			Explain: "Secure Boot работи само в UEFI режим."}
	}
	switch SecureBootState() {
	case 1:
		return Finding{Level: OK, Title: "Secure Boot", Found: "включен",
			Explain: "Защитата при зареждане е включена — пречи на вируси да се скрият в зареждането на Windows."}
	case 0:
		fi := Finding{Level: Warn, Title: "Secure Boot", Found: "изключен",
			Explain: "Защитата при зареждане е изключена. Windows работи и без нея, но Windows 11 и някои игри " +
				"(Valorant, Battlefield 6, Call of Duty) я изискват.",
			Fix:   "Включи Secure Boot от BIOS. Ако е сиво/не дава — първо изключи CSM/Legacy и запиши фабричните ключове (Install default keys).",
			Where: Where(SetSecureBoot, c.Vendor, c.Laptop)}
		if setupMode() {
			fi.Found = "изключен (ключовете са изтрити — Setup Mode)"
			fi.Fix = "В BIOS избери \"Install default Secure Boot keys\" / \"Restore Factory Keys\", после включи Secure Boot."
		}
		return fi
	}
	return Finding{Level: Info, Title: "Secure Boot", Found: "не може да се прочете"}
}

func checkTPM(c Context) Finding {
	if !sys.Exists("/sys/class/tpm/tpm0") {
		return Finding{Level: Warn, Title: "TPM (чип за сигурност)", Found: "не е открит",
			Explain: "TPM е малък чип (или функция в процесора), който пази ключове за BitLocker и Windows Hello. " +
				"Windows 11 иска TPM 2.0. Почти всички компютри от 2017 г. насам го имат, но често е изключен в BIOS.",
			Fix:   "Включи TPM в BIOS. При Intel се казва PTT, при AMD — fTPM.",
			Where: Where(SetTPM, c.Vendor, c.Laptop)}
	}
	ver := sys.Read("/sys/class/tpm/tpm0/tpm_version_major")
	if ver == "2" {
		return Finding{Level: OK, Title: "TPM (чип за сигурност)", Found: "TPM 2.0 — включен",
			Explain: "Има TPM 2.0, както иска Windows 11."}
	}
	if ver == "1" {
		return Finding{Level: Warn, Title: "TPM (чип за сигурност)", Found: "TPM 1.2 (стар)",
			Explain: "Има TPM, но е старата версия 1.2. Windows 11 иска 2.0. При някои модели (Dell, HP, Lenovo) " +
				"производителят дава обновяване на TPM фърмуера до 2.0 — провери сайта за поддръжка на модела.",
			Where: Where(SetTPM, c.Vendor, c.Laptop)}
	}
	return Finding{Level: OK, Title: "TPM (чип за сигурност)", Found: "има TPM"}
}

// VirtState: 1 = вкл., 0 = изключена от BIOS, 2 = не се поддържа, -1 = не се знае.
func VirtState(c hw.CPU, klog string) int {
	if strings.Contains(klog, "disabled by BIOS") || strings.Contains(klog, "disabled by bios") {
		return 0
	}
	flag := "vmx"
	if c.IsAMD() {
		flag = "svm"
	}
	if len(c.Flags) == 0 {
		return -1
	}
	if c.Flags[flag] {
		return 1
	}
	// При Intel ядрото маха флага vmx, когато BIOS-ът я е изключил.
	if c.IsIntel() {
		return 0
	}
	return 2
}

func checkVirt(c Context) Finding {
	name := "VT-x"
	if c.CPU.IsAMD() {
		name = "AMD-V (SVM)"
	}
	switch VirtState(c.CPU, hw.KernelLog()) {
	case 1:
		return Finding{Level: OK, Title: "Виртуализация (" + name + ")", Found: "включена",
			Explain: "Работят виртуални машини, WSL, Android емулатори (BlueStacks), Docker."}
	case 0:
		return Finding{Level: Info, Title: "Виртуализация (" + name + ")", Found: "изключена от BIOS (или процесорът я няма)",
			Explain: "Трябва ти само ако ползваш виртуални машини, WSL, Android емулатори или Docker. Иначе не пречи.",
			Fix:     "Ако ти трябва — включи я от BIOS. Безопасно е, нищо не се чупи.",
			Where:   Where(SetVirt, c.Vendor, c.Laptop)}
	case 2:
		return Finding{Level: Info, Title: "Виртуализация", Found: "процесорът не я поддържа"}
	}
	return Finding{Level: Info, Title: "Виртуализация (" + name + ")", Found: "не може да се определи със сигурност"}
}

func checkRAMSpeed(c Context) []Finding {
	if c.Mem.NoDMI {
		return []Finding{{Level: Info, Title: "Скорост на RAM", Found: "не може да се прочете (няма достъп до BIOS таблиците)"}}
	}
	inst := c.Mem.Installed()
	if len(inst) == 0 {
		return nil
	}
	var slow []string
	rated, cur := 0, 0
	for _, d := range inst {
		if d.ConfiguredMT == 0 || d.RatedMT == 0 {
			continue
		}
		if d.RatedMT > rated {
			rated = d.RatedMT
		}
		if cur == 0 || d.ConfiguredMT < cur {
			cur = d.ConfiguredMT
		}
		if float64(d.ConfiguredMT) < float64(d.RatedMT)*0.92 {
			slow = append(slow, fmt.Sprintf("%s: работи на %d, може %d (по %s)", orSlot(d.Locator), d.ConfiguredMT, d.RatedMT, d.RatedFrom))
		}
	}
	if cur == 0 {
		return []Finding{{Level: Info, Title: "Скорост на RAM", Found: "BIOS-ът не казва скоростта"}}
	}
	if len(slow) == 0 {
		return []Finding{{Level: OK, Title: "Скорост на RAM", Found: fmt.Sprintf("%d MT/s — работи на пълна скорост", cur),
			Explain: "Паметта работи на скоростта, за която е направена."}}
	}
	f := Finding{Level: Warn, Title: "Скорост на RAM", Found: strings.Join(slow, "; "),
		Explain: "RAM-ът ти работи по-бавно, отколкото може. Това е НОРМАЛНО по подразбиране — дъската пуска паметта " +
			"на безопасна скорост, докато не включиш профила XMP (Intel) / DOCP или EXPO (AMD). " +
			"С включен профил игрите и програмите стават по-бързи (обикновено 5–15%).",
		Fix: "Включи XMP/DOCP/EXPO от BIOS и запиши (F10). Ако компютърът след това не тръгне или забива — " +
			"изчакай, дъската сама ще се върне назад след 2–3 опита; ако не — извади батерийката на дъската за 1 минута (нулиране на BIOS).",
		Where: Where(SetXMP, c.Vendor, c.Laptop)}
	if c.Laptop {
		f.Level = Info
		f.Fix = "При лаптопите обикновено няма как да се смени — скоростта е ограничена от процесора."
	}
	if c.CPU.IsIntel() && isLockedIntelMem(c.Board) {
		f.Level = Info
		f.Fix = "Дъната с Intel чипсет H/B (напр. H410, B460, H510) понякога не позволяват по-висока скорост от тази на процесора. Провери дали в BIOS има XMP."
	}
	return []Finding{f}
}

func isLockedIntelMem(b hw.Board) bool {
	n := strings.ToUpper(b.BoardName)
	for _, p := range []string{"H310", "B360", "H370", "H410", "B460", "H470", "H510"} {
		if strings.Contains(n, p) {
			return true
		}
	}
	return false
}

func orSlot(s string) string {
	if s == "" {
		return "модул"
	}
	return s
}

func checkRAMChannels(c Context) []Finding {
	inst := c.Mem.Installed()
	if c.Mem.NoDMI || len(inst) == 0 {
		return nil
	}
	if len(inst) == 1 {
		if c.Mem.SlotCount <= 1 {
			return nil
		}
		return []Finding{{Level: Info, Title: "Двуканален режим на RAM", Found: "има само 1 модул",
			Explain: "С един модул паметта работи в едноканален режим — около 2 пъти по-малко пропускливост. " +
				"Особено се усеща при вградена видеокарта (без отделна видеокарта) и в игри.",
			Fix: "Ако искаш повече бързина — добави втори ЕДНАКЪВ модул (същия размер и скорост)."}}
	}
	ch := map[string]int{}
	for _, d := range inst {
		ch[d.Channel()]++
	}
	if ch["A"] >= 2 && ch["B"] == 0 || ch["B"] >= 2 && ch["A"] == 0 {
		return []Finding{{Level: Warn, Title: "Двуканален режим на RAM", Found: "модулите са в слотове на един и същ канал",
			Explain: "Двата модула са сложени в грешните слотове и паметта вероятно работи в едноканален режим (по-бавно).",
			Fix: "Спри компютъра и премести модулите в слотове A2 и B2 (обикновено 2-ри и 4-ти слот, броено от процесора). " +
				"Точните слотове пишат в упътването на дъската или на самата платка."}}
	}
	return []Finding{{Level: OK, Title: "Двуканален режим на RAM", Found: fmt.Sprintf("%d модула", len(inst)),
		Explain: "Модулите са повече от един — паметта работи в двуканален режим (ако слотовете са правилни)."}}
}

func checkSATA(c Context) []Finding {
	for _, d := range c.PCI {
		if strings.Contains(d.Class, "RAID") && strings.Contains(d.Vendor, "Intel") {
			return []Finding{{Level: Warn, Title: "Режим на дисковете (SATA)", Found: "Intel RST / RAID",
				Explain: "Дисковете са в режим Intel RST (RAID). Windows работи така, но тази флашка (и Linux) " +
					"може да не вижда вътрешния диск. Много лаптопи идват така от фабрика.",
				Fix: "НЕ сменяй на AHCI просто така — Windows няма да тръгне (син екран INACCESSIBLE_BOOT_DEVICE)! " +
					"Правилният ред: в Windows пусни команден ред като администратор > \"bcdedit /set {current} safeboot minimal\" > " +
					"рестарт > в BIOS смени на AHCI > Windows тръгва в безопасен режим > пак команден ред > " +
					"\"bcdedit /deletevalue {current} safeboot\" > рестарт.",
				Where: Where(SetSATA, c.Vendor, c.Laptop)}}
		}
	}
	for _, d := range c.PCI {
		if strings.Contains(d.Class, "SATA") && strings.Contains(d.Name, "IDE") {
			return []Finding{{Level: Info, Title: "Режим на дисковете (SATA)", Found: "IDE (стар режим)",
				Explain: "Дисковете са в стария IDE режим — по-бавно, особено за SSD.",
				Fix:     "Смени на AHCI по същия безопасен ред като при RAID (виж ръководството).",
				Where:   Where(SetSATA, c.Vendor, c.Laptop)}}
		}
	}
	return []Finding{{Level: OK, Title: "Режим на дисковете (SATA)", Found: "AHCI / нормален",
		Explain: "Дисковете работят в правилния режим."}}
}

func checkNVMeLink() []Finding {
	var out []Finding
	devs, _ := filepath.Glob("/sys/class/nvme/nvme*")
	for _, d := range devs {
		dev := filepath.Join(d, "device")
		cur := sys.Read(filepath.Join(dev, "current_link_speed"))
		max := sys.Read(filepath.Join(dev, "max_link_speed"))
		cw := sys.Read(filepath.Join(dev, "current_link_width"))
		mw := sys.Read(filepath.Join(dev, "max_link_width"))
		if cur == "" || max == "" {
			continue
		}
		model := sys.Read(filepath.Join(d, "model"))
		if linkGT(cur) < linkGT(max) || (cw != "" && mw != "" && cw < mw) {
			out = append(out, Finding{Level: Warn, Title: "NVMe диск " + model,
				Found: fmt.Sprintf("работи на %s x%s, а може %s x%s", pcieGen(cur), cw, pcieGen(max), mw),
				Explain: "Дискът е сложен в слот, който е по-бавен от него (или слотът е ограничен от чипсета). " +
					"Понякога е нормално при пестене на енергия — провери пак под натоварване.",
				Fix: "Ако дъската има няколко M.2 слота — сложи го в този най-близо до процесора (обикновено горния, M2_1)."})
		}
	}
	return out
}

func linkGT(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func pcieGen(s string) string {
	switch g := linkGT(s); {
	case g >= 60:
		return "PCIe 6.0"
	case g >= 30:
		return "PCIe 5.0"
	case g >= 15:
		return "PCIe 4.0"
	case g >= 7.5:
		return "PCIe 3.0"
	case g >= 4.5:
		return "PCIe 2.0"
	case g > 0:
		return "PCIe 1.0"
	}
	return s
}

func checkBIOSAge(c Context) []Finding {
	t, ok := c.Board.BIOSTime()
	if !ok {
		return nil
	}
	years := c.Now.Sub(t).Hours() / 24 / 365
	found := fmt.Sprintf("версия %s от %s", orQ(c.Board.BIOSVersion), t.Format("02.01.2006"))
	if years < 3 {
		return []Finding{{Level: OK, Title: "Версия на BIOS", Found: found}}
	}
	return []Finding{{Level: Info, Title: "Версия на BIOS", Found: found + fmt.Sprintf(" (на %.0f години)", years),
		Explain: "BIOS-ът е стар. Новите версии оправят грешки, сигурност и съвместимост (напр. с нови процесори и RAM). " +
			"Ако компютърът работи добре, НЕ е задължително да го обновяваш.",
		Fix: "Ако решиш: изтегли BIOS само от официалния сайт на " + orQ(c.Vendor) + " за ТОЧНИЯ модел (" +
			c.Board.Name() + "). По време на обновяване НЕ изключвай тока (лаптопът — на зарядно)."}}
}

func orQ(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

func checkTemp(c Context) []Finding {
	t := hw.CPUTempMax(c.Temps)
	if t < 0 {
		return nil
	}
	switch {
	case t >= 85:
		return []Finding{{Level: Bad, Title: "Температура на процесора", Found: fmt.Sprintf("%.0f°C без натоварване", t),
			Explain: "Процесорът е много горещ, а сега почти не работи. Вероятно охлаждането е запушено с прах " +
				"или термопастата е изсъхнала. Компютърът ще се бави и може да се изключва сам.",
			Fix: "Почисти вентилатора и радиатора от прах (със сгъстен въздух), смени термопастата. При лаптоп — почистване в сервиз."}}
	case t >= 65:
		return []Finding{{Level: Warn, Title: "Температура на процесора", Found: fmt.Sprintf("%.0f°C без натоварване", t),
			Explain: "Малко висока температура за спокойна работа (нормално е 30–55°C).",
			Fix:     "Провери дали вентилаторът се върти и дали няма прах. Пусни \"Тест на процесора\" от Диагностика, за да видиш под натоварване."}}
	}
	return []Finding{{Level: OK, Title: "Температура на процесора", Found: fmt.Sprintf("%.0f°C", t), Explain: "Нормална температура."}}
}

func checkBattery() []Finding {
	var out []Finding
	bats, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	for _, b := range bats {
		full := sys.ReadInt(filepath.Join(b, "energy_full"))
		design := sys.ReadInt(filepath.Join(b, "energy_full_design"))
		if full <= 0 || design <= 0 {
			full = sys.ReadInt(filepath.Join(b, "charge_full"))
			design = sys.ReadInt(filepath.Join(b, "charge_full_design"))
		}
		if full <= 0 || design <= 0 {
			continue
		}
		pct := float64(full) / float64(design) * 100
		cycles := sys.ReadInt(filepath.Join(b, "cycle_count"))
		found := fmt.Sprintf("здраве %.0f%% от новата", pct)
		if cycles > 0 {
			found += fmt.Sprintf(", %d цикъла", cycles)
		}
		f := Finding{Level: OK, Title: "Батерия", Found: found}
		switch {
		case pct < 50:
			f.Level = Bad
			f.Explain = "Батерията е силно износена — държи по-малко от половината от новото."
			f.Fix = "Смени батерията."
		case pct < 75:
			f.Level = Warn
			f.Explain = "Батерията е износена, но още става."
		}
		out = append(out, f)
	}
	return out
}

func checkWin11(c Context) Finding {
	var miss []string
	if !isUEFI() {
		miss = append(miss, "UEFI режим")
	}
	if !sys.Exists("/sys/class/tpm/tpm0") || sys.Read("/sys/class/tpm/tpm0/tpm_version_major") == "1" {
		miss = append(miss, "TPM 2.0")
	}
	if c.Mem.TotalKB > 0 && c.Mem.TotalKB < 3900*1024 {
		miss = append(miss, "поне 4 GB RAM")
	}
	if len(c.CPU.Flags) > 0 && (!c.CPU.Flags["sse4_2"] || !c.CPU.Flags["popcnt"]) {
		miss = append(miss, "процесор с SSE4.2/POPCNT")
	}
	if len(miss) == 0 {
		return Finding{Level: OK, Title: "Готовност за Windows 11", Found: "хардуерът става",
			Explain: "UEFI, TPM 2.0 и процесорът са наред. (Microsoft поддържа официално Intel 8-мо поколение+ и AMD Ryzen 2000+; " +
				"по-старите работят, но инсталацията иска заобикаляне.)"}
	}
	return Finding{Level: Warn, Title: "Готовност за Windows 11", Found: "липсва: " + strings.Join(miss, ", "),
		Explain: "Някои от изискванията не са изпълнени. Често е само изключена настройка в BIOS (TPM, UEFI) — виж горните проверки."}
}
