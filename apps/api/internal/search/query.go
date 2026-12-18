package search

import (
	"regexp"
	"strings"
)

// parsed is what a search text asks for beyond its words.
type parsed struct {
	alts    []string // "กาแฟหรือชา": either is fine; one entry when there is no "or"
	exclude []string // "ไม่เอาบุฟเฟ่ต์": campaigns with these words are left out
	ignored []string // asked for but not searchable yet (a price limit): shown to the person
	soft    []string // preferences that only order results: "cheap", "free"
	browse  string   // "กินอะไรดี": no thing named, show the best of this category
}

var (
	// A price limit ("ไม่เกิน 500", "ต่ำกว่า 300 บาท", "under 200"). Campaigns
	// have no price field yet: the phrase is taken out and reported, never
	// dropped quietly and never matched as text ("500" in "ครบ 500").
	priceRe = regexp.MustCompile(`(?:ราคา\s*)?(?:ไม่เกิน|ต่ำกว่า|ไม่ถึง|น้อยกว่า|under|below|less than|max)\s*\d[\d,.]*\s*(?:บาท|฿|baht|thb)?`)
	// Words after these are not wanted. Thai ones may be written without a
	// space ("ชาบูที่ไม่ใช่บุฟเฟ่ต์"); English ones are whole words.
	excludeRe = regexp.MustCompile(`(?:ที่)?(?:ไม่เอา|ไม่ใช่|ยกเว้น|นอกจาก)|(?:^|\s)(?:except|without|not|no)\s`)
	orRe      = regexp.MustCompile(`หรือ|\s+or\s+|/`)
	// "ไม่แพง", "ราคาถูก": a wish, not a filter. Discounts come first.
	cheapRe = regexp.MustCompile(`ราคาไม่แพง|ไม่แพง|ราคาถูก|ราคาประหยัด|ถูกๆ|คุ้มๆ|คุ้มค่า|cheap`)
	// No thing named, only "what's good": the best of a category.
	browseRes = []struct {
		re       *regexp.Regexp
		category string
	}{
		{regexp.MustCompile(`^(?:วันนี้|มื้อนี้|เย็นนี้|เที่ยงนี้)?(?:กิน|ทาน)(?:ข้าว)?(?:อะไร|ไร)(?:ดี|ดีนะ|ดีอ่ะ|ดีคะ|ดีครับ)?$|^หิว(?:ข้าว)?$`), "food"},
		{regexp.MustCompile(`^(?:ดื่ม|กิน)(?:อะไร|ไร)(?:ดี|เย็นๆ)?(?:ดี)?$|^หิวน้ำ$`), "drink"},
		{regexp.MustCompile(`^(?:ไป)?เที่ยว(?:ไหน|ที่ไหน)ดี$`), "travel"},
	}
	// What a place is says nothing more than its name: "สถานีอารีย์", "ตำบลท่าเรือ".
	placeKindRe = regexp.MustCompile(`(^|\s)(?:สถานี(?:รถไฟฟ้า)?|อำเภอ|ตำบล)\s*([ก-ฮเ-ไ][ก-๙]+)`)
	// "1+1" on a coupon is "1 แถม 1" (buy one, get one).
	plusRe = regexp.MustCompile(`(\d)\s*\+\s*(\d)`)
)

// parseQuery reads price limits, exclusions and "or" out of a normalized text.
func parseQuery(text string) parsed {
	var p parsed
	text = plusRe.ReplaceAllString(text, "$1 แถม $2")
	text = placeKindRe.ReplaceAllString(text, "$1$2")
	for _, b := range browseRes {
		if b.re.MatchString(compact(text)) {
			p.browse = b.category
			return p
		}
	}
	// A preference is taken out only when something else is asked for: "ถูก"
	// alone is still searched (ถูก ~ ส่วนลด).
	if rest := strings.TrimSpace(cheapRe.ReplaceAllString(text, " ")); rest != text && rest != "" {
		p.soft = append(p.soft, "cheap")
		text = rest
	}
	for _, m := range priceRe.FindAllString(text, -1) {
		p.ignored = append(p.ignored, strings.TrimSpace(m))
	}
	text = strings.TrimSpace(priceRe.ReplaceAllString(text, " "))

	if loc := excludeRe.FindStringIndex(text); loc != nil {
		for _, w := range strings.Fields(orRe.ReplaceAllString(text[loc[1]:], " ")) {
			if w = strings.TrimSpace(w); w != "" {
				p.exclude = append(p.exclude, w)
			}
		}
		text = strings.TrimSpace(text[:loc[0]])
	}

	for _, a := range orRe.Split(text, -1) {
		if a = Normalize(a); a != "" {
			p.alts = append(p.alts, a)
		}
	}
	if len(p.alts) == 0 && text != "" {
		p.alts = []string{Normalize(text)}
	}
	return p
}
