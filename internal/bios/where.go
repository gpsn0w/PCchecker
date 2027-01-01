// Package bios проверява настройките на BIOS/UEFI и ги обяснява на прост български.
package bios

// Setting е настройка, за която показваме "къде се намира".
type Setting int

const (
	SetXMP Setting = iota
	SetVirt
	SetTPM
	SetSecureBoot
	SetSATA
	SetBootMode
)

// where дава приблизителното място на настройката при различните марки.
// Менютата се различават между моделите, затова пишем "обикновено".
var where = map[Setting]map[string]string{
	SetXMP: {
		"ASUS":     "натисни F7 (Advanced Mode) > Ai Tweaker > Ai Overclock Tuner > XMP I (или DOCP/EXPO при AMD)",
		"MSI":      "на главния екран има бутон A-XMP / EXPO горе вляво > включи Profile 1",
		"Gigabyte": "Tweaker > Extreme Memory Profile (X.M.P.) > Profile 1",
		"ASRock":   "OC Tweaker > DRAM Configuration > Load XMP Setting > XMP 2.0 Profile 1",
		"Biostar":  "O.N.E. > Memory Profile > XMP",
		"*":        "търси меню Memory / DRAM / Overclocking / Tweaker и настройка XMP, DOCP, EXPO или \"Memory Profile\". Избери Profile 1",
		"laptop":   "при лаптопите тази настройка почти никога я няма — RAM-ът работи на скоростта, която позволява процесорът, и това е нормално",
	},
	SetVirt: {
		"ASUS":     "Advanced > CPU Configuration > Intel Virtualization Technology (или SVM Mode при AMD) > Enabled",
		"MSI":      "OC > Advanced CPU Configuration > Intel Virtualization Tech / SVM Mode > Enabled",
		"Gigabyte": "Tweaker > Advanced CPU Settings > VT-d / SVM Mode > Enabled",
		"ASRock":   "Advanced > CPU Configuration > Intel Virtualization Technology / SVM Mode > Enabled",
		"Lenovo":   "Security > Virtualization > Intel Virtualization Technology > Enabled (при някои: Configuration > Intel VT)",
		"HP":       "Advanced > System Options > Virtualization Technology (VTx) > отметни",
		"Dell":     "Virtualization Support > Virtualization > Enable Intel Virtualization Technology",
		"Acer":     "Configuration (или Advanced) > Intel VTX / AMD-V > Enabled",
		"*":        "търси меню Advanced / CPU Configuration и настройка Virtualization, VT-x, Intel VT или SVM Mode > Enabled",
	},
	SetTPM: {
		"ASUS":     "Advanced > PCH-FW Configuration > PTT > Enable (Intel) или Advanced > AMD fTPM configuration > Firmware TPM (AMD)",
		"MSI":      "Settings > Security > Trusted Computing > Security Device Support > Enable; AMD fTPM/PTT switch > Firmware TPM",
		"Gigabyte": "Settings > Miscellaneous > Intel Platform Trust Technology (PTT) или AMD CPU fTPM > Enabled",
		"ASRock":   "Security > Intel PTT / AMD fTPM switch > Enabled",
		"Lenovo":   "Security > Security Chip > Enabled (тип TPM 2.0)",
		"HP":       "Security > TPM Embedded Security > TPM Device > Available, TPM State > Enabled",
		"Dell":     "Security > TPM 2.0 Security > TPM On",
		"*":        "търси меню Security / Trusted Computing и настройка TPM, PTT (Intel) или fTPM (AMD) > Enabled",
	},
	SetSecureBoot: {
		"ASUS":     "Boot > Secure Boot > OS Type > Windows UEFI mode (ако е сиво: Key Management > Install Default Secure Boot keys)",
		"MSI":      "Settings > Security > Secure Boot > Enabled",
		"Gigabyte": "Boot > Secure Boot > Secure Boot Enable > Enabled (първо трябва CSM Support > Disabled)",
		"ASRock":   "Security > Secure Boot > Enabled (ако пита — Install Default Keys)",
		"Lenovo":   "Security > Secure Boot > Enabled",
		"HP":       "Advanced > Secure Boot Configuration > Secure Boot > отметни",
		"Dell":     "Boot Configuration > Secure Boot > Enable Secure Boot",
		"Acer":     "Boot > Secure Boot > Enabled (първо трябва да зададеш Supervisor парола в Security)",
		"*":        "търси меню Boot или Security > Secure Boot > Enabled. Ако не дава — първо изключи CSM/Legacy",
	},
	SetSATA: {
		"ASUS":     "Advanced > PCH Storage Configuration > SATA Mode Selection > AHCI",
		"MSI":      "Settings > Advanced > Integrated Peripherals > SATA Mode > AHCI Mode",
		"Gigabyte": "Settings > IO Ports > SATA And RST Configuration > SATA Mode Selection > AHCI",
		"Lenovo":   "Configuration > Storage > Controller mode > AHCI",
		"HP":       "Advanced > System Options > SATA Emulation / Storage > AHCI",
		"Dell":     "Storage > SATA/NVMe Operation > AHCI/NVMe",
		"Acer":     "Main > SATA Mode > AHCI (понякога се показва след Ctrl+S)",
		"*":        "търси меню Storage / SATA Configuration > SATA Mode > AHCI",
	},
	SetBootMode: {
		"ASUS":     "Boot > CSM (Compatibility Support Module) > Launch CSM > Disabled",
		"MSI":      "Settings > Advanced > Windows OS Configuration > BIOS UEFI/CSM Mode > UEFI",
		"Gigabyte": "Boot > CSM Support > Disabled",
		"Lenovo":   "Startup > UEFI/Legacy Boot > UEFI Only",
		"HP":       "Advanced > Boot Options > Legacy Support > махни отметката",
		"Dell":     "Boot Configuration > Boot List Option > UEFI (Enable Legacy Option ROMs > изключи)",
		"*":        "търси CSM, Legacy или Boot Mode и избери UEFI (Disabled за CSM)",
	},
}

// Where връща къде е настройката за дадената марка.
func Where(s Setting, vendor string, laptop bool) string {
	m := where[s]
	if laptop {
		if v, ok := m["laptop"]; ok {
			return v
		}
	}
	if v, ok := m[vendor]; ok {
		return v + "  (точното място може леко да се различава при твоя модел)"
	}
	return m["*"]
}

// Key е клавиш за влизане в BIOS / меню за зареждане.
type Key struct {
	Vendor string
	BIOS   string
	Boot   string
	Note   string
}

// Keys е таблицата с клавиши по марки.
var Keys = []Key{
	{"ASUS", "Del или F2", "F8 (лаптоп: Esc)", ""},
	{"MSI", "Del", "F11", ""},
	{"Gigabyte", "Del", "F12", ""},
	{"ASRock", "F2 или Del", "F11", ""},
	{"Biostar", "Del", "F9", ""},
	{"Lenovo", "F1 (настолни) / F2 (лаптопи)", "F12", "при лаптопите: Fn+F2; при някои има малко копче с извита стрелка до захранването"},
	{"HP", "F10 (или Esc и после F10)", "F9 (или Esc)", ""},
	{"Dell", "F2", "F12", ""},
	{"Acer", "F2 или Del", "F12", "менюто с F12 трябва първо да се включи в BIOS > Main > F12 Boot Menu"},
	{"Toshiba", "F2 или Esc", "F12", ""},
	{"Samsung", "F2", "Esc или F10", ""},
	{"Fujitsu", "F2", "F12", ""},
	{"Huawei", "F2", "F12", ""},
	{"Microsoft", "задръж Volume Up и натисни захранването", "задръж Volume Down", "Surface"},
	{"Intel", "F2", "F10", "Intel NUC"},
}

// KeyFor връща реда от таблицата за дадената марка (или празен).
func KeyFor(vendor string) (Key, bool) {
	for _, k := range Keys {
		if k.Vendor == vendor {
			return k, true
		}
	}
	return Key{}, false
}
