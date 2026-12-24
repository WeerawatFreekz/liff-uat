import { useEffect, useState } from 'react';
import { ApiError, can, vendor, type ActVisit, type HelpBranch, type MyShop, type ShopNotice } from './api';

// What SLUXPOP did for the shop: branch codes changed, branches closed or
// opened, and each time the SLUXPOP team came into the back office.

const when = (s: string) => new Date(s).toLocaleString('th-TH', { dateStyle: 'medium', timeStyle: 'short' });

const ACTIONS: Record<string, string> = {
  'shop.coupon_scan': 'สแกนคูปอง',
  'shop.coupon_undo': 'ยกเลิกการใช้คูปอง',
  'shop.invite_create': 'สร้างลิงก์เชิญ',
  'shop.invite_revoke': 'ยกเลิกลิงก์เชิญ',
  'shop.member_update': 'เปลี่ยน Role หรือสาขาของพนักงาน',
  'shop.page_save': 'แก้หน้าร้าน',
  'shop.visibility': 'เปลี่ยน Public หรือ Private',
  'shop.permission_denied': 'ถูกปฏิเสธเพราะไม่มีสิทธิ์',
};

function actionText(a: string) {
  const [name, result] = a.split(':');
  const label = ACTIONS[name] ?? name;
  return result === 'ok' || name === 'shop.permission_denied' ? label : `${label} (ไม่สำเร็จ)`;
}

export function HelpPage({ shop }: { shop: MyShop }) {
  const [data, setData] = useState<{ branches: HelpBranch[]; notices: ShopNotice[]; visits: ActVisit[] } | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    vendor.help(shop.id).then(setData, (e: ApiError) => setError(e.message));
  }, [shop.id]);

  if (error)
    return (
      <p className="alert bad" role="alert">
        {error}
      </p>
    );
  if (!data) return <p className="muted">กำลังโหลด…</p>;

  const seesCodes = can(shop, 'shop.branches');
  return (
    <>
      <h1>สาขาและแจ้งจาก SLUXPOP</h1>

      {data.branches.length > 0 && (
        <>
          <h2>สาขา</h2>
          <ul className="list">
            {data.branches.map((b) => (
              <li key={b.id} className="branch-line">
                <div>
                  <strong>{b.name}</strong>
                  {b.paused && <div className="muted small">ปิดชั่วคราว: {b.pausedNote}</div>}
                </div>
                <div className="branch-side">
                  {b.paused ? <span className="tag warn">ปิดชั่วคราว</span> : <span className="tag">เปิดอยู่</span>}
                  {seesCodes && b.code && (
                    <span className="code-chip" aria-label={`รหัสยืนยันของ${b.name}`}>
                      {b.code}
                    </span>
                  )}
                </div>
              </li>
            ))}
          </ul>
          {seesCodes && (
            <p className="muted small">รหัสยืนยันของสาขา ให้พนักงานกรอกบนมือถือลูกค้า อย่าบอกลูกค้า ถ้ารหัสหลุด ติดต่อทีมงาน SLUXPOP ให้เปลี่ยนทันที</p>
          )}
        </>
      )}

      <h2>แจ้งเตือน</h2>
      {data.notices.length === 0 ? (
        <p className="muted">ยังไม่มีแจ้งเตือน</p>
      ) : (
        <ul className="list notices">
          {data.notices.map((n) => (
            <li key={n.id}>
              <strong>{n.title}</strong>
              {n.body && <p className="small">{n.body}</p>}
              <div className="muted small">
                {when(n.createdAt)}
                {n.byAdmin && ` · ทีมงาน ${n.byAdmin}`}
              </div>
            </li>
          ))}
        </ul>
      )}

      {can(shop, 'shop.team') && (
        <>
          <h2>ทีมงาน SLUXPOP เข้าหลังบ้านร้าน</h2>
          <p className="muted small">ทีมงานเข้าได้เมื่อมีเหตุผล ครั้งละไม่เกิน 30 นาที ทุกอย่างที่ทำบันทึกไว้ที่นี่</p>
          {data.visits.length === 0 ? (
            <p className="muted">ยังไม่เคยมีทีมงานเข้า</p>
          ) : (
            <ul className="list notices">
              {data.visits.map((v) => (
                <li key={v.id}>
                  <strong>
                    {v.admin} ในฐานะ {v.role === 'shop_owner' ? 'Owner Admin' : `Branch${v.branch ? ` ${v.branch}` : ''}`}
                  </strong>
                  <p className="small">เหตุผล: {v.reason}</p>
                  <p className="small">{v.actions.length ? `สิ่งที่ทำ: ${v.actions.map(actionText).join(', ')}` : 'ไม่ได้แก้ไขอะไร'}</p>
                  <div className="muted small">
                    {when(v.startedAt)} ถึง {when(v.endedAt ?? v.endsAt)}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </>
  );
}
