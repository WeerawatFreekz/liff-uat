package apptexts

// The file for translators: they fill in the yellow columns and leave empty
// what is good. Reading goes by the headings, so columns may be moved or added.

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	hThai    = "ไทย (ต้นฉบับ)" // the text in the code: which text the row is about
	hComment = "ความเห็น / คำถามของผู้แปล"
)

var (
	hNow     = map[string]string{"th": "ไทย ปัจจุบัน", "en": "อังกฤษ ปัจจุบัน", "zh": "จีนตัวย่อ ปัจจุบัน"}
	hNew     = map[string]string{"th": "ไทย ที่แก้", "en": "อังกฤษ ที่แก้", "zh": "จีนตัวย่อ ที่แก้"}
	sheets   = []string{"ข้อความในแอป", "ภาคและจังหวัด"}
	varNames = map[string]string{
		"{n}": "ตัวเลข", "{time}": "เวลา", "{date}": "วันที่และเวลา", "{to}": "เบอร์โทรที่ปิดบางหลัก", "{places}": "รายชื่อสถานที่หรือสาขา",
		"{name}": "ชื่อสาขา", "{code}": "รหัสคูปอง", "{distance}": "ระยะทาง", "{q}": "คำที่ลูกค้าค้น", "{words}": "รายการคำ", "{category}": "ชื่อหมวด",
	}
	guide = []string{
		`1. แก้เฉพาะช่องสีเหลือง: "ที่แก้" และ "ความเห็น" คำแปลเดิมที่ใช้ได้แล้วให้เว้นว่าง`,
		`2. แปลจากความหมายของภาษาไทย ให้อ่านเหมือนแอปที่เจ้าของภาษาเขียนเอง ไม่ต้องแปลคำต่อคำ`,
		`3. คำใน { } เช่น {n} หรือ {date} คือข้อมูลที่ระบบเติมให้ ต้องคงไว้ทุกตัวอักษร ย้ายตำแหน่งในประโยคได้`,
		`4. [day|days] ในภาษาอังกฤษ คือ เอกพจน์|พหูพจน์ แก้คำได้ แต่คงเครื่องหมาย [ | ] ไว้`,
		`5. ปุ่ม เมนู และป้าย ควรสั้นใกล้เคียงของเดิม เพราะพื้นที่บนมือถือจำกัด`,
		`6. แถวที่ช่องไทยเป็นสีชมพู คือข้อความยินยอมหรือความเป็นส่วนตัว ต้องมีความหมายตรงกับภาษาไทยทุกประเด็น`,
		`7. ช่อง "ไทย ที่แก้" ใช้เมื่อต้องการเปลี่ยนข้อความไทยในแอป ผู้แปลที่เห็นว่าไทยควรแก้ ให้เขียนในช่องความเห็น`,
		`8. ช่อง "ตรวจอัตโนมัติ" จะเตือนเมื่อข้อความที่แก้ขาด { }`,
		`9. ห้ามแก้หัวตารางและช่องสุดท้าย "ไทย (ต้นฉบับ)" ระบบใช้ช่องนี้หาว่าเป็นข้อความไหน`,
	}
	glossary = [][]any{
		{"คำไทย", "ความหมายในแอปนี้", "อังกฤษที่ใช้อยู่", "จีนที่ใช้อยู่"},
		{"คูปอง", "ข้อเสนอ 1 อย่างของร้าน 1 ร้าน", "coupon", "优惠券"},
		{"สิทธิ์", `คูปอง 1 ใบที่ลูกค้ารับได้ จึงแปลเป็น "คูปอง" ไม่ใช่ right`, "coupon", "优惠券 / 张"},
		{"รับสิทธิ์", "กดรับคูปอง ไม่เสียเงิน", "get / claim", "领取"},
		{"ใช้สิทธิ์", "ใช้คูปองที่ร้าน โดยพนักงานกดยืนยัน", "use", "使用"},
		{"แคมเปญ", "กลุ่มของคูปองหลายใบ อาจมาจากหลายร้าน", "campaign", "活动"},
		{"สาขา", "สาขาของร้าน", "branch", "分店"},
		{"จังหวัด", "จังหวัดของไทย", "province", "府"},
		{"รหัส OTP", "รหัสยืนยันเบอร์ที่ส่งทาง SMS", "OTP / code", "验证码"},
		{"รหัสคูปอง", "รหัสหรือ QR ที่พนักงานสแกน", "coupon code", "优惠码"},
	}
)

func noteFor(t Text) string {
	var n []string
	if t.Legal {
		n = append(n, "ข้อความกฎหมาย/ความเป็นส่วนตัว: ห้ามเพิ่มหรือลดความหมาย")
	}
	if t.Note != "" {
		n = append(n, t.Note)
	}
	if vs := vars(t.Thai); len(vs) > 0 {
		for i, v := range vs {
			vs[i] = v + " = " + varNames[v]
		}
		n = append(n, "ต้องคงไว้: "+strings.Join(vs, ", "))
	}
	if strings.Contains(t.En, "[") {
		n = append(n, "อังกฤษ [เอกพจน์|พหูพจน์] ระบบเลือกตามตัวเลข")
	}
	return strings.Join(n, "\n")
}

// book keeps the first error, so writing cells stays readable.
type book struct {
	*excelize.File
	err error
}

func (b *book) do(err error) {
	if b.err == nil {
		b.err = err
	}
}

func (b *book) style(color, fill, font string, bold, wrap bool) int {
	st := &excelize.Style{
		Font:      &excelize.Font{Family: font, Size: 10, Bold: bold, Color: color},
		Alignment: &excelize.Alignment{WrapText: wrap, Vertical: "top"},
	}
	if wrap { // in a table
		st.Border = []excelize.Border{{Type: "bottom", Color: "DDDDDD", Style: 1}}
	}
	if fill != "" {
		st.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{fill}}
	}
	id, err := b.NewStyle(st)
	b.do(err)
	return id
}

// Write makes the file, with what customers read now.
func Write(w io.Writer, now Changes) error {
	b := &book{File: excelize.NewFile()}
	defer b.Close()
	const arial, yahei = "Arial", "Microsoft YaHei"
	head, headEdit := b.style("FFFFFF", "3A2530", arial, true, true), b.style("FFFFFF", "B7791F", arial, true, true)
	plain, gray, red := b.style("000000", "", arial, false, true), b.style("777777", "", arial, false, true), b.style("C0143C", "", arial, false, true)
	edit, legal := b.style("000000", "FFF9DB", arial, false, true), b.style("000000", "FDE8EC", arial, false, true)
	zh, zhEdit := b.style("000000", "", yahei, false, true), b.style("000000", "FFF9DB", yahei, false, true)
	title, line := b.style("000000", "", arial, true, false), b.style("000000", "", arial, false, false)

	info := "อ่านก่อน"
	b.do(b.SetSheetName("Sheet1", info))
	b.do(b.SetColWidth(info, "A", "A", 26))
	b.do(b.SetColWidth(info, "B", "D", 46))
	row := 1
	put := func(style int, cells ...any) {
		b.do(b.SetSheetRow(info, fmt.Sprintf("A%d", row), &cells))
		b.do(b.SetCellStyle(info, fmt.Sprintf("A%d", row), fmt.Sprintf("%c%d", 'A'+len(cells)-1, row), style))
		row++
	}
	put(title, "ตรวจคำแปลแอปคูปองใน LINE: ไทย / อังกฤษ / จีนตัวย่อ")
	row++
	put(title, "วิธีกรอก")
	for _, g := range guide {
		put(line, g)
	}
	row++
	// Headings of its own: an example must not be read as a translation.
	put(title, "ตัวอย่างการกรอก")
	put(head, "", "ไทย", "ปัจจุบัน", "ที่แก้")
	put(edit, "ตัวอย่าง", "เหลือ {n} ครั้ง", "{n} [try|tries] left", "{n} [attempt|attempts] left")
	row++
	put(title, "คำหลัก (ควรใช้คำเดียวกันทั้งแอป)")
	for i, g := range glossary {
		if i == 0 {
			put(head, g...)
		} else {
			put(plain, g...)
		}
	}

	cols := []struct {
		name  string
		width float64
		style int
	}{
		{"รหัส", 8, gray}, {"หน้าจอ", 16, gray}, {hNow["th"], 42, plain}, {hNew["th"], 34, edit},
		{hNow["en"], 42, plain}, {hNew["en"], 42, edit}, {hNow["zh"], 34, zh}, {hNew["zh"], 34, zhEdit},
		{"คำอธิบายสำหรับผู้แปล", 38, gray}, {hComment, 30, edit}, {"ตรวจอัตโนมัติ", 22, red}, {hThai, 42, gray},
	}
	for n, sheet := range sheets {
		_, err := b.NewSheet(sheet)
		b.do(err)
		for i, c := range cols {
			col := string(rune('A' + i))
			b.do(b.SetColWidth(sheet, col, col, c.width))
			b.do(b.SetCellStr(sheet, col+"1", c.name))
			st := head
			if c.style == edit || c.style == zhEdit {
				st = headEdit
			}
			b.do(b.SetCellStyle(sheet, col+"1", col+"1", st))
		}
		r := 1
		for _, s := range Sections {
			if s.Sheet != n {
				continue
			}
			for _, t := range s.Texts {
				r++
				note := noteFor(t)
				th, en, cn := now.In("th", t), now.In("en", t), now.In("zh", t)
				for i, v := range []string{fmt.Sprintf("%c%03d", "AP"[n], r-1), s.Name, th, "", en, "", cn, "", note, "", "", t.Thai} {
					cell := fmt.Sprintf("%c%d", 'A'+i, r)
					if v != "" {
						b.do(b.SetCellStr(sheet, cell, v))
					}
					st := cols[i].style
					if t.Legal && i == 2 {
						st = legal
					}
					b.do(b.SetCellStyle(sheet, cell, cell, st))
				}
				var check []string
				for _, c := range [][2]string{{"D", "ไทย"}, {"F", "อังกฤษ"}, {"H", "จีน"}} {
					for _, v := range vars(t.Thai) {
						check = append(check, fmt.Sprintf(`IF(AND(LEN(%[1]s%[2]d)>0,ISERROR(FIND("%[3]s",%[1]s%[2]d))),"%[4]sขาด %[3]s ","")`, c[0], r, v, c[1]))
					}
				}
				if len(check) > 0 {
					b.do(b.SetCellFormula(sheet, fmt.Sprintf("K%d", r), strings.Join(check, "&")))
				}
				// Rows do not grow by themselves; Chinese letters are twice as wide.
				lines := max(rows(th, 38, 1), rows(t.Thai, 38, 1), rows(en, 40, 1), rows(cn, 32, 2), rows(note, 36, 1))
				b.do(b.SetRowHeight(sheet, r, float64(8+15*lines)))
			}
		}
		b.do(b.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 3, YSplit: 1, TopLeftCell: "D2", ActivePane: "bottomRight"}))
		b.do(b.AutoFilter(sheet, fmt.Sprintf("A1:L%d", r), nil))
	}
	full := true
	b.do(b.SetCalcProps(&excelize.CalcPropsOptions{FullCalcOnLoad: &full}))
	if b.err != nil {
		return b.err
	}
	return b.File.Write(w)
}

func rows(s string, perLine, width int) int {
	n := 0
	for part := range strings.SplitSeq(s, "\n") {
		n += max(1, (utf8.RuneCountInString(part)*width+perLine-1)/perLine)
	}
	return n
}

// Row of a file a translator has been at.
type Row struct {
	Sheet   string
	Line    int
	Thai    string
	New     map[string]string // by language; only what is filled in
	Comment string
}

var (
	ErrNotExcel = errors.New("not an Excel file")
	ErrNoTable  = errors.New("no table with our headings")
)

const maxRows = 5000

// Read returns the rows with a translation or a comment in them.
func Read(r io.Reader) ([]Row, error) {
	const limit = 32 << 20 // unpacked; both, so that nothing is written to disk
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: limit, UnzipXMLSizeLimit: limit})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotExcel, err)
	}
	defer f.Close()
	var out []Row
	found := false
	for _, sheet := range f.GetSheetList() {
		it, err := f.Rows(sheet)
		if err != nil {
			continue // a chart
		}
		var head []string
		for line := 1; line <= maxRows && it.Next(); line++ {
			cells, err := it.Columns()
			if err != nil {
				it.Close()
				return nil, fmt.Errorf("%w: %v", ErrNotExcel, err)
			}
			for i := range cells {
				cells[i] = strings.TrimSpace(strings.ReplaceAll(cells[i], " ", " "))
			}
			if head == nil {
				// The first row only: the guide in an older file shows an example further down.
				if !slices.Contains(cells, hThai) || !slices.ContainsFunc(Langs, func(l string) bool { return slices.Contains(cells, hNew[l]) }) {
					break
				}
				head, found = cells, true
				continue
			}
			get := func(h string) string {
				if i := slices.Index(head, h); i >= 0 && i < len(cells) {
					return cells[i]
				}
				return ""
			}
			row := Row{Sheet: sheet, Line: line, Thai: get(hThai), Comment: get(hComment), New: map[string]string{}}
			for _, l := range Langs {
				if s := get(hNew[l]); s != "" {
					row.New[l] = s
				}
			}
			if len(row.New) > 0 || row.Comment != "" {
				out = append(out, row)
			}
		}
		it.Close()
	}
	if !found {
		return nil, ErrNoTable
	}
	return out, nil
}
