// The shop's page in the app: its pictures and words, whether SLUXPOP shows
// it, and the links and QR signs that lead to it. Codes are closed and made
// anew by SLUXPOP only (docs/shop-links-rules.md).
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import QRCode from 'qrcode';
import { ApiError, vendor, type MyShop, type ShopLink, type ShopPageData, type ShopPageInput } from './api';
import { Crop, openPicture } from './Crop';
import { drawQR, drawSign, loadLogo, savePNG } from './sign';

const LANGS = [
  ['th', 'ไทย'],
  ['en', 'English'],
  ['zh', '中文'],
] as const;
type Lang = (typeof LANGS)[number][0];
const LONGEST = { th: 300, en: 600, zh: 600 };
const n = (x: number) => x.toLocaleString('th-TH');

export function ShopPagePage({ shop }: { shop: MyShop }) {
  const [data, setData] = useState<ShopPageData | null>(null);
  const [error, setError] = useState('');
  const load = useCallback(() => vendor.page(shop.id).then(setData, (e: ApiError) => setError(e.message)), [shop.id]);
  useEffect(() => void load(), [load]);

  if (error)
    return (
      <p className="alert bad" role="alert">
        {error}
      </p>
    );
  if (!data) return <p className="muted">กำลังโหลด…</p>;
  const page = data.links.find((l) => l.channel === 'facebook' && !l.note);
  return (
    <>
      <div className="head-row">
        <div>
          <h1>หน้าร้านและ QR</h1>
          <p className="muted">หน้าที่ลูกค้าเห็นเมื่อเปิดลิงก์หรือสแกน QR ของร้าน</p>
        </div>
        {page && (
          <a className="btn ghost" href={data.nameUrl || page.url} target="_blank" rel="noopener">
            ดูหน้าร้าน
          </a>
        )}
      </div>
      <Visibility shop={shop} value={data.private} onSaved={(p) => setData({ ...data, private: p })} />
      <Signs shop={shop} data={data} />
      <Links data={data} />
      <Look shop={shop} data={data} onSaved={load} />
    </>
  );
}

function Visibility({ shop, value, onSaved }: { shop: MyShop; value: boolean; onSaved: (p: boolean) => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const choose = async (p: boolean) => {
    setBusy(true);
    setError('');
    try {
      await vendor.setVisibility(shop.id, p);
      onSaved(p);
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  const option = (p: boolean, name: string, lines: string[]) => (
    <label className="choice">
      <input type="radio" name="visibility" checked={value === p} disabled={busy} onChange={() => void choose(p)} />
      <span>
        <strong>{name}</strong>
        {lines.map((l) => (
          <span className="muted small" key={l}>
            {l}
          </span>
        ))}
      </span>
    </label>
  );
  return (
    <>
      <h2 id="vis">ใครเห็นร้านนี้</h2>
      <div className="choices two" role="radiogroup" aria-labelledby="vis">
        {option(false, 'Public', [
          'ขึ้นในหน้าแรก ค้นหา ใกล้ฉัน และแคมเปญของ SLUXPOP',
          'เข้าจากลิงก์หรือ QR ของร้าน เห็นร้านนี้ก่อน ร้านอื่นคนละประเภทขึ้นหลังใช้คูปองหรือคูปองหมด',
        ])}
        {option(true, 'Private', [
          'ไม่ขึ้นใน SLUXPOP เข้าได้จากลิงก์หรือ QR ของร้านเท่านั้น',
          'ลูกค้าไม่เห็นร้านอื่นในหน้าของร้าน แม้ใช้คูปองแล้ว',
          'คนที่ได้ลิงก์ต่อยังเปิดได้',
        ])}
      </div>
      <p className="muted small" role="status">
        {busy ? 'กำลังบันทึก…' : 'เปลี่ยนแล้วมีผลทันที คูปองที่ลูกค้ารับไปแล้วยังใช้ได้ตามปกติ'}
      </p>
      {error && (
        <p className="alert bad" role="alert">
          {error}
        </p>
      )}
    </>
  );
}

function Signs({ shop, data }: { shop: MyShop; data: ShopPageData }) {
  const signs = useMemo(() => data.links.filter((l) => l.channel === 'sign'), [data.links]);
  const [code, setCode] = useState('');
  const sign = signs.find((l) => l.code === code) ?? signs[0];
  const branch = data.branches.find((b) => b.id === sign?.branchId)?.name ?? '';
  const [logo, setLogo] = useState<HTMLImageElement | null | undefined>(undefined); // undefined = loading
  const [preview, setPreview] = useState('');

  useEffect(() => {
    let on = true;
    setLogo(undefined);
    void loadLogo(data.logoUrl ? vendor.logo(shop.id) : Promise.resolve({ data: '' })).then((im) => on && setLogo(im));
    return () => void (on = false);
  }, [shop.id, data.logoUrl]);

  const parts = useMemo(
    () =>
      sign && {
        shop: data.name,
        branch,
        code: sign.code,
        dots: QRCode.create(sign.url, { errorCorrectionLevel: 'Q' }).modules,
        logo: logo ?? null,
      },
    [sign, branch, data.name, logo],
  );
  useEffect(() => {
    let on = true;
    if (parts && logo !== undefined) void document.fonts.ready.then(() => on && setPreview(drawSign(parts, 0.6).toDataURL()));
    return () => void (on = false);
  }, [parts, logo]);

  if (!sign || !parts) return null;
  const label = (l: ShopLink) => [data.branches.find((b) => b.id === l.branchId)?.name, l.note].filter(Boolean).join(' · ') || 'ป้ายของร้าน';
  return (
    <>
      <h2>ป้าย QR หน้าร้าน</h2>
      <p className="muted">ลูกค้าสแกนแล้วเจอหน้าร้านทันที และเลือกสาขาให้แล้ว ใช้ป้ายของสาขาไหนวางที่สาขานั้น</p>
      {signs.length > 1 && (
        <label className="field pick">
          ป้ายของ
          <select value={sign.code} onChange={(e) => setCode(e.target.value)}>
            {signs.map((l) => (
              <option key={l.code} value={l.code}>
                {label(l)}
              </option>
            ))}
          </select>
        </label>
      )}
      <div className="sign-row card">
        <div className="sign-view">{preview && <img src={preview} alt={`ป้าย QR ${label(sign)}`} />}</div>
        <div className="sign-side">
          <p>
            <strong>{label(sign)}</strong>
            <br />
            <span className="muted small">
              30 วันล่าสุด เปิด {n(sign.opens)} ครั้ง รับคูปอง {n(sign.claims)} ใบ
            </span>
          </p>
          <button className="btn" disabled={!preview} onClick={() => savePNG(drawSign(parts), `sluxpop-sign-${sign.code}`)}>
            ดาวน์โหลดป้าย (A6 ถึง A4)
          </button>
          <button className="btn ghost" onClick={() => savePNG(drawQR(parts.dots), `sluxpop-qr-${sign.code}`)}>
            ดาวน์โหลดเฉพาะ QR
          </button>
          <p className="muted small">ป้ายหายหรือถูกแปะ QR ปลอมทับ แจ้ง SLUXPOP ให้ปิดรหัสนี้และออกรหัสใหม่ สาขาอื่นไม่กระทบ</p>
          <p className="muted small">QR นี้ให้ลูกค้าสแกน ไม่ใช่รหัสยืนยันของพนักงาน</p>
        </div>
      </div>
    </>
  );
}

const CHANNELS: Record<string, [string, string]> = {
  rich_menu: ['Rich menu ใน LINE OA ของร้าน', 'เปิดใน LINE ลูกค้าไม่ต้องออกจากแชท'],
  facebook: ['Facebook และโซเชียล', 'เปิดได้ทุกเครื่อง ใส่ในโปรไฟล์หรือโพสต์'],
};

function Links({ data }: { data: ShopPageData }) {
  const links = data.links.filter((l) => l.channel !== 'sign');
  return (
    <>
      <h2>ลิงก์ของร้าน</h2>
      <p className="muted">ใช้ลิงก์ให้ตรงช่องทาง จะเห็นว่าลูกค้ามาจากที่ไหน</p>
      <ul className="list">
        {links.map((l) => {
          const [name, hint] = CHANNELS[l.channel] ?? ['ลิงก์เพิ่มเติม', ''];
          return (
            <li className="card" key={l.code}>
              <LinkLine name={l.note || name} hint={l.note ? '' : hint} url={l.url} />
              <p className="muted small">
                30 วันล่าสุด เปิด {n(l.opens)} ครั้ง รับคูปอง {n(l.claims)} ใบ
              </p>
              {l.channel === 'rich_menu' && !l.note && (
                <details className="how">
                  <summary>วิธีใส่ใน Rich menu</summary>
                  <ol>
                    <li>เปิด LINE Official Account Manager แล้วเลือกบัญชีของร้าน</li>
                    <li>ไปที่ Rich menu แล้วสร้างใหม่หรือแก้อันเดิม</li>
                    <li>ที่ Action ของปุ่ม เลือก "ลิงก์" แล้ววางลิงก์นี้</li>
                    <li>บันทึก แล้วลองแตะปุ่มจากแชทของร้านบนมือถือ</li>
                  </ol>
                </details>
              )}
            </li>
          );
        })}
        {data.nameUrl && (
          <li className="card">
            <LinkLine name="ลิงก์ชื่อร้าน" hint="จำง่าย ใช้บอกปากเปล่าหรือพิมพ์บนสื่อ ลิงก์นี้ไม่นับยอดแยกช่องทาง" url={data.nameUrl} />
          </li>
        )}
      </ul>
    </>
  );
}

function LinkLine({ name, hint, url }: { name: string; hint: string; url: string }) {
  const box = useRef<HTMLInputElement>(null);
  const [said, setSaid] = useState('');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url);
      setSaid('คัดลอกแล้ว');
    } catch {
      box.current?.select(); // LINE's browser may refuse: they copy it themselves
      setSaid('กดค้างที่ลิงก์เพื่อคัดลอก');
    }
    setTimeout(() => setSaid(''), 3000);
  };
  return (
    <>
      <strong>{name}</strong>
      {hint && <p className="muted small">{hint}</p>}
      <div className="copy-line">
        <input ref={box} className="mono" readOnly value={url} aria-label={`ลิงก์ ${name}`} onFocus={(e) => e.target.select()} />
        <button className="btn ghost" onClick={() => void copy()}>
          คัดลอก
        </button>
      </div>
      <span className="small" role="status">
        {said}
      </span>
    </>
  );
}

function Look({ shop, data, onSaved }: { shop: MyShop; data: ShopPageData; onSaved: () => Promise<void> }) {
  const saved = useMemo<ShopPageInput>(
    () => ({ logoUrl: data.logoUrl, coverUrl: data.coverUrl, about: data.about, i18n: data.i18n, lineOa: data.lineOa }),
    [data],
  );
  const [form, setForm] = useState(saved);
  const [lang, setLang] = useState<Lang>('th');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [said, setSaid] = useState('');
  const dirty = JSON.stringify(form) !== JSON.stringify(saved);
  const set = (part: Partial<ShopPageInput>) => {
    setForm((f) => ({ ...f, ...part }));
    setSaid('');
  };
  const text = lang === 'th' ? form.about : (form.i18n[lang]?.description ?? '');
  const write = (v: string) => set(lang === 'th' ? { about: v } : { i18n: { ...form.i18n, [lang]: { description: v } } });

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await vendor.savePage(shop.id, form);
      await onSaved();
      setSaid('บันทึกแล้ว ลูกค้าเห็นภายในไม่กี่วินาที');
    } catch (x) {
      setError((x as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  // What the server tidied (a "@", spaces) is what the form shows.
  useEffect(() => setForm(saved), [saved]);

  return (
    <>
      <h2>รูปและข้อความ</h2>
      <form className="card form" onSubmit={(e) => void save(e)}>
        <Picture
          label="โลโก้"
          hint="รูปสี่เหลี่ยมจัตุรัส แสดงเป็นวงกลม"
          shape="logo"
          shop={shop}
          value={form.logoUrl}
          onChange={(logoUrl) => set({ logoUrl })}
        />
        <Picture
          label="รูปปก"
          hint={!form.coverUrl && data.photoUrl ? 'ยังไม่ใส่ ตอนนี้ใช้รูปหน้าร้านที่ส่งตอนสมัคร' : 'รูปแนวนอน 16:9 เช่น หน้าร้านหรือสินค้าเด่น'}
          shape="cover"
          shop={shop}
          value={form.coverUrl}
          onChange={(coverUrl) => set({ coverUrl })}
        />
        <div className="field">
          <label htmlFor="about">แนะนำร้าน</label>
          <div className="seg" role="group" aria-label="ภาษา">
            {LANGS.map(([id, name]) => (
              <button key={id} type="button" aria-pressed={lang === id} onClick={() => setLang(id)}>
                {name}
              </button>
            ))}
          </div>
          <textarea
            id="about"
            rows={4}
            lang={lang}
            maxLength={LONGEST[lang]}
            value={text}
            onChange={(e) => write(e.target.value)}
            placeholder={lang === 'th' ? 'เช่น ขายอะไร จุดเด่นคืออะไร เปิดกี่โมง' : undefined}
          />
          <span className="muted small plain">
            {lang === 'th' ? '' : 'ไม่ใส่ ลูกค้าเห็นภาษาไทย · '}
            {n([...text].length)} / {n(LONGEST[lang])} ตัวอักษร
          </span>
        </div>
        <label className="field">
          LINE OA ของร้าน (ไม่บังคับ)
          <input
            value={form.lineOa}
            onChange={(e) => set({ lineOa: e.target.value })}
            placeholder="@padaeng"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
          />
          <span className="muted small plain">ชวนลูกค้าเพิ่มเพื่อนหลังใช้คูปอง ไม่บังคับ และไม่ชวนคนที่มาจาก Rich menu ของร้านอยู่แล้ว</span>
        </label>
        {error && (
          <p className="alert bad" role="alert">
            {error}
          </p>
        )}
        <div className="row">
          <button className="btn" disabled={busy || !dirty}>
            {busy ? 'กำลังบันทึก…' : 'บันทึกหน้าร้าน'}
          </button>
          <span className="small" role="status">
            {said || (dirty ? 'มีการแก้ไขที่ยังไม่บันทึก' : '')}
          </span>
        </div>
      </form>
    </>
  );
}

function Picture({
  label,
  hint,
  shape,
  shop,
  value,
  onChange,
}: {
  label: string;
  hint: string;
  shape: 'logo' | 'cover';
  shop: MyShop;
  value: string;
  onChange: (url: string) => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [im, setIm] = useState<HTMLImageElement | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const pick = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setError('');
    try {
      setIm(await openPicture(file));
    } catch {
      setError('เปิดรูปนี้ไม่ได้ ลองใช้ไฟล์ JPG หรือ PNG');
    }
  };
  const upload = async (jpeg: string) => {
    setIm(null);
    setBusy(true);
    try {
      onChange((await vendor.uploadPicture(shop.id, jpeg)).url);
    } catch (e) {
      setError((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="field">
      {label}
      <span className="muted small plain">{hint}</span>
      <div className="pic-row">
        {value ? <img className={`pic-${shape}`} src={value} alt={label} /> : <span className={`pic-${shape} none`}>ยังไม่มีรูป</span>}
        <div className="row">
          <button className="btn ghost" type="button" disabled={busy} onClick={() => input.current?.click()}>
            {busy ? 'กำลังอัปโหลด…' : value ? `เปลี่ยน${label}` : `เลือก${label}`}
          </button>
          {value && !busy && (
            <button className="link" type="button" onClick={() => onChange('')}>
              ลบ{label}
            </button>
          )}
        </div>
      </div>
      <input ref={input} type="file" accept="image/*" hidden onChange={(e) => void pick(e)} />
      {error && (
        <p className="alert bad plain" role="alert">
          {error}
        </p>
      )}
      {im && (
        <Crop
          im={im}
          ratio={shape === 'logo' ? 1 : 16 / 9}
          out={shape === 'logo' ? 800 : 1600}
          use={(j) => void upload(j)}
          close={() => setIm(null)}
        />
      )}
    </div>
  );
}
