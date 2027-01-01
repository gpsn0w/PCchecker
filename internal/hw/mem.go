package hw

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/gpsn0w/pcchecker/internal/sys"
)

// DIMM е един слот за RAM.
type DIMM struct {
	Locator      string // DIMM_A1, ChannelA-DIMM0 ...
	Bank         string
	SizeMB       int64 // 0 = празен слот
	Type         string
	FormFactor   string
	SpeedMT      int // максималната скорост според BIOS таблицата
	ConfiguredMT int // текущата скорост
	Manufacturer string
	PartNumber   string
	Serial       string
	Rank         string
	Voltage      string
	RatedMT      int // най-добрата оценка за номиналната скорост (вкл. от модела на модула)
	RatedFrom    string
}

// Memory е общата информация за RAM.
type Memory struct {
	TotalKB   int64 // от /proc/meminfo (вижда системата)
	Slots     []DIMM
	MaxGB     int64 // максимално поддържано от платката
	SlotCount int
	NoDMI     bool // нямаме dmidecode/права
}

// Installed връща само слотовете с модул.
func (m Memory) Installed() []DIMM {
	var out []DIMM
	for _, d := range m.Slots {
		if d.SizeMB > 0 {
			out = append(out, d)
		}
	}
	return out
}

// ReadMemory чете RAM информацията.
func ReadMemory() Memory {
	m := Memory{}
	for _, line := range strings.Split(sys.Read("/proc/meminfo"), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				m.TotalKB, _ = strconv.ParseInt(f[1], 10, 64)
			}
		}
	}
	out, err := sys.RunQ("dmidecode", "-t", "16,17")
	if err != nil {
		m.NoDMI = true
		return m
	}
	m.Slots, m.MaxGB, m.SlotCount = parseDMIMemory(out)
	return m
}

func parseDMIMemory(out string) (slots []DIMM, maxGB int64, slotCount int) {
	for _, block := range strings.Split(out, "\n\n") {
		kv := dmiKV(block)
		switch {
		case strings.Contains(block, "Physical Memory Array"):
			if v := kv["Maximum Capacity"]; v != "" {
				maxGB += parseSizeMB(v) / 1024
			}
			if n, err := strconv.Atoi(kv["Number Of Devices"]); err == nil {
				slotCount += n
			}
		case strings.Contains(block, "Memory Device"):
			d := DIMM{
				Locator:      kv["Locator"],
				Bank:         kv["Bank Locator"],
				SizeMB:       parseSizeMB(kv["Size"]),
				Type:         kv["Type"],
				FormFactor:   kv["Form Factor"],
				SpeedMT:      parseSpeed(kv["Speed"]),
				ConfiguredMT: parseSpeed(firstNonEmpty(kv["Configured Memory Speed"], kv["Configured Clock Speed"])),
				Manufacturer: cleanDMI(kv["Manufacturer"]),
				PartNumber:   cleanDMI(kv["Part Number"]),
				Serial:       cleanDMI(kv["Serial Number"]),
				Rank:         kv["Rank"],
				Voltage:      firstNonEmpty(kv["Configured Voltage"], kv["Minimum Voltage"]),
			}
			if d.Type == "Unknown" && d.SizeMB > 0 {
				d.Type = ""
			}
			d.RatedMT, d.RatedFrom = ratedSpeed(d)
			slots = append(slots, d)
		}
	}
	return
}

func dmiKV(block string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return kv
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" && v != "Unknown" {
			return v
		}
	}
	return ""
}

var junkDMI = map[string]bool{
	"": true, "unknown": true, "not specified": true, "none": true, "n/a": true,
	"to be filled by o.e.m.": true, "default string": true, "undefined": true,
	"0000": true, "00000000": true, "manufacturer00": true, "partnum0": true,
	"sernum0": true, "[empty]": true, "no dimm": true, "not provided": true,
}

func cleanDMI(s string) string {
	s = strings.TrimSpace(s)
	l := strings.ToLower(s)
	if junkDMI[l] || strings.HasPrefix(l, "dimm") && strings.Contains(l, "manufacturer") {
		return ""
	}
	// Някои BIOS-и дават JEDEC код вместо име.
	if name, ok := jedecVendors[strings.ToUpper(s)]; ok {
		return name
	}
	return s
}

var jedecVendors = map[string]string{
	"80CE": "Samsung", "CE00": "Samsung", "80AD": "SK hynix", "AD00": "SK hynix",
	"802C": "Micron", "2C00": "Micron", "859B": "Crucial", "9B05": "Crucial",
	"04CB": "A-DATA", "CB04": "A-DATA", "0198": "Kingston", "9801": "Kingston",
	"04CD": "G.Skill", "CD04": "G.Skill", "029E": "Corsair", "9E02": "Corsair",
	"8551": "Qimonda", "0443": "Ramaxel", "4304": "Ramaxel", "8313": "Netlist",
	"059B": "Crucial", "051E": "Kingmax", "8C8C": "Teamgroup", "EF00": "Teamgroup",
}

func parseSizeMB(s string) int64 {
	f := strings.Fields(s)
	if len(f) < 2 {
		return 0
	}
	n, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(f[1]) {
	case "KB":
		return n / 1024
	case "MB":
		return n
	case "GB":
		return n * 1024
	case "TB":
		return n * 1024 * 1024
	}
	return 0
}

func parseSpeed(s string) int {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(f[0])
	return n
}

// Стандартни скорости, които се срещат в имената на модулите.
var knownSpeeds = []int{1333, 1600, 1866, 2133, 2400, 2666, 2800, 2933, 3000, 3200, 3466, 3600, 3733,
	3866, 4000, 4133, 4266, 4400, 4600, 4800, 5200, 5600, 6000, 6200, 6400, 6600, 6800, 7200, 7600, 8000, 8400}

var digitsRe = regexp.MustCompile(`\d{4}`)

// Кратки кодове за скорост в моделите на Kingston Fury/HyperX и Corsair (напр. KF432C16 = 3200).
var kingstonRe = regexp.MustCompile(`(?i)^(?:KF|HX)(\d)(\d{2})C`)

// ratedSpeed се опитва да познае номиналната (XMP/EXPO) скорост.
func ratedSpeed(d DIMM) (int, string) {
	best, from := d.SpeedMT, "BIOS"
	pn := strings.ToUpper(d.PartNumber)
	if m := kingstonRe.FindStringSubmatch(pn); m != nil {
		// KF432 -> 3200, KF560 -> 6000 (DDR5 е "5" + "60")
		v, _ := strconv.Atoi(m[2])
		gen, _ := strconv.Atoi(m[1])
		speed := v * 100
		if gen == 4 && v < 10 {
			speed = 0
		}
		if speed > best && isKnownSpeed(speed) {
			best, from = speed, "модела на модула"
		}
	}
	for _, s := range digitsRe.FindAllString(pn, -1) {
		v, _ := strconv.Atoi(s)
		if isKnownSpeed(v) && v > best && plausibleFor(d.Type, v) {
			best, from = v, "модела на модула"
		}
	}
	return best, from
}

func isKnownSpeed(v int) bool {
	for _, k := range knownSpeeds {
		if k == v {
			return true
		}
	}
	return false
}

func plausibleFor(typ string, v int) bool {
	switch typ {
	case "DDR3":
		return v <= 2800
	case "DDR4":
		return v >= 2133 && v <= 5333
	case "DDR5":
		return v >= 4000
	}
	return true
}

// Channel се опитва да разбере на кой канал е слотът (A/B), от имената в BIOS.
func (d DIMM) Channel() string {
	s := strings.ToUpper(d.Locator + " " + d.Bank)
	for _, re := range channelRes {
		if m := re.FindStringSubmatch(s); m != nil {
			return m[1]
		}
	}
	return ""
}

var channelRes = []*regexp.Regexp{
	regexp.MustCompile(`CHANNEL\s*-?\s*([AB])\b`),
	regexp.MustCompile(`\bCH\s*-?\s*([AB])\b`),
	regexp.MustCompile(`DIMM\s*_?\s*([AB])\d?\b`),
	regexp.MustCompile(`\b([AB])\d\b`),
}
