import type { RedeemEvent } from './api';

// How a coupon was confirmed: redemption_events.method on the server.
// '' is from before the ways were kept apart.
const SHORT: Record<string, string> = {
  branch_code: 'รหัสสาขา',
  shop_code: 'รหัสกลางของร้าน',
  tap: 'กดยืนยัน (ร้านไม่ตั้งรหัส)',
  self: 'ลูกค้ากดเอง',
  admin: 'Admin',
  scan: 'สแกน QR',
  auto: 'หมดเวลา (อัตโนมัติ)',
};

/** One or two words, for tables and CSV. */
export function usedHow(method: string): string {
  return SHORT[method] ?? (method ? method : 'กดรหัส (ก่อนแยกวิธี)');
}

/** What happened, for the history of one coupon. */
export const eventName = (e: RedeemEvent): string =>
  e.action === 'started' ? 'กดใช้ เริ่มจับเวลา' : e.action === 'used' ? 'ใช้แล้ว' : 'เปลี่ยนเป็นยังไม่ใช้';

/** A whole line for the history of one coupon. */
export function eventBy(e: RedeemEvent): string {
  if (e.action === 'started') return 'ลูกค้า';
  const m = e.method || (e.actor === 'customer-self' ? 'self' : e.actor === 'customer' ? '' : 'admin');
  const who: Record<string, string> = {
    branch_code: 'พนักงานกดรหัสสาขาบนมือถือลูกค้า',
    shop_code: 'พนักงานกดรหัสกลางของร้านบนมือถือลูกค้า',
    tap: 'กดยืนยันบนมือถือลูกค้า (ร้านไม่ได้ตั้งรหัส)',
    self: 'ลูกค้ากด "ฉันใช้แล้ว" (ใช้ผ่านเว็บ/แอป)',
    scan: 'พนักงานสแกน QR',
    auto: 'ระบบประทับให้เมื่อหมดเวลาหลังกดใช้',
    admin: `Admin ${e.actor}`,
    '': 'พนักงานกดรหัสบนมือถือลูกค้า (ก่อนแยกวิธี)',
  };
  return [who[m] ?? m, e.branch && `สาขา${e.branch}`, e.note && `"${e.note}"`].filter(Boolean).join(' · ');
}
