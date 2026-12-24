// A shop's page in the app, on the Shops page: whether SLUXPOP shows the shop,
// its links and QR signs, its pictures and words. The shop changes the same
// things in its back office (apps/vendor/src/ShopPage.tsx), but only here can
// a code be closed or added (docs/shop-links-rules.md).
import { useCallback, useEffect, useMemo, useState } from 'react';
import QRCode from 'qrcode';
import { api, type LinkChannel, type ShopLink, type ShopPageData, type ShopPageInput, type Workspace } from './api';
import { drawQR, drawSign, loadLogo, savePNG } from '../../vendor/src/sign';
import { ImageField } from './ImageField';
import { LangFields } from './Translations';

const CHANNELS: Record<LinkChannel, string> = {
  rich_menu: 'Rich menu',
  facebook: 'Facebook และโซเชียล',
  sign: 'ป้าย QR',
  other: 'ช่องทางอื่น',
};
const num = (n: number) => n.toLocaleString('th-TH');

interface Props {
  shop: Workspace;
  edit: boolean; // shops.edit
  notify: (m: string) => void;
  onAuthError: (e: unknown) => boolean;
}

export function ShopFront({ shop, edit, notify, onAuthError }: Props) {
  const [data, setData] = useState<ShopPageData | null>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const load = useCallback(
    () =>
      api.shopPage(shop.id).then(setData, (e) => {
        if (!onAuthError(e)) setErr((e as Error).message);
      }),
    [shop.id, onAuthError],
  );
  useEffect(() => void load(), [load]);

  /** Runs a change, then shows what the server has. */
  const change = async (what: () => Promise<unknown>, done: string) => {
    setErr('');
    setBusy(true);
    try {
      await what();
      await load();
      notify(done);
      return true;
    } catch (e) {
      if (!onAuthError(e)) setErr((e as Error).message);
      return false;
    } finally {
      setBusy(false);
    }
  };

  if (!data) return err ? <p className="err">{err}</p> : <p className="muted small">กำลังโหลด…</p>;
  const page = data.links.find((l) => l.channel === 'facebook' && !l.note);
  const both = { shop, data, edit, busy, change };
  return (
    <>
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <h3>ใครเห็นร้านนี้</h3>
        {page && (
          <a className="btn ghost small" href={data.nameUrl || page.url} target="_blank" rel="noopener">
            ดูหน้าร้าน
          </a>
        )}
      </div>
      <div className="seg vis-seg" role="group" aria-label="ใครเห็นร้านนี้">
        {[false, true].map((p) => (
          <button
            key={String(p)}
            type="button"
            aria-pressed={data.private === p}
            disabled={!edit || busy}
            onClick={() =>
              data.private !== p &&
              void change(() => api.setShopVisibility(shop.id, p), `ตั้ง ${data.name} เป็น ${p ? 'Private' : 'Public'} แล้ว`)
            }
          >
            {p ? 'Private' : 'Public'}
          </button>
        ))}
      </div>
      <p className="muted small">
        {data.private
          ? 'ไม่ขึ้นในหน้าแรก ค้นหา ใกล้ฉัน แคมเปญ และเว็บไซต์ เข้าได้จากลิงก์หรือ QR ของร้านเท่านั้น และไม่เห็นร้านอื่นในหน้าของร้าน'
          : 'ขึ้นในหน้าแรก ค้นหา ใกล้ฉัน และแคมเปญของ SLUXPOP เข้าจากลิงก์ของร้านเห็นร้านนี้ก่อน ร้านอื่นขึ้นหลังใช้คูปองหรือคูปองหมด'}
      </p>
      {err && (
        <p className="err" role="alert">
          {err}
        </p>
      )}
      <LinkList {...both} />
      <Look key={JSON.stringify(data)} {...both} />
    </>
  );
}

interface Part {
  shop: Workspace;
  data: ShopPageData;
  edit: boolean;
  busy: boolean;
  change: (what: () => Promise<unknown>, done: string) => Promise<boolean>;
}

function LinkList({ shop, data, edit, busy, change }: Part) {
  const [adding, setAdding] = useState(false);
  const [closing, setClosing] = useState('');
  const branch = (id: string) => data.branches.find((b) => b.id === id)?.name ?? '';
  const nameOf = (l: ShopLink) => [CHANNELS[l.channel], branch(l.branchId), l.note].filter(Boolean).join(' · ');
  return (
    <>
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <h3>ลิงก์และ QR</h3>
        {edit && !adding && (
          <button type="button" className="btn ghost small" onClick={() => setAdding(true)}>
            + เพิ่มลิงก์
          </button>
        )}
      </div>
      <p className="muted small">แต่ละช่องทางมีรหัสของตัวเอง ยอดเป็น 30 วันล่าสุด ร้านดาวน์โหลดป้ายเองได้ในหลังบ้านร้าน</p>
      {adding && (
        <AddLink
          data={data}
          busy={busy}
          cancel={() => setAdding(false)}
          add={async (body) => {
            if (await change(() => api.addShopLink(shop.id, body), 'เพิ่มลิงก์แล้ว')) setAdding(false);
          }}
        />
      )}
      <ul className="lines">
        {data.links.map((l) => (
          <li key={l.code}>
            <LinkRow shop={shop} data={data} link={l} name={nameOf(l)} branch={branch(l.branchId)}>
              {edit && closing !== l.code && (
                <button type="button" className="btn danger small" onClick={() => setClosing(l.code)}>
                  ปิดรหัส
                </button>
              )}
            </LinkRow>
            {closing === l.code && (
              <div className="subform">
                <p className="small">
                  ปิดรหัส <strong>{l.code}</strong> แล้วลิงก์และป้ายที่ใช้รหัสนี้เปิดไม่ได้อีก และเปิดกลับไม่ได้
                  {l.channel === 'sign' ? ' ต้องพิมพ์ป้ายใหม่' : ' ต้องเปลี่ยนลิงก์ในทุกที่ที่วางไว้'}
                </p>
                <div className="row">
                  <button
                    type="button"
                    className="btn danger small"
                    disabled={busy}
                    onClick={async () => {
                      if (await change(() => api.closeShopLink(shop.id, l.code, true), 'ปิดรหัสเดิมและออกรหัสใหม่แล้ว')) setClosing('');
                    }}
                  >
                    ปิดแล้วออกรหัสใหม่
                  </button>
                  {l.note && (
                    <button
                      type="button"
                      className="btn danger small"
                      disabled={busy}
                      onClick={async () => {
                        if (await change(() => api.closeShopLink(shop.id, l.code, false), 'ปิดรหัสแล้ว')) setClosing('');
                      }}
                    >
                      ปิดเลย
                    </button>
                  )}
                  <button type="button" className="btn ghost small" onClick={() => setClosing('')}>
                    ยกเลิก
                  </button>
                </div>
              </div>
            )}
          </li>
        ))}
        {data.nameUrl && (
          <li>
            <div className="line link-line">
              <div className="grow">
                <strong>ลิงก์ชื่อร้าน</strong>
                <div className="muted small link-text">{data.nameUrl}</div>
              </div>
              <Copy text={data.nameUrl} />
            </div>
          </li>
        )}
      </ul>
    </>
  );
}

function LinkRow({
  shop,
  data,
  link,
  name,
  branch,
  children,
}: {
  shop: Workspace;
  data: ShopPageData;
  link: ShopLink;
  name: string;
  branch: string;
  children: React.ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const dots = () => QRCode.create(link.url, { errorCorrectionLevel: 'Q' }).modules;
  const sign = async () => {
    setBusy(true);
    const logo = data.logoUrl ? await loadLogo(api.shopLogo(shop.id)) : null;
    savePNG(drawSign({ shop: data.name, branch, code: link.code, dots: dots(), logo }), `sluxpop-sign-${link.code}`);
    setBusy(false);
  };
  return (
    <div className="line link-line">
      <div className="grow">
        <strong>{name}</strong>
        <div className="muted small link-text">{link.url}</div>
        <div className="muted small">
          เปิด {num(link.opens)} ครั้ง · รับคูปอง {num(link.claims)} ใบ
        </div>
      </div>
      <Copy text={link.url} />
      {link.channel === 'sign' ? (
        <button type="button" className="btn ghost small" disabled={busy} onClick={() => void sign()}>
          ดาวน์โหลดป้าย
        </button>
      ) : (
        <button type="button" className="btn ghost small" onClick={() => savePNG(drawQR(dots()), `sluxpop-qr-${link.code}`)}>
          ดาวน์โหลด QR
        </button>
      )}
      {children}
    </div>
  );
}

function Copy({ text }: { text: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="btn ghost small"
      onClick={() =>
        void navigator.clipboard.writeText(text).then(() => {
          setDone(true);
          setTimeout(() => setDone(false), 2000);
        })
      }
    >
      {done ? 'คัดลอกแล้ว' : 'คัดลอก'}
    </button>
  );
}

function AddLink({
  data,
  busy,
  add,
  cancel,
}: {
  data: ShopPageData;
  busy: boolean;
  add: (body: { channel: LinkChannel; branchId: string; note: string }) => Promise<void>;
  cancel: () => void;
}) {
  const [channel, setChannel] = useState<LinkChannel>('sign');
  const [branchId, setBranchId] = useState(data.branches[0]?.id ?? '');
  const [note, setNote] = useState('');
  return (
    <form
      className="subform"
      onSubmit={(e) => {
        e.preventDefault();
        void add({ channel, branchId: channel === 'sign' ? branchId : '', note });
      }}
    >
      <label className="field">
        ชื่อเรียก
        <input
          value={note}
          onChange={(e) => setNote(e.target.value)}
          maxLength={60}
          required
          autoFocus
          placeholder="เช่น โต๊ะ 5, TikTok, ใบปลิวงานเปิดตัว"
        />
      </label>
      <label className="field">
        ช่องทาง
        <select value={channel} onChange={(e) => setChannel(e.target.value as LinkChannel)}>
          {(Object.keys(CHANNELS) as LinkChannel[]).map((c) => (
            <option key={c} value={c}>
              {CHANNELS[c]}
            </option>
          ))}
        </select>
      </label>
      {channel === 'sign' && data.branches.length > 0 && (
        <label className="field">
          สาขา
          <select value={branchId} onChange={(e) => setBranchId(e.target.value)}>
            {data.branches.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
            <option value="">ไม่ระบุสาขา</option>
          </select>
        </label>
      )}
      <div className="row">
        <button className="btn small" disabled={busy || !note.trim()}>
          เพิ่มลิงก์
        </button>
        <button type="button" className="btn ghost small" onClick={cancel}>
          ยกเลิก
        </button>
      </div>
    </form>
  );
}

function Look({ shop, data, edit, busy, change }: Part) {
  const saved = useMemo<ShopPageInput>(
    () => ({ logoUrl: data.logoUrl, coverUrl: data.coverUrl, about: data.about, i18n: data.i18n, lineOa: data.lineOa }),
    [data],
  );
  const [form, setForm] = useState(saved);
  const set = (part: Partial<ShopPageInput>) => setForm((f) => ({ ...f, ...part }));
  return (
    <form
      className="form-part"
      onSubmit={(e) => {
        e.preventDefault();
        void change(() => api.saveShopPage(shop.id, form), 'บันทึกหน้าร้านแล้ว');
      }}
    >
      <h3>รูปและข้อความ</h3>
      <fieldset className="plain-set" disabled={!edit}>
        <ImageField label="โลโก้" value={form.logoUrl} onChange={(logoUrl) => set({ logoUrl })} hint="สี่เหลี่ยมจัตุรัส แสดงเป็นวงกลม" />
        <ImageField
          label="รูปปก"
          value={form.coverUrl}
          onChange={(coverUrl) => set({ coverUrl })}
          hint={!form.coverUrl && data.photoUrl ? 'แนวนอน 16:9 · ยังไม่ใส่ ใช้รูปหน้าร้านจากใบสมัคร' : 'แนวนอน 16:9'}
          wide
        />
        <LangFields
          i18n={form.i18n}
          setI18n={(i18n) => set({ i18n })}
          text={{
            label: 'แนะนำร้าน',
            hint: 'ไม่เกิน 300 ตัวอักษร',
            value: form.about,
            onChange: (about) => set({ about }),
            maxLength: 300,
            rows: 3,
          }}
        />
        <label className="field">
          <span>
            LINE OA ของร้าน <span className="hint">ไม่บังคับ ชวนเพิ่มเพื่อนหลังใช้คูปอง</span>
          </span>
          <input
            value={form.lineOa}
            onChange={(e) => set({ lineOa: e.target.value })}
            placeholder="@padaeng"
            autoComplete="off"
            spellCheck={false}
          />
        </label>
        {edit && (
          <div className="row" style={{ justifyContent: 'flex-end' }}>
            <button className="btn" disabled={busy || JSON.stringify(form) === JSON.stringify(saved)}>
              {busy ? 'กำลังบันทึก…' : 'บันทึกหน้าร้าน'}
            </button>
          </div>
        )}
      </fieldset>
    </form>
  );
}
