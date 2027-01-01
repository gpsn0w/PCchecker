package app

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gpsn0w/pcchecker/internal/bios"
	"github.com/gpsn0w/pcchecker/internal/hw"
	"github.com/gpsn0w/pcchecker/internal/ui"
)

var filepathGlob = filepath.Glob

func biosMenu() ui.Screen {
	items := []ui.Item{
		{Label: "Провери BIOS настройките", Desc: "Проверява RAM скорост (XMP), Secure Boot, TPM, виртуализация, режим на дисковете, температура и др. — и казва какво да направиш.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("BIOS съветник", advisorText)) }},
		{Label: "Как да вляза в BIOS", Desc: "Кой клавиш да натиснеш при твоята марка компютър (и за менюто за зареждане от флашка).",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Клавиши за BIOS", keysText)) }},
		{Label: "Речник: какво значи всяко нещо", Desc: "XMP, CSM, Secure Boot, TPM, AHCI, Fast Boot... обяснени с прости думи и какво да избереш.",
			Action: func() tea.Cmd { return ui.Push(ui.NewText("Речник на BIOS", glossaryText)) }},
		{Label: "Ако нещо се обърка в BIOS", Desc: "Компютърът не тръгва след промяна? Как да върнеш фабричните настройки.",
			Action: func() tea.Cmd { return ui.Push(ui.Static("Ако нещо се обърка", rescueBIOSText)) }},
	}
	return ui.NewMenu("BIOS съветник", "Не разбираш BIOS-а? Тук проверявам настройките вместо теб и обяснявам какво да промениш.", items)
}

func levelTag(l bios.Level) string {
	switch l {
	case bios.OK:
		return ui.TagOK()
	case bios.Warn:
		return ui.TagWarn()
	case bios.Bad:
		return ui.TagBad()
	}
	return ui.TagInfo()
}

func advisorText(w int) string {
	ctx := bios.Gather()
	fs := bios.Check(ctx)
	var b strings.Builder
	nWarn, nBad := 0, 0
	for _, f := range fs {
		switch f.Level {
		case bios.Warn:
			nWarn++
		case bios.Bad:
			nBad++
		}
	}
	b.WriteString(ui.Bold.Render("Компютър: ") + ctx.Board.Name() + "\n")
	switch {
	case nBad > 0:
		b.WriteString(ui.BadStyle.Render(fmt.Sprintf("Има %d проблема и %d неща за внимание. Прочети отдолу.", nBad, nWarn)) + "\n")
	case nWarn > 0:
		b.WriteString(ui.WarnStyle.Render(fmt.Sprintf("Има %d неща, които може да подобриш. Прочети отдолу.", nWarn)) + "\n")
	default:
		b.WriteString(ui.OKStyle.Render("Всичко изглежда наред!") + "\n")
	}
	if k, ok := bios.KeyFor(ctx.Vendor); ok {
		b.WriteString(ui.Dim.Render(fmt.Sprintf("Влизане в BIOS при %s: %s веднага след включване.", k.Vendor, k.BIOS)) + "\n")
	}
	// Първо проблемите, после внимание, после ОК.
	order := []bios.Level{bios.Bad, bios.Warn, bios.Info, bios.OK}
	for _, lvl := range order {
		for _, f := range fs {
			if f.Level != lvl {
				continue
			}
			b.WriteString("\n" + levelTag(f.Level) + " " + ui.Bold.Render(f.Title) + ": " + f.Found + "\n")
			if f.Explain != "" {
				b.WriteString("   " + f.Explain + "\n")
			}
			if f.Fix != "" && f.Level != bios.OK {
				b.WriteString("   " + ui.OKStyle.Render("Какво да направиш: ") + f.Fix + "\n")
			}
			if f.Where != "" && f.Level != bios.OK {
				b.WriteString("   " + ui.InfoStyle.Render("Къде е в BIOS: ") + f.Where + "\n")
			}
		}
	}
	b.WriteString("\n" + ui.Dim.Render("След промяна в BIOS винаги записвай с F10 (Save & Exit). Ако нещо се обърка — виж \"Ако нещо се обърка в BIOS\".") + "\n")
	return b.String()
}

func keysText(w int) string {
	vendor := hw.ReadBoard().Vendor()
	var b strings.Builder
	if k, ok := bios.KeyFor(vendor); ok {
		b.WriteString(ui.OKStyle.Render("Твоят компютър е "+vendor+":") + "\n")
		b.WriteString(row("Влизане в BIOS", k.BIOS))
		b.WriteString(row("Меню за зареждане", k.Boot))
		if k.Note != "" {
			b.WriteString(row("Забележка", k.Note))
		}
		b.WriteString("\n")
	}
	b.WriteString(ui.Bold.Render("Как: ") + "включи компютъра и веднага натискай клавиша много пъти (по 2 пъти в секунда), докато се появи BIOS-ът.\n")
	b.WriteString(ui.Dim.Render("При Windows 10/11 с \"бързо стартиране\" понякога не става — тогава в Windows: Shift + Рестартиране > Отстраняване на неизправности > Разширени опции > Настройки на фърмуера UEFI.") + "\n\n")
	b.WriteString(fmt.Sprintf("  %-10s %-30s %s\n", "Марка", "BIOS", "Меню за зареждане"))
	b.WriteString("  " + strings.Repeat("-", 66) + "\n")
	for _, k := range bios.Keys {
		b.WriteString(fmt.Sprintf("  %-10s %-30s %s\n", k.Vendor, k.BIOS, k.Boot))
	}
	return b.String()
}

func glossaryText(w int) string {
	var b strings.Builder
	for _, t := range bios.Glossary {
		b.WriteString(ui.Heading.Render(t.Name) + "\n")
		b.WriteString("  " + t.Explain + "\n")
		if t.Advice != "" {
			b.WriteString("  " + ui.OKStyle.Render("Съвет: ") + t.Advice + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

const rescueBIOSText = `Компютърът не тръгва или показва черен екран след промяна в BIOS? Не се паникьосвай — дисковете не са пипнати.

1. ИЗЧАКАЙ. Много дънни платки (особено след XMP) опитват 2–3 пъти и сами се връщат към безопасни настройки. Може да отнеме 1–2 минути.

2. ФАБРИЧНИ НАСТРОЙКИ. Ако влизаш в BIOS: натисни F5 или F9 (Load Optimized Defaults), после F10 за запис.

3. НУЛИРАНЕ С БАТЕРИЙКАТА (настолни компютри):
   - изключи компютъра и извади кабела от контакта;
   - намери кръглата сребриста батерийка на дънната платка (CR2032);
   - извади я за 2 минути и я сложи обратно.
   Някои платки имат бутон CLR_CMOS отзад или два пина "CLR_CMOS"/"JBAT1" — дай ги накъсо с отвертка за 10 секунди.

4. ЛАПТОПИ: задръж бутона за захранване 30 секунди без зарядно. Ако не помогне — сервиз (батерийката е вътре).

Важно: след нулиране Windows може да не тръгне, ако си бил сменил режима на дисковете (AHCI/RAID) или CSM — върни ги както бяха.`
