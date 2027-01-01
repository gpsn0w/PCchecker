package hw

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/gpsn0w/pcchecker/internal/sys"
)

// Health е присъдата за здравето на един диск.
type Health struct {
	Level    int // 0 добре, 1 внимание, 2 проблем, -1 не се знае
	Model    string
	Serial   string
	Passed   *bool
	TempC    int
	Hours    int
	Problems []string // с прости думи
	Notes    []string // полезна информация
	Err      string
}

type smartJSON struct {
	ModelName    string `json:"model_name"`
	SerialNumber string `json:"serial_number"`
	SmartStatus  *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current int `json:"current"`
	} `json:"temperature"`
	PowerOnTime struct {
		Hours int `json:"hours"`
	} `json:"power_on_time"`
	PowerCycleCount int `json:"power_cycle_count"`
	ATA             struct {
		Table []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Raw  struct {
				Value int64 `json:"value"`
			} `json:"raw"`
			Value  int `json:"value"`
			Thresh int `json:"thresh"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe *struct {
		CriticalWarning  int   `json:"critical_warning"`
		AvailableSpare   int   `json:"available_spare"`
		SpareThresh      int   `json:"available_spare_threshold"`
		PercentageUsed   int   `json:"percentage_used"`
		MediaErrors      int64 `json:"media_errors"`
		UnsafeShutdowns  int64 `json:"unsafe_shutdowns"`
		DataUnitsWritten int64 `json:"data_units_written"`
	} `json:"nvme_smart_health_information_log"`
	Smartctl struct {
		Messages []struct {
			String   string `json:"string"`
			Severity string `json:"severity"`
		} `json:"messages"`
	} `json:"smartctl"`
}

// ReadHealth пуска smartctl и дава присъда.
func ReadHealth(dev string) Health {
	out, err := sys.Run(30*time.Second, "smartctl", "-j", "-a", dev)
	if out == "" {
		h := Health{Level: -1, Err: "smartctl не отговаря"}
		if err != nil {
			h.Err = err.Error()
		}
		return h
	}
	return parseSmart(out)
}

func parseSmart(out string) Health {
	var s smartJSON
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		return Health{Level: -1, Err: "не мога да разчета отговора на smartctl"}
	}
	h := Health{Model: s.ModelName, Serial: s.SerialNumber, TempC: s.Temperature.Current, Hours: s.PowerOnTime.Hours}
	if s.SmartStatus != nil {
		p := s.SmartStatus.Passed
		h.Passed = &p
	} else {
		h.Level = -1
		for _, m := range s.Smartctl.Messages {
			if m.Severity == "error" {
				h.Err = m.String
			}
		}
		if h.Err == "" {
			h.Err = "дискът не дава SMART данни (често при USB кутии и флашки)"
		}
		return h
	}
	warn := func(msg string) {
		if h.Level < 1 {
			h.Level = 1
		}
		h.Problems = append(h.Problems, msg)
	}
	bad := func(msg string) {
		h.Level = 2
		h.Problems = append(h.Problems, msg)
	}
	if !*h.Passed {
		bad("Дискът сам съобщава, че ще се повреди (SMART FAILED). Копирай данните ВЕДНАГА.")
	}
	for _, a := range s.ATA.Table {
		raw := a.Raw.Value & 0xFFFFFFFF // горните байтове понякога са други броячи
		switch a.ID {
		case 5:
			if raw > 50 {
				bad(fmt.Sprintf("%d преместени повредени сектора — дискът се разваля.", raw))
			} else if raw > 0 {
				warn(fmt.Sprintf("%d преместени повредени сектора. Следи го и пази копие на данните.", raw))
			}
		case 197:
			if raw > 0 {
				bad(fmt.Sprintf("%d сектора чакат да бъдат заменени (не се четат). Копирай данните.", raw))
			}
		case 198:
			if raw > 0 {
				bad(fmt.Sprintf("%d сектора не могат да се прочетат. Копирай данните.", raw))
			}
		case 187:
			if raw > 0 {
				warn(fmt.Sprintf("%d грешки при четене, които дискът не е успял да поправи.", raw))
			}
		case 199:
			if raw > 100 {
				h.Notes = append(h.Notes, fmt.Sprintf("%d грешки по кабела (CRC) — смени SATA кабела или порта. Това не е повреда на диска.", raw))
			}
		case 10:
			if raw > 0 {
				warn(fmt.Sprintf("Моторът се е затруднявал %d пъти при завъртане.", raw))
			}
		case 231, 233, 202, 169:
			// процент оставащ живот при някои SSD (стойността, не raw)
			if a.Value > 0 && a.Value <= 10 && (a.ID == 231 || a.ID == 202 || a.ID == 169) {
				warn(fmt.Sprintf("SSD-то е износено (остава около %d%% живот).", a.Value))
			}
		}
		if a.Thresh > 0 && a.Value > 0 && a.Value <= a.Thresh {
			bad(fmt.Sprintf("Показателят \"%s\" е под прага на производителя.", a.Name))
		}
	}
	if n := s.NVMe; n != nil {
		if n.CriticalWarning != 0 {
			bad("NVMe дискът съобщава критично предупреждение.")
		}
		if n.MediaErrors > 0 {
			warn(fmt.Sprintf("%d грешки в паметта на диска (media errors).", n.MediaErrors))
		}
		if n.SpareThresh > 0 && n.AvailableSpare <= n.SpareThresh {
			bad("Резервът на SSD-то е свършил — ще се повреди скоро.")
		}
		switch {
		case n.PercentageUsed >= 100:
			bad(fmt.Sprintf("SSD-то е износено %d%% (над гаранционния живот).", n.PercentageUsed))
		case n.PercentageUsed >= 80:
			warn(fmt.Sprintf("SSD-то е износено %d%%.", n.PercentageUsed))
		default:
			h.Notes = append(h.Notes, fmt.Sprintf("Износване: %d%% (0%% = ново, 100%% = краят на гаранционния живот).", n.PercentageUsed))
		}
		if n.DataUnitsWritten > 0 {
			tb := float64(n.DataUnitsWritten) * 512 * 1000 / 1e12
			h.Notes = append(h.Notes, fmt.Sprintf("Записани общо: %.1f TB.", tb))
		}
	}
	if h.TempC >= 60 {
		warn(fmt.Sprintf("Дискът е горещ: %d°C.", h.TempC))
	}
	if h.Hours > 0 {
		h.Notes = append(h.Notes, fmt.Sprintf("Работил: %d часа (~%.1f години непрекъсната работа).", h.Hours, float64(h.Hours)/24/365))
	}
	if s.PowerCycleCount > 0 {
		h.Notes = append(h.Notes, fmt.Sprintf("Включван: %d пъти.", s.PowerCycleCount))
	}
	return h
}
