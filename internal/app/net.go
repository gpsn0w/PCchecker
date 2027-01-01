package app

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/sys"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

func netMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Състояние на мрежата", Desc: "Има ли интернет, какъв IP адрес, кабел или Wi-Fi, рутер, DNS.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Състояние на мрежата", netStatusText)) }},
		{Label: "Свържи се с Wi-Fi", Desc: "Отваря прост екран за избор на Wi-Fi мрежа и въвеждане на парола. (Кабелът се свързва сам.)",
			Action: func() tea.Cmd { return needTool("nmtui", func() tea.Cmd { return ui.ExecRaw("nmtui", "connect") }) }},
		{Label: "Тест на скоростта", Desc: "Мери скоростта на сваляне и забавянето (ping) до интернет.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Тест на скоростта", speedText)) }},
		{Label: "Wi-Fi мрежи наоколо", Desc: "Всички Wi-Fi мрежи, сигнал и канал — полезно, когато Wi-Fi-ят е бавен (претоварен канал).",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Wi-Fi мрежи", wifiListText)) }},
		{Label: "Устройства в моята мрежа", Desc: "Кои устройства са свързани към твоя рутер (телефони, телевизори, принтери...).",
			Action: func() tea.Cmd {
				return needTool("nmap", func() tea.Cmd { return ui.Push(ui.NewText("Устройства в мрежата", lanScanText)) })
			}},
		{Label: "Пинг до адрес", Desc: "Проверява дали даден адрес отговаря и колко бързо.",
			Action: func() tea.Cmd {
				return ui.Push(ui.NewInput("Пинг", "Напиши адрес (напр. google.com или 192.168.1.1):", "google.com", false, func(s string) tea.Cmd {
					return ui.Exec("Пинг до "+s, "ping", "-c", "10", s)
				}).WithValidate(validHost))
			}},
	}
	return ui.NewMenu("Мрежа", "Интернет, Wi-Fi и устройства в мрежата.", items)
}

func validHost(s string) string {
	if s == "" {
		return "Напиши адрес."
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == ':') {
			return "Само букви, цифри, точки и тирета."
		}
	}
	return ""
}

func netStatusText(w int) string {
	var b strings.Builder
	online := checkOnline()
	if online {
		b.WriteString(ui.TagOK() + " " + ui.Bold.Render("Има интернет.") + "\n\n")
	} else {
		b.WriteString(ui.TagBad() + " " + ui.Bold.Render("Няма интернет.") + " Включи кабел или се свържи с Wi-Fi.\n\n")
	}
	b.WriteString(ui.Heading.Render("Мрежови карти") + "\n")
	if out, err := sys.RunQ("ip", "-br", "addr"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			f := strings.Fields(l)
			if len(f) < 2 || f[0] == "lo" {
				continue
			}
			kind := "кабел"
			if strings.HasPrefix(f[0], "wl") {
				kind = "Wi-Fi"
			} else if strings.HasPrefix(f[0], "ww") {
				kind = "мобилен"
			} else if strings.HasPrefix(f[0], "usb") || strings.HasPrefix(f[0], "enx") {
				kind = "USB (телефон/адаптер)"
			}
			state := f[1]
			switch state {
			case "UP":
				state = ui.OKStyle.Render("свързан")
			case "DOWN":
				state = ui.Dim.Render("не е свързан")
			}
			addr := strings.Join(f[2:], " ")
			b.WriteString(fmt.Sprintf("  %-14s %-22s %s  %s\n", f[0], kind, state, addr))
		}
	}
	if out, err := sys.RunQ("ip", "route", "show", "default"); err == nil && out != "" {
		f := strings.Fields(out)
		if len(f) >= 3 {
			b.WriteString("\n" + row("Рутер", f[2]))
		}
	}
	dns := []string{}
	for _, l := range strings.Split(sys.Read("/etc/resolv.conf"), "\n") {
		if strings.HasPrefix(l, "nameserver") {
			dns = append(dns, strings.TrimSpace(strings.TrimPrefix(l, "nameserver")))
		}
	}
	b.WriteString(row("DNS", strings.Join(dns, ", ")))
	if out, err := sys.RunQ("nmcli", "-t", "-f", "ACTIVE,SSID,SIGNAL", "dev", "wifi"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "yes:") {
				p := strings.Split(l, ":")
				if len(p) >= 3 {
					b.WriteString(row("Wi-Fi мрежа", p[1]+" (сигнал "+p[2]+"%)"))
				}
			}
		}
	}
	return b.String()
}

func checkOnline() bool {
	c, err := net.DialTimeout("tcp", "1.1.1.1:443", 3*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func speedText(w int) string {
	if !checkOnline() {
		return ui.TagBad() + " Няма интернет — първо се свържи (кабел или Wi-Fi)."
	}
	var b strings.Builder
	// забавяне
	var best time.Duration
	for i := 0; i < 5; i++ {
		t := time.Now()
		c, err := net.DialTimeout("tcp", "speed.cloudflare.com:443", 3*time.Second)
		if err != nil {
			continue
		}
		d := time.Since(t)
		c.Close()
		if best == 0 || d < best {
			best = d
		}
	}
	b.WriteString(row("Забавяне (ping)", fmt.Sprintf("%d ms", best.Milliseconds())))
	// сваляне: 4 паралелни връзки по 25 MB, най-много 15 секунди
	client := &http.Client{Timeout: 20 * time.Second}
	start := time.Now()
	total := make(chan int64, 4)
	for i := 0; i < 4; i++ {
		go func() {
			var n int64
			resp, err := client.Get("https://speed.cloudflare.com/__down?bytes=25000000")
			if err == nil {
				n, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 25000000))
				resp.Body.Close()
			}
			total <- n
		}()
	}
	var sum int64
	for i := 0; i < 4; i++ {
		sum += <-total
	}
	secs := time.Since(start).Seconds()
	mbps := float64(sum) * 8 / secs / 1e6
	b.WriteString(row("Сваляне", fmt.Sprintf("%.0f Mbit/s  (%.1f MB/s)", mbps, mbps/8)))
	b.WriteString("\n" + ui.Dim.Render("Ориентир: 100 Mbit/s е добре за дом; Wi-Fi обикновено дава по-малко от кабела. Ако е много по-малко от договорената скорост — пробвай с кабел, за да видиш дали проблемът е в Wi-Fi-я.") + "\n")
	return b.String()
}

func wifiListText(w int) string {
	out, err := sys.Run(20*time.Second, "nmcli", "-t", "-f", "SSID,SIGNAL,CHAN,SECURITY,IN-USE", "dev", "wifi", "list", "--rescan", "yes")
	if err != nil {
		return "Няма Wi-Fi карта или не работи: " + err.Error()
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("  %-32s %-8s %-7s %s\n", "Мрежа", "Сигнал", "Канал", "Защита"))
	chans := map[string]int{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		p := strings.Split(l, ":")
		if len(p) < 5 {
			continue
		}
		name := p[0]
		if name == "" {
			name = ui.Dim.Render("(скрита)")
		}
		if p[4] == "*" {
			name = "* " + name
		}
		chans[p[2]]++
		sec := p[3]
		if sec == "" || sec == "--" {
			sec = ui.WarnStyle.Render("отворена!")
		}
		b.WriteString(fmt.Sprintf("  %-32s %-8s %-7s %s\n", name, p[1]+"%", p[2], sec))
	}
	b.WriteString("\n" + ui.Dim.Render("* = свързан сега. Каналите 1, 6, 11 са за 2.4 GHz; над 36 — 5 GHz (по-бързо, по-малък обхват).") + "\n")
	var busy []string
	for c, n := range chans {
		if n >= 4 {
			busy = append(busy, fmt.Sprintf("канал %s (%d мрежи)", c, n))
		}
	}
	if len(busy) > 0 {
		b.WriteString(ui.WarnStyle.Render("Претоварени канали: "+strings.Join(busy, ", ")+" — в рутера смени на по-свободен канал.") + "\n")
	}
	return b.String()
}

func lanScanText(w int) string {
	out, err := sys.RunQ("ip", "-4", "-o", "addr", "show", "scope", "global")
	if err != nil || strings.TrimSpace(out) == "" {
		return ui.TagBad() + " Не си свързан към мрежа."
	}
	var nets []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(l)
		for i, x := range f {
			if x == "inet" && i+1 < len(f) {
				_, n, err := net.ParseCIDR(f[i+1])
				if err == nil {
					ones, _ := n.Mask.Size()
					if ones < 22 { // не сканираме огромни мрежи
						n.Mask = net.CIDRMask(24, 32)
						ip, _, _ := net.ParseCIDR(f[i+1])
						n.IP = ip.Mask(n.Mask)
					}
					nets = append(nets, n.String())
				}
			}
		}
	}
	var b strings.Builder
	for _, n := range nets {
		b.WriteString(ui.Heading.Render("Мрежа "+n) + "\n")
		res, err := sys.Run(90*time.Second, "nmap", "-sn", "-oG", "-", n)
		if err != nil {
			b.WriteString("  грешка: " + err.Error() + "\n")
			continue
		}
		cnt := 0
		for _, l := range strings.Split(res, "\n") {
			if !strings.HasPrefix(l, "Host:") {
				continue
			}
			f := strings.Fields(l)
			if len(f) < 3 {
				continue
			}
			ip := f[1]
			name := strings.Trim(f[2], "()")
			if name == "" {
				name = ui.Dim.Render("без име")
			}
			cnt++
			b.WriteString(fmt.Sprintf("  %-16s %s\n", ip, name))
		}
		b.WriteString(ui.Dim.Render(fmt.Sprintf("  общо %d устройства", cnt)) + "\n\n")
	}
	arp, _ := sys.RunQ("ip", "neigh")
	if arp != "" {
		b.WriteString(ui.Heading.Render("MAC адреси (за разпознаване на производителя)") + "\n")
		for _, l := range strings.Split(strings.TrimSpace(arp), "\n") {
			f := strings.Fields(l)
			if len(f) >= 5 && f[3] == "lladdr" {
				b.WriteString(fmt.Sprintf("  %-16s %s\n", f[0], f[4]))
			}
		}
	}
	return b.String()
}
