package hw

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gpsn0w/pcchecker/internal/sys"
)

// Board е дънната платка, BIOS и самата машина.
type Board struct {
	SysVendor   string
	Product     string
	Version     string
	BoardVendor string
	BoardName   string
	BIOSVendor  string
	BIOSVersion string
	BIOSDate    string
	ChassisType string
	Serial      string
}

const dmiDir = "/sys/class/dmi/id/"

// ReadBoard чете /sys/class/dmi/id (серийният номер иска root).
func ReadBoard() Board {
	r := func(n string) string { return cleanDMI(sys.Read(dmiDir + n)) }
	b := Board{
		SysVendor:   r("sys_vendor"),
		Product:     r("product_name"),
		Version:     r("product_version"),
		BoardVendor: r("board_vendor"),
		BoardName:   r("board_name"),
		BIOSVendor:  r("bios_vendor"),
		BIOSVersion: r("bios_version"),
		BIOSDate:    r("bios_date"),
		Serial:      r("product_serial"),
	}
	b.ChassisType = chassisName(sys.Read(dmiDir + "chassis_type"))
	return b
}

// Name е кратко име на компютъра за заглавието.
func (b Board) Name() string {
	v := b.SysVendor
	p := b.Product
	if b.SysVendor == "LENOVO" && b.Version != "" { // Lenovo слага истинското име във version
		p = b.Version
	}
	if p == "" || p == "System Product Name" {
		if b.BoardName != "" {
			return strings.TrimSpace(b.BoardVendor + " " + b.BoardName)
		}
		return "Непознат компютър"
	}
	if strings.HasPrefix(strings.ToUpper(p), strings.ToUpper(v)) {
		return p
	}
	return strings.TrimSpace(prettyVendor(v) + " " + p)
}

// Vendor връща производителя (на машината или платката), нормализиран.
func (b Board) Vendor() string {
	if v := prettyVendor(b.SysVendor); v != "" && !strings.Contains(strings.ToLower(v), "filled") {
		return v
	}
	return prettyVendor(b.BoardVendor)
}

func prettyVendor(v string) string {
	l := strings.ToLower(v)
	switch {
	case strings.Contains(l, "asustek"), l == "asus":
		return "ASUS"
	case strings.Contains(l, "micro-star"), l == "msi":
		return "MSI"
	case strings.Contains(l, "gigabyte"):
		return "Gigabyte"
	case strings.Contains(l, "asrock"):
		return "ASRock"
	case l == "lenovo":
		return "Lenovo"
	case strings.Contains(l, "hewlett"), l == "hp":
		return "HP"
	case strings.Contains(l, "dell"):
		return "Dell"
	case strings.Contains(l, "acer"):
		return "Acer"
	case strings.Contains(l, "toshiba"), strings.Contains(l, "dynabook"):
		return "Toshiba"
	case strings.Contains(l, "samsung"):
		return "Samsung"
	case strings.Contains(l, "fujitsu"):
		return "Fujitsu"
	case strings.Contains(l, "apple"):
		return "Apple"
	case strings.Contains(l, "huawei"):
		return "Huawei"
	case strings.Contains(l, "microsoft"):
		return "Microsoft"
	case strings.Contains(l, "biostar"):
		return "Biostar"
	case strings.Contains(l, "intel"):
		return "Intel"
	}
	return v
}

func chassisName(code string) string {
	switch code {
	case "3", "4", "5", "6", "7", "15", "16", "35", "36":
		return "настолен"
	case "8", "9", "10", "14":
		return "лаптоп"
	case "31", "32":
		return "лаптоп (2-в-1)"
	case "30":
		return "таблет"
	case "13":
		return "всичко-в-едно"
	case "17", "23", "28", "29":
		return "сървър"
	}
	return ""
}

// IsLaptop казва дали е лаптоп (по кутията или по наличие на батерия).
func (b Board) IsLaptop() bool {
	if strings.HasPrefix(b.ChassisType, "лаптоп") || b.ChassisType == "таблет" {
		return true
	}
	return sys.Exists("/sys/class/power_supply/BAT0") || sys.Exists("/sys/class/power_supply/BAT1")
}

// BIOSTime разчита датата на BIOS-а (формат MM/DD/YYYY).
func (b Board) BIOSTime() (time.Time, bool) {
	t, err := time.Parse("01/02/2006", b.BIOSDate)
	return t, err == nil
}

// GPU е видеокарта.
type GPU struct {
	Name   string
	Vendor string
	Driver string
	Slot   string
}

// ReadGPUs чете видеокартите чрез lspci.
func ReadGPUs() []GPU {
	out, err := sys.RunQ("lspci", "-mm", "-k")
	if err != nil {
		return nil
	}
	var gpus []GPU
	var cur *GPU
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			cur = nil
			f := splitQuoted(line)
			if len(f) >= 4 && (strings.Contains(f[1], "VGA") || strings.Contains(f[1], "3D") || strings.Contains(f[1], "Display")) {
				gpus = append(gpus, GPU{Slot: f[0], Vendor: shortGPUVendor(f[2]), Name: f[3]})
				cur = &gpus[len(gpus)-1]
			}
			continue
		}
		if cur != nil {
			l := strings.TrimSpace(line)
			if strings.HasPrefix(l, "Driver:") {
				cur.Driver = strings.TrimSpace(strings.TrimPrefix(l, "Driver:"))
			}
		}
	}
	return gpus
}

func shortGPUVendor(v string) string {
	l := strings.ToLower(v)
	switch {
	case strings.Contains(l, "nvidia"):
		return "NVIDIA"
	case strings.Contains(l, "amd"), strings.Contains(l, "ati"):
		return "AMD"
	case strings.Contains(l, "intel"):
		return "Intel"
	}
	return v
}

// splitQuoted разделя ред от "lspci -mm": slot "class" "vendor" "device" ...
func splitQuoted(s string) []string {
	var out []string
	var b strings.Builder
	inQ := false
	for _, r := range s {
		switch {
		case r == '"':
			inQ = !inQ
			if !inQ {
				out = append(out, b.String())
				b.Reset()
			}
		case r == ' ' && !inQ:
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

// PCIDevice е ред от lspci (за проверки като RAID режим).
type PCIDevice struct {
	Class  string
	Vendor string
	Name   string
}

// ReadPCI връща всички PCI устройства.
func ReadPCI() []PCIDevice {
	out, err := sys.RunQ("lspci", "-mm")
	if err != nil {
		return nil
	}
	var res []PCIDevice
	for _, line := range strings.Split(out, "\n") {
		f := splitQuoted(line)
		if len(f) >= 4 {
			res = append(res, PCIDevice{Class: f[1], Vendor: f[2], Name: f[3]})
		}
	}
	return res
}

// Disk е физически диск с дяловете му.
type Disk struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Type       string `json:"type"`
	Model      string `json:"model"`
	Serial     string `json:"serial"`
	Tran       string `json:"tran"`
	Rota       bool   `json:"rota"`
	RM         bool   `json:"rm"`
	FSType     string `json:"fstype"`
	Label      string `json:"label"`
	PartLabel  string `json:"partlabel"`
	Mountpoint string `json:"mountpoint"`
	Children   []Disk `json:"children"`
}

// Kind е човешко описание на вида диск.
func (d Disk) Kind() string {
	switch {
	case d.Tran == "nvme" || strings.HasPrefix(d.Name, "nvme"):
		return "NVMe SSD"
	case d.Tran == "usb":
		return "USB"
	case strings.HasPrefix(d.Name, "mmcblk"):
		return "карта/eMMC"
	case d.Rota:
		return "твърд диск (HDD)"
	}
	return "SSD"
}

// Title е кратко описание: "/dev/sda  Samsung 870 EVO  500 GB  SSD".
func (d Disk) Title() string {
	m := strings.TrimSpace(d.Model)
	if m == "" {
		m = "без име"
	}
	return d.Path + "  " + m + "  " + sys.HumanBytes(d.Size) + "  " + d.Kind()
}

// ReadDisks връща физическите дискове (без loop, cdrom, zram).
func ReadDisks() []Disk {
	out, err := sys.RunQ("lsblk", "-J", "-b", "-o", "NAME,PATH,SIZE,TYPE,MODEL,SERIAL,TRAN,ROTA,RM,FSTYPE,LABEL,PARTLABEL,MOUNTPOINT")
	if err != nil {
		return nil
	}
	var res struct {
		Blockdevices []Disk `json:"blockdevices"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return nil
	}
	return realDisks(res.Blockdevices)
}

// realDisks маха неща, които не са истински дискове: флопита (fd0 — VMware
// и стари платки ги показват), zram, празни четци и мини-устройства под 1 MB.
func realDisks(all []Disk) []Disk {
	var disks []Disk
	for _, d := range all {
		if d.Type != "disk" || d.Size < 1<<20 ||
			strings.HasPrefix(d.Name, "zram") || strings.HasPrefix(d.Name, "fd") {
			continue
		}
		disks = append(disks, d)
	}
	return disks
}

// Partitions връща всички дялове от всички дискове (плоско).
func Partitions(disks []Disk) []Disk {
	var out []Disk
	for _, d := range disks {
		for _, p := range d.Children {
			if p.Type == "part" || p.Type == "crypt" {
				out = append(out, p)
			}
		}
	}
	return out
}

// BootMedium връща името на диска, от който е заредена флашката (за да не го пипаме).
func BootMedium() string {
	out, err := sys.RunQ("findmnt", "-n", "-o", "SOURCE", "/run/live/medium")
	if err != nil {
		return ""
	}
	src := strings.TrimSpace(out)
	if src == "" {
		return ""
	}
	pk, err := sys.RunQ("lsblk", "-n", "-o", "PKNAME", src)
	if err == nil && strings.TrimSpace(pk) != "" {
		return "/dev/" + strings.TrimSpace(pk)
	}
	return src
}
