package perm

import "slices"

// Shop door: what a shop's own people may do in the shop's back office.
// A member sees only their branches unless they have ShopAllBranches.
const (
	ShopOverview    Perm = "shop.overview"
	ShopCoupons     Perm = "shop.coupons"
	ShopCouponsEdit Perm = "shop.coupons_edit"
	ShopRedeem      Perm = "shop.redeem"
	ShopBranches    Perm = "shop.branches"
	ShopBranchEdit  Perm = "shop.branches_edit"
	ShopAllBranches Perm = "shop.all_branches"
	ShopPage        Perm = "shop.page"
	ShopTeam        Perm = "shop.team"
	ShopBilling     Perm = "shop.billing"
)

// ShopDefs is every shop permission.
var ShopDefs = []Def{
	{Key: ShopOverview, Group: "ร้าน", Label: "ดูภาพรวม: รับสิทธิ์และใช้แล้ว"},
	{Key: ShopCoupons, Group: "ร้าน", Label: "ดูคูปองของร้าน"},
	{Key: ShopCouponsEdit, Group: "ร้าน", Label: "สร้าง แก้ และหยุดแจกคูปอง"},
	{Key: ShopRedeem, Group: "ร้าน", Label: "ยืนยันการใช้คูปองที่หน้าร้าน"},
	{Key: ShopBranches, Group: "ร้าน", Label: "ดูสาขาและรหัสสาขา"},
	{Key: ShopBranchEdit, Group: "ร้าน", Label: "เปิดสาขาใหม่ และปิดสาขาชั่วคราว"},
	{Key: ShopAllBranches, Group: "ร้าน", Label: "เห็นทุกสาขา", Note: "ไม่มีสิทธิ์นี้ = เห็นเฉพาะสาขาที่ได้รับมอบหมาย"},
	{Key: ShopPage, Group: "ร้าน", Label: "แก้หน้าร้าน ดูลิงก์และ QR", Note: "รูป คำแนะนำร้าน และเลือกว่าร้านแสดงใน SLUXPOP หรือไม่"},
	{Key: ShopTeam, Group: "ร้าน", Label: "จัดการทีม: เชิญ เปลี่ยน Role ถอดออก"},
	{Key: ShopBilling, Group: "ร้าน", Label: "ดูแพ็กและบิลของร้าน"},
}

// Built-in shop roles.
const (
	ShopOwner  = "shop_owner"  // Owner Admin: the whole shop
	ShopBranch = "shop_branch" // Branch: the counter of their branches
)

// ForShopRole turns a shop role's stored list into a set; Owner Admin has
// every shop permission, now and later.
func ForShopRole(role string, stored []string) Set {
	s := Set{}
	for _, d := range ShopDefs {
		if role == ShopOwner || slices.Contains(stored, string(d.Key)) {
			s[d.Key] = true
		}
	}
	return s
}

// ShopList is the set in catalog order, for the browser.
func (s Set) ShopList() []Perm {
	out := []Perm{}
	for _, d := range ShopDefs {
		if s[d.Key] {
			out = append(out, d.Key)
		}
	}
	return out
}
