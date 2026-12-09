// The shop a new coupon belongs to: searched among the shops there are, or a
// new one. Nothing is chosen at first, so a coupon never lands in a shop by
// default.
import { useState } from "react";
import type { Workspace } from "./api";

export const NEW_SHOP = "__new__";
const SHOWN = 8;

export function ShopPicker({
  shops,
  value,
  onChange,
  newSlug,
  setNewSlug,
  newName,
  setNewName,
}: {
  shops: Workspace[];
  value: string; // a shop's id, NEW_SHOP, or '' = not chosen yet
  onChange: (id: string) => void;
  newSlug: string;
  setNewSlug: (v: string) => void;
  newName: string;
  setNewName: (v: string) => void;
}) {
  const [q, setQ] = useState("");
  const chosen = shops.find((s) => s.id === value);
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const found = shops
    .filter((s) => {
      const all = [s.name, s.slug, JSON.stringify(s.i18n ?? {})]
        .join(" ")
        .toLowerCase();
      return words.every((w) => all.includes(w));
    })
    .sort((a, b) => a.name.localeCompare(b.name, "th"));
  const sameName =
    value === NEW_SHOP &&
    shops.find(
      (s) =>
        s.name.trim().toLowerCase() === newName.trim().toLowerCase() &&
        newName.trim(),
    );

  if (chosen)
    return (
      <div className="field">
        ร้าน
        <div className="shop-chosen">
          <span className="grow">
            <b>{chosen.name}</b>{" "}
            <span className="muted small">{chosen.slug}</span>
            {!chosen.redeemCode && (
              <span className="pill draft">ยังไม่ตั้งรหัสยืนยัน</span>
            )}
          </span>
          <button
            type="button"
            className="btn ghost small"
            onClick={() => onChange("")}
          >
            เปลี่ยนร้าน
          </button>
        </div>
      </div>
    );

  if (value === NEW_SHOP)
    return (
      <div className="field">
        <span>
          ร้านใหม่{" "}
          {shops.length > 0 && (
            <button
              type="button"
              className="btn link small"
              onClick={() => onChange("")}
            >
              เลือกร้านที่มีอยู่แทน
            </button>
          )}
        </span>
        <div className="grid2">
          <label className="field">
            ชื่อร้าน
            <input
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              autoFocus
            />
          </label>
          <label className="field">
            รหัสร้าน <span className="hint">ภาษาอังกฤษตัวเล็ก เช่น cafe-siam</span>
            <input
              value={newSlug}
              onChange={(e) => setNewSlug(e.target.value.toLowerCase())}
            />
          </label>
        </div>
        {sameName && (
          <p className="notice small">
            มีร้านชื่อ {sameName.name} ({sameName.slug}) อยู่แล้ว{" "}
            <button
              type="button"
              className="btn link small"
              onClick={() => onChange(sameName.id)}
            >
              ใช้ร้านนี้
            </button>
          </p>
        )}
      </div>
    );

  return (
    <div className="field">
      <label htmlFor="shop-search">
        ร้าน <span className="hint">ค้นหาร้านที่มีอยู่ก่อน ถ้าไม่มีจึงเพิ่มร้านใหม่</span>
      </label>
      <input
        id="shop-search"
        type="search"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder={`ชื่อร้านหรือรหัสร้าน (มี ${shops.length.toLocaleString("th-TH")} ร้าน)`}
        autoComplete="off"
        autoFocus
      />
      <ul className="shop-results" aria-label="ร้านที่พบ">
        {found.slice(0, SHOWN).map((s) => (
          <li key={s.id}>
            <button type="button" onClick={() => onChange(s.id)}>
              <b>{s.name}</b> <span className="muted small">{s.slug}</span>
              {!s.redeemCode && (
                <span className="pill draft">ยังไม่ตั้งรหัสยืนยัน</span>
              )}
            </button>
          </li>
        ))}
        {found.length > SHOWN && (
          <li className="muted small">
            และอีก {found.length - SHOWN} ร้าน พิมพ์เพิ่มเพื่อให้แคบลง
          </li>
        )}
        {words.length > 0 && !found.length && (
          <li className="muted small">ไม่พบร้าน "{q.trim()}"</li>
        )}
        <li>
          <button
            type="button"
            className="new"
            onClick={() => {
              setNewName(q.trim());
              if (/^[a-z0-9][a-z0-9 -]*$/i.test(q.trim()))
                setNewSlug(q.trim().toLowerCase().replace(/\s+/g, "-"));
              onChange(NEW_SHOP);
            }}
          >
            + เพิ่มร้านใหม่{q.trim() && !found.length ? ` "${q.trim()}"` : ""}
          </button>
        </li>
      </ul>
    </div>
  );
}
