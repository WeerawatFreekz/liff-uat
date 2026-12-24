// Package perm is the list of permissions. A role is a named set of them,
// kept in the roles table and edited by a Super Admin; code only ever asks
// "does this person have permission X", never "is this person role Y".
// What is not granted is refused.
package perm

import "slices"

// Perm is one permission key, e.g. "customers.view".
type Perm string

// Admin door.
const (
	CampaignsView   Perm = "campaigns.view"
	CampaignsEdit   Perm = "campaigns.edit"
	ClaimsView      Perm = "claims.view"
	ClaimsRedeem    Perm = "claims.redeem"
	ShopsView       Perm = "shops.view"
	ShopsEdit       Perm = "shops.edit"
	ShopsApprove    Perm = "shops.approve"
	ShopsAccounts   Perm = "shops.accounts"
	ShopsActAs      Perm = "shops.act_as"
	CustomersView   Perm = "customers.view"
	CustomersPhone  Perm = "customers.phone"
	CustomersManage Perm = "customers.manage"
	CustomersDelete Perm = "customers.delete"
	ReportsManage   Perm = "reports.manage"
	HomeEdit        Perm = "home.edit"
	SearchEdit      Perm = "search.edit"
	ContentEdit     Perm = "content.edit"
	ScreensManage   Perm = "screens.manage"
	SystemView      Perm = "system.view"
	SystemPause     Perm = "system.pause"
	SystemOTPBudget Perm = "system.otp_budget"
	LinksDomains    Perm = "links.domains"
	AdminsManage    Perm = "admins.manage"
)

// Def describes a permission for the role editor.
type Def struct {
	Key       Perm   `json:"key"`
	Group     string `json:"group"`
	Label     string `json:"label"`
	Note      string `json:"note,omitempty"`
	SuperOnly bool   `json:"superOnly,omitempty"` // only the Super Admin role has it; it cannot be given to another role
	Token     bool   `json:"-"`                   // the ADMIN_TOKEN script may use it
}

// AdminDefs is every Admin permission, in the order the editor shows them.
var AdminDefs = []Def{
	{Key: CampaignsView, Group: "คูปองและแคมเปญ", Label: "ดูคูปองและแคมเปญ", Token: true},
	{Key: CampaignsEdit, Group: "คูปองและแคมเปญ", Label: "สร้างและแก้คูปอง แคมเปญ รูป และคำค้น", Note: "ให้คู่กับ ดูร้านและสาขา เพื่อเลือกสาขาในฟอร์มได้", Token: true},
	{Key: ClaimsView, Group: "คูปองและแคมเปญ", Label: "ดูผู้รับสิทธิ์ รหัสคูปอง และประวัติการใช้", Token: true},
	{Key: ClaimsRedeem, Group: "คูปองและแคมเปญ", Label: "แก้สถานะใช้แล้ว / ยังไม่ใช้", Note: "ต้องใส่เหตุผลทุกครั้ง", Token: true},
	{Key: ShopsView, Group: "ร้านค้า", Label: "ดูร้านและสาขา", Token: true},
	{Key: ShopsEdit, Group: "ร้านค้า", Label: "เพิ่มและแก้ร้าน สาขา รหัสสาขา และชื่อลิงก์", Token: true},
	{Key: ShopsApprove, Group: "ร้านค้า", Label: "ตรวจและอนุมัติร้านที่สมัคร"},
	{Key: ShopsAccounts, Group: "ร้านค้า", Label: "จัดการทีมร้าน: ส่งลิงก์เข้าใช้ เปลี่ยน Role ย้ายเจ้าของ ถอดคน", Note: "ต้องใส่รหัส 6 หลักและเหตุผลทุกครั้ง"},
	{Key: ShopsActAs, Group: "ร้านค้า", Label: "เข้าแทนร้านในหลังบ้านร้าน (ในฐานะ Owner Admin หรือ Branch)", Note: "ต้องใส่เหตุผลทุกครั้ง ครั้งละไม่เกิน 30 นาที ร้านเห็นประวัติ"},
	{Key: CustomersView, Group: "ลูกค้า", Label: "ค้นหาและดูข้อมูลลูกค้า", Note: "เห็นเบอร์แบบปิดบางส่วน"},
	{Key: CustomersPhone, Group: "ลูกค้า", Label: "ดูเบอร์โทรเต็ม", Note: "ทุกครั้งลง Activity log"},
	{Key: CustomersManage, Group: "ลูกค้า", Label: "ช่วยลูกค้า: ปลดล็อก OTP ออกจากระบบ รีเซ็ตเบอร์ ระงับ แก้วันเกิด คืนสิทธิ์"},
	{Key: CustomersDelete, Group: "ลูกค้า", Label: "ลบบัญชีลูกค้า"},
	{Key: ReportsManage, Group: "รายงาน", Label: "ตั้งรายงานทางอีเมล"},
	{Key: HomeEdit, Group: "แอปลูกค้า", Label: "จัดหน้า Homepage และใกล้ฉัน", Token: true},
	{Key: SearchEdit, Group: "แอปลูกค้า", Label: "พจนานุกรมการค้นหา", Token: true},
	{Key: ContentEdit, Group: "แอปลูกค้า", Label: "ข้อความในแอป SEO สถานที่ และชื่อลิงก์", Token: true},
	{Key: ScreensManage, Group: "ระบบ", Label: "จอแสดงผล (TV)", Token: true},
	{Key: SystemView, Group: "ระบบ", Label: "ดูสถานะระบบ", Token: true},
	{Key: SystemPause, Group: "ระบบ", Label: "หยุดรับสิทธิ์ทั้งระบบ", SuperOnly: true},
	{Key: SystemOTPBudget, Group: "ระบบ", Label: "ปรับเพดานงบ OTP (ค่า SMS)", Note: "ต้องใส่รหัส 6 หลักทุกครั้ง", SuperOnly: true},
	{Key: LinksDomains, Group: "ระบบ", Label: "โดเมนที่ลิงก์ในคูปองไปได้", SuperOnly: true},
	{Key: AdminsManage, Group: "ระบบ", Label: "ผู้ใช้งาน Role และการเข้าสู่ระบบของ Admin", SuperOnly: true},
}

// SuperAdmin is the built-in role that has every Admin permission, now and
// any added later. It cannot be changed or deleted.
const SuperAdmin = "owner"

// Set is the permissions one person has.
type Set map[Perm]bool

// Has reports whether p is in the set.
func (s Set) Has(p Perm) bool { return s[p] }

// List is the set in catalog order, for the browser.
func (s Set) List() []Perm {
	out := []Perm{}
	for _, d := range AdminDefs {
		if s[d.Key] {
			out = append(out, d.Key)
		}
	}
	return out
}

// ForRole turns a role's stored list into a set. Unknown keys (a permission
// removed from the code) are ignored; Super Admin has everything.
func ForRole(role string, stored []string) Set {
	s := Set{}
	for _, d := range AdminDefs {
		if role == SuperAdmin || (!d.SuperOnly && slices.Contains(stored, string(d.Key))) {
			s[d.Key] = true
		}
	}
	return s
}

// ForToken is what the ADMIN_TOKEN script may do: what it could before roles.
func ForToken() Set {
	s := Set{}
	for _, d := range AdminDefs {
		if d.Token {
			s[d.Key] = true
		}
	}
	return s
}

// Grantable checks a list a Super Admin wants to give a role: every key known
// and none reserved for Super Admin. It returns the first bad key.
func Grantable(keys []string) (string, bool) {
	for _, k := range keys {
		i := slices.IndexFunc(AdminDefs, func(d Def) bool { return string(d.Key) == k })
		if i < 0 || AdminDefs[i].SuperOnly {
			return k, false
		}
	}
	return "", true
}
