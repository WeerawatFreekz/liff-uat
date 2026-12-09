package reports

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"
)

var monthNames = []string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน",
	"กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}

// PeriodLabel: "จ. 8 ธ.ค. 69", "จ. 1 ธ.ค. 69 – อา. 7 ธ.ค. 69" or "ธันวาคม 2569".
func PeriodLabel(every string, p Period) string {
	switch every {
	case "month":
		return monthNames[p.From.Month()-1] + " " + itoa(p.From.Year()+543)
	case "week":
		return ThaiDate(p.From) + " – " + ThaiDate(p.LastDay())
	}
	return ThaiDate(p.From)
}

var everyNames = map[string]string{"day": "รายวัน", "week": "รายสัปดาห์", "month": "รายเดือน"}

func EveryName(e string) string { return everyNames[e] }

func Subject(name, every string, p Period) string {
	return "รายงาน" + everyNames[every] + ": " + name + " (" + PeriodLabel(every, p) + ")"
}

var metricNames = map[string]string{"views": "คนกดดู", "claims": "รับคูปอง", "used": "ใช้คูปอง", "rate": "อัตราการใช้"}

var groupNames = map[string]string{"shop": "ร้าน", "campaign": "คูปอง", "category": "หมวด", "source": "ช่องทาง",
	"day": "วัน", "branch": "สาขาที่ใช้", "province": "จังหวัดที่ใช้"}

func comma(n int) string {
	s := itoa(n)
	if n < 0 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

type cell struct {
	Text  string
	Muted bool
}

func (c Counts) cell(m string) cell {
	switch m {
	case "views":
		if c.Views < 0 {
			return cell{"–", true}
		}
		return cell{comma(c.Views), false}
	case "claims":
		if c.Claims < 0 {
			return cell{"–", true}
		}
		return cell{comma(c.Claims), false}
	case "rate":
		if v, ok := c.Rate(); ok {
			return cell{itoa(v) + "%", false}
		}
		return cell{"–", true}
	}
	return cell{comma(c.Used), false}
}

type tile struct {
	Label, Value, Change string
	Up, Down             bool
}

type viewRow struct {
	Label, Sub string
	Cells      []cell
}

type view struct {
	Title, Period, Every, Filters, AdminURL string
	Tiles                                   []tile
	GroupName                               string
	Heads                                   []string
	Rows                                    []viewRow
	More                                    int
	UsedOnly                                bool
	Words                                   []Word
	Watch                                   []watchRow
	Empty                                   bool
}

type watchRow struct {
	Title, Shop, Note string
	Urgent            bool
}

// Labels names the shops, coupons and categories a spec is filtered to, for
// the line under the title.
type Labels struct{ Shops, Campaigns []string }

func change(now, before int) (string, bool, bool) {
	if before == 0 {
		if now == 0 {
			return "เท่าเดิม", false, false
		}
		return "ใหม่", true, false
	}
	d := (now - before) * 100 / before
	switch {
	case d > 0:
		return fmt.Sprintf("+%d%%", d), true, false
	case d < 0:
		return fmt.Sprintf("%d%%", d), false, true
	}
	return "เท่าเดิม", false, false
}

func (r *Result) view(name string, l Labels, adminURL string) view {
	v := view{Title: name, Period: PeriodLabel(r.Every, r.Period), Every: everyNames[r.Every], AdminURL: adminURL,
		UsedOnly: r.Spec.GroupBy == "branch" || r.Spec.GroupBy == "province", Words: r.Words}
	var f []string
	if len(l.Shops) > 0 {
		f = append(f, "ร้าน: "+strings.Join(l.Shops, ", "))
	}
	if len(l.Campaigns) > 0 {
		f = append(f, "คูปอง: "+strings.Join(l.Campaigns, ", "))
	}
	if len(r.Spec.Categories) > 0 {
		var c []string
		for _, x := range r.Spec.Categories {
			c = append(c, CategoryName(x))
		}
		f = append(f, "หมวด: "+strings.Join(c, ", "))
	}
	if len(r.Spec.Sources) > 0 {
		var c []string
		for _, x := range r.Spec.Sources {
			c = append(c, SourceName(x))
		}
		f = append(f, "ช่องทาง: "+strings.Join(c, ", "))
	}
	if len(f) == 0 {
		f = append(f, "ทุกร้าน ทุกคูปอง")
	}
	v.Filters = strings.Join(f, " · ")

	if r.Spec.Opens {
		v.Tiles = append(v.Tiles, tile{Label: "เปิดแอป (ทั้งแอป)", Value: comma(r.Opens)})
	}
	for _, m := range r.Spec.Metrics {
		t := tile{Label: metricNames[m], Value: r.Totals.cell(m).Text}
		if r.Prev != nil {
			switch m {
			case "views":
				t.Change, t.Up, t.Down = change(r.Totals.Views, r.Prev.Views)
			case "claims":
				t.Change, t.Up, t.Down = change(r.Totals.Claims, r.Prev.Claims)
			case "used":
				t.Change, t.Up, t.Down = change(r.Totals.Used, r.Prev.Used)
			case "rate":
				if p, ok := r.Prev.Rate(); ok {
					t.Change = "ก่อนหน้า " + itoa(p) + "%"
				}
			}
		}
		v.Tiles = append(v.Tiles, t)
	}
	if r.Spec.GroupBy != "" {
		v.GroupName = groupNames[r.Spec.GroupBy]
		for _, m := range r.Spec.Metrics {
			v.Heads = append(v.Heads, metricNames[m])
		}
		for _, row := range r.Group {
			vr := viewRow{Label: row.Label, Sub: row.Sub}
			for _, m := range r.Spec.Metrics {
				vr.Cells = append(vr.Cells, row.Counts.cell(m))
			}
			v.Rows = append(v.Rows, vr)
		}
		v.More = r.More
	}
	for _, w := range r.Watch {
		var notes []string
		if w.Closing {
			notes = append(notes, "หมดเขต "+ThaiDate(w.ClosesAt)+" "+w.ClosesAt.In(Thai).Format("15:04"))
		}
		if w.Left*10 <= w.Cap {
			notes = append(notes, fmt.Sprintf("เหลือ %s จาก %s สิทธิ์", comma(w.Left), comma(w.Cap)))
		}
		v.Watch = append(v.Watch, watchRow{w.Title, w.Shop, strings.Join(notes, " · "), w.Left == 0 || w.ClosesAt.Before(time.Now().Add(48*time.Hour))})
	}
	v.Empty = r.Totals.Views == 0 && r.Totals.Claims == 0 && r.Totals.Used == 0
	return v
}

// HTML is the email. Inline styles and tables: what email apps show.
func (r *Result) HTML(name string, l Labels, adminURL string) (string, error) {
	var b bytes.Buffer
	err := emailTmpl.Execute(&b, r.view(name, l, adminURL))
	return b.String(), err
}

// Text is the plain-text part of the email.
func (r *Result) Text(name string, l Labels, adminURL string) string {
	v := r.view(name, l, adminURL)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s: %s\n%s\n\n", v.Title, v.Every, v.Period, v.Filters)
	for _, t := range v.Tiles {
		fmt.Fprintf(&b, "%s: %s", t.Label, t.Value)
		if t.Change != "" {
			fmt.Fprintf(&b, " (%s)", t.Change)
		}
		b.WriteString("\n")
	}
	if len(v.Rows) > 0 {
		fmt.Fprintf(&b, "\nแยกตาม%s (%s)\n", v.GroupName, strings.Join(v.Heads, " / "))
		for _, row := range v.Rows {
			var cs []string
			for _, c := range row.Cells {
				cs = append(cs, c.Text)
			}
			label := row.Label
			if row.Sub != "" {
				label += " (" + row.Sub + ")"
			}
			fmt.Fprintf(&b, "- %s: %s\n", label, strings.Join(cs, " / "))
		}
		if v.More > 0 {
			fmt.Fprintf(&b, "และอีก %d รายการ\n", v.More)
		}
	}
	if len(v.Words) > 0 {
		b.WriteString("\nคำค้นยอดนิยม (ทั้งแอป)\n")
		for _, w := range v.Words {
			fmt.Fprintf(&b, "- %s: %s ครั้ง\n", w.Text, comma(w.N))
		}
	}
	if len(v.Watch) > 0 {
		b.WriteString("\nคูปองที่ต้องจับตา\n")
		for _, w := range v.Watch {
			fmt.Fprintf(&b, "- %s (%s): %s\n", w.Title, w.Shop, w.Note)
		}
	}
	if adminURL != "" {
		fmt.Fprintf(&b, "\nเปิดหลังบ้าน: %s\n", adminURL)
	}
	return b.String()
}

var emailTmpl = template.Must(template.New("email").Parse(`<!DOCTYPE html>
<html lang="th"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:'Noto Sans Thai','Sarabun',Tahoma,Arial,sans-serif;color:#0f172a;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;"><tr><td align="center" style="padding:24px 12px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:640px;background:#ffffff;border-radius:12px;">
<tr><td style="padding:24px 24px 8px;">
<div style="font-size:13px;color:#64748b;">รายงาน{{.Every}} · {{.Period}}</div>
<div style="font-size:22px;font-weight:700;margin-top:4px;">{{.Title}}</div>
<div style="font-size:13px;color:#64748b;margin-top:6px;">{{.Filters}}</div>
</td></tr>
<tr><td style="padding:12px 18px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr>
{{range .Tiles}}<td valign="top" style="padding:6px;"><div style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:10px;padding:12px;">
<div style="font-size:12px;color:#64748b;">{{.Label}}</div>
<div style="font-size:24px;font-weight:700;margin-top:2px;">{{.Value}}</div>
{{if .Change}}<div style="font-size:12px;margin-top:2px;color:{{if .Up}}#15803d{{else if .Down}}#b91c1c{{else}}#64748b{{end}};">{{.Change}}</div>{{end}}
</div></td>{{end}}
</tr></table>
{{if .Empty}}<div style="font-size:13px;color:#64748b;padding:6px;">ช่วงนี้ยังไม่มีคนกดดู รับ หรือใช้คูปองที่ตรงกับรายงานนี้</div>{{end}}
</td></tr>
{{if .Rows}}<tr><td style="padding:8px 24px;">
<div style="font-size:15px;font-weight:700;margin-bottom:8px;">แยกตาม{{.GroupName}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="font-size:13px;border-collapse:collapse;">
<tr><th align="left" style="padding:6px 4px;border-bottom:2px solid #e2e8f0;color:#64748b;font-weight:600;">{{.GroupName}}</th>
{{range .Heads}}<th align="right" style="padding:6px 4px;border-bottom:2px solid #e2e8f0;color:#64748b;font-weight:600;white-space:nowrap;">{{.}}</th>{{end}}</tr>
{{range .Rows}}<tr><td style="padding:7px 4px;border-bottom:1px solid #f1f5f9;">{{.Label}}{{if .Sub}}<div style="font-size:11px;color:#94a3b8;">{{.Sub}}</div>{{end}}</td>
{{range .Cells}}<td align="right" style="padding:7px 4px;border-bottom:1px solid #f1f5f9;white-space:nowrap;{{if .Muted}}color:#94a3b8;{{end}}">{{.Text}}</td>{{end}}</tr>{{end}}
</table>
{{if .More}}<div style="font-size:12px;color:#64748b;margin-top:6px;">และอีก {{.More}} รายการ</div>{{end}}
{{if .UsedOnly}}<div style="font-size:12px;color:#94a3b8;margin-top:6px;">สาขาและจังหวัดรู้ได้ตอนใช้คูปองเท่านั้น ยอดกดดูและรับคูปองจึงแยกแบบนี้ไม่ได้</div>{{end}}
</td></tr>{{end}}
{{if .Words}}<tr><td style="padding:12px 24px 4px;">
<div style="font-size:15px;font-weight:700;margin-bottom:8px;">คำค้นยอดนิยม <span style="font-weight:400;color:#64748b;font-size:12px;">(ทั้งแอป)</span></div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="font-size:13px;">
{{range .Words}}<tr><td style="padding:4px;">{{.Text}}</td><td align="right" style="padding:4px;color:#64748b;">{{.N}} ครั้ง</td></tr>{{end}}
</table></td></tr>{{end}}
{{if .Watch}}<tr><td style="padding:12px 24px 4px;">
<div style="font-size:15px;font-weight:700;margin-bottom:8px;">คูปองที่ต้องจับตา</div>
{{range .Watch}}<div style="padding:8px 10px;margin-bottom:6px;border-radius:8px;background:{{if .Urgent}}#fef2f2{{else}}#fffbeb{{end}};font-size:13px;">
<b>{{.Title}}</b> <span style="color:#64748b;">· {{.Shop}}</span><div style="color:{{if .Urgent}}#b91c1c{{else}}#92400e{{end}};font-size:12px;margin-top:2px;">{{.Note}}</div></div>{{end}}
</td></tr>{{end}}
<tr><td style="padding:16px 24px 24px;font-size:12px;color:#94a3b8;">
{{if .AdminURL}}<a href="{{.AdminURL}}" style="color:#2563eb;">เปิดหลังบ้าน</a> · {{end}}รายงานนี้มีแต่ตัวเลขรวม ไม่มีข้อมูลส่วนตัวของลูกค้า
</td></tr>
</table></td></tr></table>
</body></html>`))
