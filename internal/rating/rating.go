package rating

import (
	"fmt"
	"math"
	"strings"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/ent"
	"github.com/babyname/fate/v4/internal/chronosfate"
	"github.com/babyname/fate/v4/internal/wuge"
	"github.com/babyname/fate/v4/internal/wuxing"
)

type NameRating struct {
	WenHuaScore     float64
	WuXingScore     float64
	ShengXiaoScore  float64
	WuGeScore       float64
	YinYunScore     float64
	TotalScore      float64
	Grade           string
	Interpret       string
	WenHuaDetail    string
	WuXingDetail    string
	ShengXiaoDetail string
	WuGeDetail      string
	YinYunDetail    string
}

type Rater struct {
	fateData    *chronosfate.FateData
	l1          int
	l2          int
	zodiacTaboo *asset.ZodiacTable
}

func embeddedZodiac() *asset.ZodiacTable {
	table, _, err := asset.EmbeddedZodiac()
	if err != nil {
		return nil
	}
	return table
}

func NewRater(fateData *chronosfate.FateData) *Rater {
	return &Rater{fateData: fateData, zodiacTaboo: embeddedZodiac()}
}

func NewRaterWithStrokes(fateData *chronosfate.FateData, l1, l2 int) *Rater {
	return &Rater{fateData: fateData, l1: l1, l2: l2, zodiacTaboo: embeddedZodiac()}
}

func (r *Rater) RateName(surname string, c1, c2 *ent.Character) *NameRating {
	rating := &NameRating{}

	r.rateWenHua(rating, c1, c2)
	r.rateWuXing(rating, c1, c2)
	r.rateShengXiao(rating, c1, c2)
	r.rateWuGe(rating, c1, c2)
	r.rateYinYun(rating, c1, c2)

	wenHuaWeight := 0.20
	wuXingWeight := 0.25
	shengXiaoWeight := 0.10
	wuGeWeight := 0.30
	yinYunWeight := 0.15

	rating.TotalScore = math.Round(
		(rating.WenHuaScore*wenHuaWeight+
			rating.WuXingScore*wuXingWeight+
			rating.ShengXiaoScore*shengXiaoWeight+
			rating.WuGeScore*wuGeWeight+
			rating.YinYunScore*yinYunWeight)*100,
	) / 100

	rating.Grade = scoreToGrade(rating.TotalScore)
	rating.Interpret = r.generateInterpret(surname, c1, c2, rating)

	return rating
}

func (r *Rater) rateWenHua(rating *NameRating, c1, c2 *ent.Character) {
	score := 55.0
	var details []string

	if c1.Regular && c1.Nameable {
		score += 5
		details = append(details, fmt.Sprintf("【%s】为常用起名用字", c1.Char))
	} else if c1.Regular {
		score += 2
	}
	if c2.Regular && c2.Nameable {
		score += 5
		details = append(details, fmt.Sprintf("【%s】为常用起名用字", c2.Char))
	} else if c2.Regular {
		score += 2
	}

	score += commonLevelBonus(c1)
	score += commonLevelBonus(c2)
	score += meaningBonus(c1)
	score += meaningBonus(c2)

	stroke1 := c1.KangxiStroke
	stroke2 := c2.KangxiStroke
	if stroke1 >= 5 && stroke1 <= 15 {
		score += 2
	}
	if stroke2 >= 5 && stroke2 <= 15 {
		score += 2
	}
	diff := absInt(stroke1 - stroke2)
	if stroke1 > 0 && stroke2 > 0 && diff <= 8 {
		balance := math.Max(0, 4.8-0.6*float64(diff))
		score += balance
		if diff <= 5 {
			details = append(details, fmt.Sprintf("笔画差%d，搭配匀称", diff))
		}
	}

	if len(c1.Pinyin) > 0 && len(c2.Pinyin) > 0 {
		score += 2
	}

	if c1.GenderHint != "" {
		score += 1
	}
	if c2.GenderHint != "" {
		score += 1
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	rating.WenHuaScore = score
	if len(details) > 0 {
		rating.WenHuaDetail = strings.Join(details, "; ")
	} else {
		rating.WenHuaDetail = "文化印象一般"
	}
}

func (r *Rater) rateWuXing(rating *NameRating, c1, c2 *ent.Character) {
	if r.fateData == nil {
		rating.WuXingScore = 80
		rating.WuXingDetail = "五行信息良好"
		return
	}

	xiWuxing := r.fateData.WuxingXijiInfo.Xi
	jiWuxing := r.fateData.WuxingXijiInfo.Ji

	score := 70.0
	var details []string

	chars := []*ent.Character{c1, c2}
	for _, c := range chars {
		wx := c.WuXing
		if wx == "" {
			continue
		}

		isXi := wx == xiWuxing
		isJi := wx == jiWuxing

		if isXi {
			score += 12
			details = append(details, fmt.Sprintf("【%s】五行属%s，为喜用神，加分", c.Char, wx))
		} else if isJi {
			score -= 8
			details = append(details, fmt.Sprintf("【%s】五行属%s，为忌神，减分", c.Char, wx))
		} else {
			score += 1
			details = append(details, fmt.Sprintf("【%s】五行属%s，中性", c.Char, wx))
		}
	}

	wx1 := c1.WuXing
	wx2 := c2.WuXing
	if wx1 != "" && wx2 != "" {
		if isSheng(wx1, wx2) || isSheng(wx2, wx1) {
			score += 8
			details = append(details, "五行相生，搭配协调")
		}
		if isKe(wx1, wx2) || isKe(wx2, wx1) {
			score -= 5
			details = append(details, "五行相克，需注意")
		}
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	rating.WuXingScore = score
	if len(details) > 0 {
		rating.WuXingDetail = strings.Join(details, "; ")
	} else {
		rating.WuXingDetail = "五行信息良好"
	}
}

func (r *Rater) rateShengXiao(rating *NameRating, c1, c2 *ent.Character) {
	score := 80.0
	var details []string

	if r.fateData == nil {
		rating.ShengXiaoScore = score
		rating.ShengXiaoDetail = "生肖信息良好"
		return
	}

	zodiac := r.fateData.BaziInfo.Zodiac
	wx1 := c1.WuXing
	wx2 := c2.WuXing
	zodiacWuXing := getZodiacWuXing(zodiac)

	if zodiacWuXing != "" {
		details = append(details, fmt.Sprintf("生肖%s，五行属%s", zodiac, zodiacWuXing))

		if (isSheng(zodiacWuXing, wx1) || isSheng(wx1, zodiacWuXing)) && wx1 != "" {
			score += 7
			details = append(details, fmt.Sprintf("【%s】与生肖五行相生，吉利", c1.Char))
		}
		if (isSheng(zodiacWuXing, wx2) || isSheng(wx2, zodiacWuXing)) && wx2 != "" {
			score += 7
			details = append(details, fmt.Sprintf("【%s】与生肖五行相生，吉利", c2.Char))
		}
		if (isKe(zodiacWuXing, wx1) || isKe(wx1, zodiacWuXing)) && wx1 != "" {
			score -= 5
			details = append(details, fmt.Sprintf("【%s】与生肖五行相克", c1.Char))
		}
		if (isKe(zodiacWuXing, wx2) || isKe(wx2, zodiacWuXing)) && wx2 != "" {
			score -= 5
			details = append(details, fmt.Sprintf("【%s】与生肖五行相克", c2.Char))
		}
	}

	if r.zodiacTaboo != nil {
		if rec, ok := r.zodiacTaboo.LookupZodiac(zodiac); ok {
			f1, t1, covered := r.zodiacTaboo.Hit(rec.Branch, c1.Char)
			f2, t2, _ := r.zodiacTaboo.Hit(rec.Branch, c2.Char)
			score += zodiacGlyphDelta(c1.Char, f1, t1, &details)
			score += zodiacGlyphDelta(c2.Char, f2, t2, &details)
			if !covered {
				details = append(details, fmt.Sprintf("生肖%s喜字资料未覆盖，仅按忌字与五行评估", zodiac))
			}
			details = append(details, "生肖字表="+r.zodiacTaboo.Version())
		}
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	rating.ShengXiaoScore = score
	if len(details) > 0 {
		rating.ShengXiaoDetail = strings.Join(details, "; ")
	} else {
		rating.ShengXiaoDetail = "生肖信息良好"
	}
}

func (r *Rater) rateWuGe(rating *NameRating, c1, c2 *ent.Character) {
	if r.l1 == 0 {
		rating.WuGeScore = 70
		rating.WuGeDetail = "五格数理良好"
		return
	}

	f1 := c1.ScienceStroke
	f2 := c2.ScienceStroke
	ge := wuge.CalcWuGe(r.l1, r.l2, f1, f2)

	tianGe := ge.TianGe()
	renGe := ge.RenGe()
	diGe := ge.DiGe()
	waiGe := ge.WaiGe()
	zongGe := ge.ZongGe()

	tianDaYan := wuge.Find(tianGe)
	renDaYan := wuge.Find(renGe)
	diDaYan := wuge.Find(diGe)
	waiDaYan := wuge.Find(waiGe)
	zongDaYan := wuge.Find(zongGe)

	score := 60.0
	var details []string

	geItems := []struct {
		name   string
		daYan  wuge.DaYan
		weight float64
	}{
		{"天格", tianDaYan, 0.15},
		{"人格", renDaYan, 0.30},
		{"地格", diDaYan, 0.20},
		{"外格", waiDaYan, 0.15},
		{"总格", zongDaYan, 0.20},
	}

	for _, item := range geItems {
		switch item.daYan.Lucky {
		case "吉", "大吉":
			score += 15 * item.weight
		case "半吉":
			score += 8 * item.weight
		default:
			score -= 5 * item.weight
		}
		details = append(details, fmt.Sprintf("%s%d(%s)", item.name, item.daYan.Number, item.daYan.Lucky))
	}

	if zongDaYan.Max {
		score += 5
		details = append(details, "总格为最大好运数")
	}

	sanCaiObj := wuxing.NewSanCai(tianGe, renGe, diGe)
	sanCaiStr := sanCaiObj.String()
	sanCaiLuck, _ := wuxing.GetWuXing(sanCaiStr)
	switch sanCaiLuck {
	case "大吉":
		score += 12
		details = append(details, fmt.Sprintf("三才%s大吉", sanCaiStr))
	case "吉", "吉多于凶":
		score += 8
		details = append(details, fmt.Sprintf("三才%s吉", sanCaiStr))
	case "中吉":
		score += 5
		details = append(details, fmt.Sprintf("三才%s中吉", sanCaiStr))
	case "凶多于吉", "吉凶参半":
		score -= 2
	case "凶", "大凶":
		score -= 6
		details = append(details, fmt.Sprintf("三才%s凶", sanCaiStr))
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	rating.WuGeScore = score
	rating.WuGeDetail = strings.Join(details, "; ")
}

func (r *Rater) rateYinYun(rating *NameRating, c1, c2 *ent.Character) {
	score := 80.0
	var details []string

	pinyin1 := c1.Pinyin
	pinyin2 := c2.Pinyin
	if len(pinyin1) == 0 || len(pinyin2) == 0 {
		rating.YinYunScore = score
		rating.YinYunDetail = "音韵信息良好"
		return
	}

	p1 := pinyin1[0]
	p2 := pinyin2[0]

	tone1 := getTone(p1)
	tone2 := getTone(p2)

	if tone1 != tone2 && tone1 != 0 && tone2 != 0 {
		score += 8
		details = append(details, "两字声调不同，抑扬顿挫")
	} else if tone1 == tone2 && tone1 != 0 {
		score -= 5
		details = append(details, "两字声调相同")
	}

	initial1 := getShengMu(p1)
	initial2 := getShengMu(p2)
	if initial1 != initial2 && initial1 != "" && initial2 != "" {
		score += 5
		details = append(details, "声母不同，发音清晰")
	} else if initial1 == initial2 && initial1 != "" {
		score -= 3
	}

	final1 := getYunMu(p1)
	final2 := getYunMu(p2)
	if final1 != final2 && final1 != "" && final2 != "" {
		score += 4
		details = append(details, "韵母不同，朗朗上口")
	} else if final1 == final2 && final1 != "" {
		score -= 3
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	rating.YinYunScore = score
	if len(details) > 0 {
		rating.YinYunDetail = strings.Join(details, "; ")
	} else {
		rating.YinYunDetail = "音韵信息良好"
	}
}

func (r *Rater) generateInterpret(surname string, c1, c2 *ent.Character, rating *NameRating) string {
	var parts []string

	parts = append(parts, fmt.Sprintf("【%s%s】", surname, c1.Char+c2.Char))

	if r.fateData != nil {
		parts = append(parts, fmt.Sprintf("喜用%s。", r.fateData.WuxingXijiInfo.Xi))
	}

	wx1 := c1.WuXing
	wx2 := c2.WuXing
	if wx1 != "" && wx2 != "" {
		parts = append(parts, fmt.Sprintf("名字五行组合：%s%s", wx1, wx2))
		if r.fateData != nil {
			if wx1 == r.fateData.WuxingXijiInfo.Xi || wx2 == r.fateData.WuxingXijiInfo.Xi {
				parts = append(parts, "与八字喜用神相合。")
			}
		}
	}

	parts = append(parts, fmt.Sprintf("综合评分%.2f分（%s）", rating.TotalScore, rating.Grade))

	return strings.Join(parts, "")
}

func scoreToGrade(score float64) string {
	switch {
	case score >= 90:
		return "上上"
	case score >= 80:
		return "上吉"
	case score >= 70:
		return "中吉"
	case score >= 60:
		return "中平"
	case score >= 50:
		return "中下"
	default:
		return "下下"
	}
}

var shengMap = map[string]string{
	"木": "火", "火": "土", "土": "金", "金": "水", "水": "木",
}

var keMap = map[string]string{
	"木": "土", "土": "水", "水": "火", "火": "金", "金": "木",
}

func isSheng(a, b string) bool {
	if v, ok := shengMap[a]; ok {
		return v == b
	}
	return false
}

func isKe(a, b string) bool {
	if v, ok := keMap[a]; ok {
		return v == b
	}
	return false
}

func getZodiacWuXing(zodiac string) string {
	m := map[string]string{
		"鼠": "水", "牛": "土", "虎": "木", "兔": "木",
		"龙": "土", "蛇": "火", "马": "火", "羊": "土",
		"猴": "金", "鸡": "金", "狗": "土", "猪": "水",
	}
	if v, ok := m[zodiac]; ok {
		return v
	}
	return ""
}

func getTone(pinyin string) int {
	runes := []rune(pinyin)
	if len(runes) == 0 {
		return 0
	}
	last := runes[len(runes)-1]
	if last >= '1' && last <= '4' {
		return int(last - '0')
	}
	return 0
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func getShengMu(pinyin string) string {
	if len(pinyin) == 0 {
		return ""
	}
	shengmuList := []string{"zh", "ch", "sh", "b", "p", "m", "f", "d", "t", "n", "l", "g", "k", "h", "j", "q", "x", "z", "c", "s", "r", "y", "w"}
	for _, sm := range shengmuList {
		if len(pinyin) >= len(sm) && pinyin[:len(sm)] == sm {
			return sm
		}
	}
	return ""
}

func getYunMu(pinyin string) string {
	sm := getShengMu(pinyin)
	if sm == "" {
		return pinyin
	}
	return pinyin[len(sm):]
}

// commonLevelBonus maps the 1-5 common-use levels to a continuous gradient.
func commonLevelBonus(c *ent.Character) float64 {
	switch c.CommonLevel {
	case 1:
		return 5
	case 2:
		return 4
	case 3:
		return 2.5
	case 4:
		return 1
	case 5:
		return 0
	default:
		return 0
	}
}

// meaningBonus rewards substantive character definitions without a binary jump.
func meaningBonus(c *ent.Character) float64 {
	n := len([]rune(strings.TrimSpace(c.Meaning)))
	if n == 0 {
		return 0
	}
	return math.Min(8, 0.5+0.08*float64(n))
}

func zodiacGlyphDelta(glyph string, favored, taboo bool, details *[]string) float64 {
	if taboo {
		*details = append(*details, fmt.Sprintf("【%s】为生肖忌用字，减分", glyph))
		return -9
	}
	if favored {
		*details = append(*details, fmt.Sprintf("【%s】为生肖喜用字，加分", glyph))
		return 9
	}
	return 0
}
