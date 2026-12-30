package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/godcong/chronos/v2"
	"github.com/godcong/yi"
)

// Case is one authoritative correctness assertion plus its observed output.
type Case struct {
	ID       string `json:"id"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Pass     bool   `json:"pass"`
}

// DependencySnapshot freezes externally authored package behavior.
type DependencySnapshot struct {
	Chronos []Case `json:"chronos"`
	Yi      []Case `json:"yi"`
}

const fixedBirth = "1995-08-15T10:30:00+08:00"

type springFestival struct {
	Year int
	Want string
}

var springFestivals = []springFestival{
	{2020, "2020-01-25"},
	{2021, "2021-02-12"},
	{2022, "2022-02-01"},
	{2023, "2023-01-22"},
	{2024, "2024-02-10"},
	{2025, "2025-01-29"},
	{2026, "2026-02-17"},
	{2027, "2027-02-06"},
}

func assertCase(id, input, expected, actual string) Case {
	return Case{ID: id, Input: input, Expected: expected, Actual: actual,
		Pass: expected == actual}
}

func chronosCases() []Case {
	out := make([]Case, 0, 16)
	for _, sf := range springFestivals {
		got := chronos.ParseLunarDate(sf.Year, 1, 1, 0, 0, 0).Solar().ToYmd()
		out = append(out, assertCase(
			fmt.Sprintf("spring-festival-%d", sf.Year),
			fmt.Sprintf("lunar %d-01-01", sf.Year), sf.Want, got))
	}
	pillars2023 := chronos.ParseSolarDate(2023, 2, 5, 12, 0, 0).Lunar().EightChar().FourPillars()
	out = append(out, assertCase(
		"four-pillars-2023-02-05-12",
		"solar 2023-02-05 12:00:00",
		"癸卯,甲寅,甲午,庚午",
		strings.Join(pillars2023[:], ",")))
	out = append(out, assertCase(
		"zodiac-before-lichun-2023",
		"solar 2023-02-03 10:42:20",
		"Tiger",
		chronos.NewSolarCalendar(chronos.TimeFromYmdHms(2023, 2, 3, 10, 42, 20)).Lunar().GetZodiac().String()))
	out = append(out, assertCase(
		"zodiac-after-lichun-2023",
		"solar 2023-02-04 10:42:21",
		"Rabbit",
		chronos.NewSolarCalendar(chronos.TimeFromYmdHms(2023, 2, 4, 10, 42, 21)).Lunar().GetZodiac().String()))
	out = append(out, assertCase(
		"solar-term-lichun-2023",
		"solar 2023-02-04",
		"LiChun",
		chronos.NewSolarCalendar(chronos.TimeFromYmd(2023, 2, 4)).Lunar().SolarTerm().String()))
	born, err := time.Parse(time.RFC3339, fixedBirth)
	if err != nil {
		out = append(out, Case{ID: "fixed-birth-parse", Expected: "valid RFC3339", Actual: err.Error()})
		return out
	}
	cal := chronos.NewSolarCalendar(born).Lunar()
	ec := cal.EightChar()
	bp := ec.FourPillars()
	out = append(out, assertCase(
		"fixed-birth-profile",
		fixedBirth,
		"乙亥,甲申,戊寅,丁巳,Pig",
		strings.Join(bp[:], ",")+","+cal.GetZodiac().String()))
	return out
}

func yiCases() []Case {
	out := make([]Case, 0, 16)
	authoritative := map[int]string{
		1: "乾为天", 2: "坤为地", 3: "水雷屯", 4: "山水蒙",
		63: "水火既济", 64: "火水未济",
	}
	var lines []string
	seen := map[string]bool{}
	sequenceOK := true
	for xu := 1; xu <= 64; xu++ {
		g, err := yi.GetGuaByXu(xu)
		if err != nil || g == nil || g.Xu != xu || g.Ming == "" || seen[g.Ming] {
			sequenceOK = false
			lines = append(lines, fmt.Sprintf("%d:INVALID", xu))
			continue
		}
		seen[g.Ming] = true
		yaoOK := true
		for i := 0; i < 6; i++ {
			if g.Yaos[i] == nil {
				yaoOK = false
			}
		}
		if !yaoOK {
			sequenceOK = false
		}
		if want, ok := authoritative[xu]; ok && g.Ming != want {
			sequenceOK = false
		}
		lines = append(lines, fmt.Sprintf("%d:%s:%s:%d:%d", xu, g.Ming, g.GuaName,
			g.ShangNum, g.XiaNum))
	}
	out = append(out, Case{
		ID:       "hexagram-sequence-1-64",
		Input:    "yi.GetGuaByXu(1..64)",
		Expected: "true",
		Actual:   fmt.Sprintf("%t", sequenceOK),
		Pass:     sequenceOK,
	})
	out = append(out, Case{
		ID:       "hexagram-sequence-snapshot",
		Input:    "yi.GetGuaByXu(1..64)",
		Expected: "frozen",
		Actual:   strings.Join(lines, "|"),
		Pass:     true,
	})

	wuxing := []struct {
		name string
		g    yi.Bagua
		want string
	}{
		{"Qian", yi.Qian, "金"}, {"Dui", yi.Dui, "金"}, {"Li", yi.Li, "火"},
		{"Zhen", yi.Zhen, "木"}, {"Xun", yi.Xun, "木"}, {"Kan", yi.Kan, "水"},
		{"Gen", yi.Gen, "土"}, {"Kun", yi.Kun, "土"},
	}
	for _, w := range wuxing {
		out = append(out, assertCase("bagua-wuxing-"+w.name, "GetWuXingByBagua("+w.name+")",
			w.want, yi.GetWuXingByBagua(w.g).String()))
	}
	out = append(out, assertCase("divine-number-qian", "DivineByNumber(0,0)",
		"乾为天", yi.DivineByNumber(0, 0).GetGua(yi.Ben).Ming))
	coinsZY, _ := yi.DivineByCoins(12345)
	out = append(out, Case{
		ID:       "divine-coins-seed-12345",
		Input:    "DivineByCoins(12345)",
		Expected: "frozen",
		Actual:   divineSummary(coinsZY),
		Pass:     true,
	})
	dayanZY, _ := yi.DivineByDayan(12345)
	out = append(out, Case{
		ID:       "divine-dayan-seed-12345",
		Input:    "DivineByDayan(12345)",
		Expected: "frozen",
		Actual:   divineSummary(dayanZY),
		Pass:     true,
	})
	out = append(out, Case{
		ID:       "divine-meihua-10-5-2",
		Input:    "DivineByMeihua(10,5,2)",
		Expected: "frozen",
		Actual:   divineSummary(yi.DivineByMeihua(10, 5, 2)),
		Pass:     true,
	})
	return out
}

func divineSummary(zy *yi.ZhouYi) string {
	if zy == nil || zy.GetGua(yi.Ben) == nil {
		return "INVALID"
	}
	ben := zy.GetGua(yi.Ben).Ming
	bian := ""
	if g := zy.GetGua(yi.Bian); g != nil {
		bian = g.Ming
	}
	return fmt.Sprintf("ben=%s;bian=%s;yao=%v", ben, bian, zy.GetAllBianYao())
}
