// Package hw събира информация за хардуера (процесор, RAM, дънна платка, дискове, видео).
package hw

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gpsn0w/pcchecker/internal/sys"
)

// CPU е статичната информация за процесора.
type CPU struct {
	Vendor    string // GenuineIntel / AuthenticAMD
	Model     string
	Family    int
	ModelNum  int
	Stepping  int
	Microcode string
	Sockets   int
	Cores     int
	Threads   int
	MinMHz    int
	MaxMHz    int
	BaseMHz   int
	Caches    []Cache
	Flags     map[string]bool
	VMXFlags  string // редът "vmx flags" (Intel), ако го има
	Bugs      []string
	Governor  string
	Driver    string
}

// Cache е едно ниво кеш.
type Cache struct {
	Level int
	Type  string // Data / Instruction / Unified
	Size  string
	Count int // колко такива има (по едно на ядро и т.н.)
}

// VendorName връща човешко име на производителя.
func (c CPU) VendorName() string {
	switch c.Vendor {
	case "GenuineIntel":
		return "Intel"
	case "AuthenticAMD":
		return "AMD"
	case "":
		return "неизвестен"
	}
	return c.Vendor
}

// IsIntel / IsAMD са кратки проверки.
func (c CPU) IsIntel() bool { return c.Vendor == "GenuineIntel" }
func (c CPU) IsAMD() bool   { return c.Vendor == "AuthenticAMD" }

// ReadCPU чете /proc/cpuinfo и /sys.
func ReadCPU() CPU {
	return parseCPUInfo(sys.Read("/proc/cpuinfo"), "/sys/devices/system/cpu")
}

func parseCPUInfo(cpuinfo, sysRoot string) CPU {
	c := CPU{Flags: map[string]bool{}}
	physIDs := map[string]bool{}
	coreIDs := map[string]bool{}
	threads := 0
	var curPhys string
	first := true
	for _, block := range strings.Split(cpuinfo, "\n\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		kv := map[string]string{}
		for _, line := range strings.Split(block, "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		if _, ok := kv["processor"]; !ok {
			continue
		}
		threads++
		curPhys = kv["physical id"]
		physIDs[curPhys] = true
		if cid, ok := kv["core id"]; ok {
			coreIDs[curPhys+"/"+cid] = true
		}
		if first {
			first = false
			c.Vendor = kv["vendor_id"]
			c.Model = cleanModel(kv["model name"])
			c.Family, _ = strconv.Atoi(kv["cpu family"])
			c.ModelNum, _ = strconv.Atoi(kv["model"])
			c.Stepping, _ = strconv.Atoi(kv["stepping"])
			c.Microcode = kv["microcode"]
			for _, f := range strings.Fields(kv["flags"]) {
				c.Flags[f] = true
			}
			c.VMXFlags = kv["vmx flags"]
			c.Bugs = strings.Fields(kv["bugs"])
		}
	}
	c.Threads = threads
	c.Sockets = len(physIDs)
	if c.Sockets == 0 && threads > 0 {
		c.Sockets = 1
	}
	c.Cores = len(coreIDs)
	if c.Cores == 0 {
		c.Cores = threads
	}

	cpu0 := filepath.Join(sysRoot, "cpu0")
	if v := sys.ReadInt(filepath.Join(cpu0, "cpufreq/cpuinfo_max_freq")); v > 0 {
		c.MaxMHz = int(v / 1000)
	}
	if v := sys.ReadInt(filepath.Join(cpu0, "cpufreq/cpuinfo_min_freq")); v > 0 {
		c.MinMHz = int(v / 1000)
	}
	if v := sys.ReadInt(filepath.Join(cpu0, "cpufreq/base_frequency")); v > 0 {
		c.BaseMHz = int(v / 1000)
	}
	c.Governor = sys.Read(filepath.Join(cpu0, "cpufreq/scaling_governor"))
	c.Driver = sys.Read(filepath.Join(cpu0, "cpufreq/scaling_driver"))
	c.Caches = readCaches(sysRoot)
	return c
}

func cleanModel(s string) string {
	s = strings.ReplaceAll(s, "(R)", "")
	s = strings.ReplaceAll(s, "(TM)", "")
	s = strings.ReplaceAll(s, "(tm)", "")
	return strings.Join(strings.Fields(s), " ")
}

// readCaches брои уникалните кешове по всички ядра (чрез shared_cpu_list).
func readCaches(sysRoot string) []Cache {
	type key struct {
		level int
		typ   string
		size  string
	}
	seen := map[string]bool{}
	counts := map[key]int{}
	cpus, _ := filepath.Glob(filepath.Join(sysRoot, "cpu[0-9]*"))
	for _, cpu := range cpus {
		idx, _ := filepath.Glob(filepath.Join(cpu, "cache/index*"))
		for _, d := range idx {
			lvl := int(sys.ReadInt(filepath.Join(d, "level")))
			typ := sys.Read(filepath.Join(d, "type"))
			size := sys.Read(filepath.Join(d, "size"))
			shared := sys.Read(filepath.Join(d, "shared_cpu_list"))
			id := fmt.Sprintf("%d/%s/%s", lvl, typ, shared)
			if seen[id] {
				continue
			}
			seen[id] = true
			counts[key{lvl, typ, size}]++
		}
	}
	var out []Cache
	for k, n := range counts {
		out = append(out, Cache{Level: k.level, Type: k.typ, Size: k.size, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Level != out[j].Level {
			return out[i].Level < out[j].Level
		}
		return out[i].Type < out[j].Type
	})
	return out
}

// FeatureInfo е поддържана (или не) инструкция с обяснение.
type FeatureInfo struct {
	Name string
	Has  bool
	Info string
}

// Features връща най-важните инструкции с обяснение на български.
func (c CPU) Features() []FeatureInfo {
	virt := "VT-x"
	virtFlag := "vmx"
	if c.IsAMD() {
		virt = "AMD-V"
		virtFlag = "svm"
	}
	list := []FeatureInfo{
		{"SSE4.2", c.Flags["sse4_2"], "нужно за Windows 11 24H2 и по-нови"},
		{"POPCNT", c.Flags["popcnt"], "нужно за Windows 11 24H2 и по-нови"},
		{"AVX", c.Flags["avx"], "по-бързи изчисления (игри, видео)"},
		{"AVX2", c.Flags["avx2"], "нужно за някои нови игри и програми"},
		{"AVX-512", c.Flags["avx512f"], "само при някои процесори, за тежки изчисления"},
		{"AES-NI", c.Flags["aes"], "бързо криптиране (BitLocker, VPN)"},
		{"SHA", c.Flags["sha_ni"], "бързо хеширане"},
		{virt, c.Flags[virtFlag], "виртуални машини, WSL, Android емулатори"},
		{"64-бита", c.Flags["lm"], "64-битов процесор"},
	}
	return list
}

// Live е информацията, която се мени всяка секунда.
type Live struct {
	CoreMHz []int // честота на всяка нишка
	Temps   []Temp
	Load    float64 // 0..100 за целия процесор
}

// Temp е едно показание на температура.
type Temp struct {
	Label string
	C     float64
	High  float64 // праг "горещо", ако драйверът го дава
	Crit  float64
}

// CPUStat е суровото състояние от /proc/stat (за изчисляване на натоварване).
type CPUStat struct{ Idle, Total uint64 }

// ReadCPUStat чете първия ред "cpu" от /proc/stat.
func ReadCPUStat() CPUStat {
	s := sys.Read("/proc/stat")
	line, _, _ := strings.Cut(s, "\n")
	f := strings.Fields(line)
	var st CPUStat
	if len(f) < 5 || f[0] != "cpu" {
		return st
	}
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		st.Total += n
		if i == 3 || i == 4 { // idle + iowait
			st.Idle += n
		}
	}
	return st
}

// LoadBetween изчислява натоварването в % между две измервания.
func LoadBetween(a, b CPUStat) float64 {
	dt := float64(b.Total - a.Total)
	if dt <= 0 {
		return 0
	}
	return 100 * (1 - float64(b.Idle-a.Idle)/dt)
}

// ReadCoreMHz чете текущата честота на всяка нишка.
func ReadCoreMHz() []int {
	cpus, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*")
	sort.Slice(cpus, func(i, j int) bool { return cpuNum(cpus[i]) < cpuNum(cpus[j]) })
	var out []int
	for _, c := range cpus {
		v := sys.ReadInt(filepath.Join(c, "cpufreq/scaling_cur_freq"))
		if v > 0 {
			out = append(out, int(v/1000))
		}
	}
	if len(out) == 0 { // без cpufreq: вземи от /proc/cpuinfo
		for _, line := range strings.Split(sys.Read("/proc/cpuinfo"), "\n") {
			if strings.HasPrefix(line, "cpu MHz") {
				_, v, _ := strings.Cut(line, ":")
				f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
				out = append(out, int(f))
			}
		}
	}
	return out
}

func cpuNum(p string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(p), "cpu"))
	return n
}

// ReadTemps чете всички температури от hwmon и ги подрежда: първо процесор, после останалото.
func ReadTemps() []Temp {
	var out []Temp
	mons, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, m := range mons {
		name := sys.Read(filepath.Join(m, "name"))
		inputs, _ := filepath.Glob(filepath.Join(m, "temp*_input"))
		sort.Strings(inputs)
		for _, in := range inputs {
			v := sys.ReadInt(in)
			if v <= 0 || v > 150000 {
				continue
			}
			base := strings.TrimSuffix(in, "_input")
			label := sys.Read(base + "_label")
			t := Temp{Label: prettySensor(name, label), C: float64(v) / 1000}
			if h := sys.ReadInt(base + "_max"); h > 0 {
				t.High = float64(h) / 1000
			}
			if cr := sys.ReadInt(base + "_crit"); cr > 0 {
				t.Crit = float64(cr) / 1000
			}
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return sensorRank(out[i].Label) < sensorRank(out[j].Label) })
	return out
}

func prettySensor(chip, label string) string {
	switch chip {
	case "coretemp":
		if strings.HasPrefix(label, "Package") {
			return "Процесор (общо)"
		}
		if strings.HasPrefix(label, "Core") {
			return "Процесор ядро " + strings.TrimSpace(strings.TrimPrefix(label, "Core"))
		}
	case "k10temp", "zenpower":
		switch label {
		case "Tctl", "Tdie", "":
			return "Процесор (" + orDash(label) + ")"
		}
		if strings.HasPrefix(label, "Tccd") {
			return "Процесор чиплет " + strings.TrimPrefix(label, "Tccd")
		}
	case "nvme":
		return "NVMe диск " + label
	case "amdgpu", "nouveau", "radeon", "i915", "xe":
		return "Видеокарта " + label
	case "drivetemp":
		return "Диск " + label
	case "acpitz":
		return "Дънна платка (ACPI)"
	case "iwlwifi_1", "iwlwifi":
		return "Wi-Fi карта"
	}
	if label == "" {
		return chip
	}
	return chip + " " + label
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func sensorRank(l string) int {
	switch {
	case strings.HasPrefix(l, "Процесор (общо)"), strings.HasPrefix(l, "Процесор (T"):
		return 0
	case strings.HasPrefix(l, "Процесор"):
		return 1
	case strings.HasPrefix(l, "Видеокарта"):
		return 2
	case strings.Contains(l, "диск"), strings.Contains(l, "Диск"):
		return 3
	}
	return 4
}

// CPUTempMax връща най-високата температура на процесора (или -1).
func CPUTempMax(ts []Temp) float64 {
	m := -1.0
	for _, t := range ts {
		if strings.HasPrefix(t.Label, "Процесор") && t.C > m {
			m = t.C
		}
	}
	return m
}

// KernelLog връща dmesg (ако може) — нужно за някои проверки.
func KernelLog() string {
	out, err := sys.RunQ("dmesg")
	if err != nil {
		b, _ := os.ReadFile("/var/log/kern.log")
		return string(b)
	}
	return out
}
