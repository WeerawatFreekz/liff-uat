// Coupon code settings in the campaign form, and the code file import.
import { useMemo, useState } from 'react';
import type { Campaign, CodeDisplay, CodeMode, PoolCode } from './api';

export const MAX_POOL = 100_000;
const ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'; // same as the server: no 0/O, 1/I

// Same rule as the server: printable ASCII, no spaces, quotes or commas, ≤ 64.
export const validCode = (c: string) => c.length > 0 && c.length <= 64 && /^[\x21-\x7e]+$/.test(c) && !/[,"]/.test(c);
export const validPrefix = (p: string) => /^[A-Z0-9-]{0,12}$/.test(p);

export interface ImportResult {
  file: string;
  codes: string[];
  duplicates: number;
  invalid: number[]; // line numbers
}

const HEADER = /^(code|codes|coupon|coupon[_ ]?code|voucher|รหัส.*)$/i;

// One code per line; for a CSV the first column. A header row is skipped.
export function parseCodeFile(file: string, text: string): ImportResult {
  const lines = text.replace(/^﻿/, '').split(/\r?\n/);
  const seen = new Set<string>();
  const codes: string[] = [];
  const invalid: number[] = [];
  let duplicates = 0;
  lines.forEach((line, i) => {
    let cell = line.split(',')[0].trim();
    if (cell.startsWith('"') && cell.endsWith('"') && cell.length >= 2) cell = cell.slice(1, -1).trim();
    if (!cell) return;
    if (i === 0 && (HEADER.test(cell) || !validCode(cell))) return;
    if (!validCode(cell)) invalid.push(i + 1);
    else if (seen.has(cell)) duplicates++;
    else {
      seen.add(cell);
      codes.push(cell);
    }
  });
  return { file, codes, duplicates, invalid };
}

export interface CodeState {
  mode: CodeMode;
  prefix: string;
  length: string;
  shared: string;
  display: CodeDisplay;
  imported: ImportResult | null;
}

export const initialCodeState = (c?: Campaign): CodeState => ({
  mode: c?.codeMode ?? 'random',
  prefix: c?.codePrefix ?? '',
  length: String(c?.codeLength ?? 10),
  shared: c?.sharedCode ?? '',
  display: c?.codeDisplay ?? 'all',
  imported: null,
});

export function validateCodes(s: CodeState, capacity: number, c?: Campaign): string {
  if (s.mode === 'random') {
    if (!validPrefix(s.prefix)) return 'คำนำหน้ารหัสใช้ A-Z, 0-9 และ - ได้ไม่เกิน 12 ตัว';
    const n = Number(s.length);
    if (!(Number.isInteger(n) && n >= 6 && n <= 16)) return 'ความยาวรหัสสุ่มต้องอยู่ระหว่าง 6–16 ตัว';
    if (capacity > MAX_POOL) return `แบบสุ่มรหัสรองรับไม่เกิน ${MAX_POOL.toLocaleString()} สิทธิ์`;
    if (32 ** n < capacity * 1000) return 'รหัสสั้นเกินไปสำหรับจำนวนสิทธิ์นี้ กรุณาเพิ่มความยาวรหัส';
  }
  if (s.mode === 'shared' && !validCode(s.shared.trim()))
    return 'รหัสที่ใช้ร่วมกันต้องเป็นภาษาอังกฤษ ตัวเลข หรือสัญลักษณ์ ไม่มีช่องว่าง ไม่เกิน 64 ตัว';
  if (s.mode === 'import') {
    if (s.imported?.invalid.length) return 'ไฟล์มีรหัสที่ไม่ถูกต้อง กรุณาแก้ไฟล์ก่อน';
    if (s.imported && !s.imported.codes.length) return 'ไฟล์ไม่มีรหัส';
    if (s.imported && s.imported.codes.length > MAX_POOL) return `นำเข้าได้ไม่เกิน ${MAX_POOL.toLocaleString()} รหัส`;
    if (!s.imported && !(c?.codeMode === 'import' && c.codesTotal > 0)) return 'กรุณาเลือกไฟล์รหัสที่จะนำเข้า';
  }
  return '';
}

// The code fields that changed (update) or all of them (create).
export function codeBody(s: CodeState, c?: Campaign): Record<string, unknown> {
  const b: Record<string, unknown> = {};
  const set = (k: string, v: unknown, was: unknown) => {
    if (!c || v !== was) b[k] = v;
  };
  set('codeMode', s.mode, c?.codeMode);
  set('codeDisplay', s.display, c?.codeDisplay);
  if (s.mode === 'random') {
    set('codePrefix', s.prefix, c?.codePrefix);
    set('codeLength', Number(s.length), c?.codeLength);
  }
  if (s.mode === 'shared') set('sharedCode', s.shared.trim(), c?.sharedCode);
  if (s.mode === 'import' && s.imported) b.codes = s.imported.codes;
  return b;
}

const sample = (prefix: string, n: number) =>
  prefix + Array.from({ length: n }, () => ALPHABET[Math.floor(Math.random() * 32)]).join('');

const MODES: { mode: CodeMode; label: string; hint: string }[] = [
  { mode: 'random', label: 'สุ่มรหัสโดยระบบ', hint: 'ระบบสร้างรหัสไม่ซ้ำให้ทุกสิทธิ์ ตั้งคำนำหน้าและความยาวได้' },
  { mode: 'shared', label: 'รหัสเดียวกันทุกคน', hint: 'ทุกคนที่ได้สิทธิ์ได้รหัสเดียวกัน เช่น NEWSHOP50' },
  { mode: 'import', label: 'นำเข้ารหัสจากไฟล์', hint: 'อัปโหลด CSV / TXT หนึ่งรหัสต่อบรรทัด จำนวนสิทธิ์ = จำนวนรหัส' },
];

export function CodeFields({
  value: s,
  onChange,
  locked,
  campaign,
}: {
  value: CodeState;
  onChange: (s: CodeState) => void;
  locked: boolean; // people already queued: only the display can change
  campaign?: Campaign;
}) {
  const set = (patch: Partial<CodeState>) => onChange({ ...s, ...patch });
  const [reading, setReading] = useState(false);
  const example = useMemo(() => sample(s.prefix, Math.min(Math.max(Number(s.length) || 10, 6), 16)), [s.prefix, s.length]);

  async function pick(f: File | undefined) {
    if (!f) return;
    setReading(true);
    try {
      set({ imported: parseCodeFile(f.name, await f.text()) });
    } finally {
      setReading(false);
    }
  }

  const im = s.imported;
  return (
    <fieldset className="codes">
      <legend>รหัสคูปอง</legend>
      {locked && <p className="muted small">มีคนเข้าคิวแล้ว จึงเปลี่ยนวิธีสร้างรหัสไม่ได้ (เปลี่ยนรูปแบบการแสดงได้)</p>}
      <div className="choices">
        {MODES.map((m) => (
          <label key={m.mode} className={`choice ${s.mode === m.mode ? 'on' : ''}`}>
            <input
              type="radio"
              name="codeMode"
              checked={s.mode === m.mode}
              disabled={locked}
              onChange={() => set({ mode: m.mode })}
            />
            <span>
              <b>{m.label}</b>
              <span className="hint">{m.hint}</span>
            </span>
          </label>
        ))}
      </div>

      {s.mode === 'random' && (
        <div className="grid2">
          <label className="field">
            คำนำหน้า <span className="hint">ไม่บังคับ A-Z 0-9 - ไม่เกิน 12 ตัว</span>
            <input
              value={s.prefix}
              disabled={locked}
              maxLength={12}
              placeholder="เช่น SALE-"
              onChange={(e) => set({ prefix: e.target.value.toUpperCase().replace(/\s/g, '') })}
            />
          </label>
          <label className="field">
            จำนวนตัวสุ่ม <span className="hint">6–16 ตัว</span>
            <input
              type="number"
              min={6}
              max={16}
              value={s.length}
              disabled={locked}
              onChange={(e) => set({ length: e.target.value })}
            />
          </label>
          <p className="muted small" style={{ gridColumn: '1 / -1', margin: 0 }}>
            ตัวอย่าง: <span className="mono">{example}</span> · ไม่ใช้ตัวที่สับสนง่าย (0/O, 1/I)
            {campaign?.codeMode === 'random' && campaign.codesTotal > 0 && ` · สร้างไว้แล้ว ${campaign.codesTotal.toLocaleString()} รหัส`}
          </p>
        </div>
      )}

      {s.mode === 'shared' && (
        <label className="field">
          รหัสที่ใช้ร่วมกัน
          <input
            value={s.shared}
            disabled={locked}
            maxLength={64}
            placeholder="เช่น NEWSHOP50"
            className="mono"
            onChange={(e) => set({ shared: e.target.value })}
          />
        </label>
      )}

      {s.mode === 'import' && (
        <div className="field">
          ไฟล์รหัส <span className="hint">.csv หรือ .txt หนึ่งรหัสต่อบรรทัด (CSV ใช้คอลัมน์แรก) ไม่เกิน {MAX_POOL.toLocaleString()} รหัส</span>
          {!locked && (
            <input type="file" accept=".csv,.txt,text/csv,text/plain" onChange={(e) => pick(e.target.files?.[0])} />
          )}
          {reading && <span className="muted small">กำลังอ่านไฟล์…</span>}
          {im && (
            <div className={im.invalid.length ? 'err small' : 'muted small'}>
              {im.file}: พบ {im.codes.length.toLocaleString()} รหัส
              {im.duplicates > 0 && ` · ตัดรหัสซ้ำออก ${im.duplicates.toLocaleString()} รายการ`}
              {im.invalid.length > 0 &&
                ` · รหัสไม่ถูกต้อง ${im.invalid.length.toLocaleString()} บรรทัด (บรรทัดที่ ${im.invalid.slice(0, 5).join(', ')}${im.invalid.length > 5 ? ' …' : ''}) ใช้ได้เฉพาะภาษาอังกฤษ ตัวเลข สัญลักษณ์ ไม่มีช่องว่างหรือจุลภาค`}
            </div>
          )}
          {!im && campaign?.codeMode === 'import' && (
            <span className="muted small">
              มีรหัสอยู่ {campaign.codesTotal.toLocaleString()} รหัส{!locked && ' · เลือกไฟล์ใหม่เพื่อแทนที่ทั้งหมด'}
            </span>
          )}
        </div>
      )}

      <label className="field">
        แสดงรหัสบนคูปองเป็น
        <select value={s.display} onChange={(e) => set({ display: e.target.value as CodeDisplay })}>
          <option value="all">QR Code + Barcode + ตัวรหัส</option>
          <option value="qr">QR Code + ตัวรหัส</option>
          <option value="barcode">Barcode + ตัวรหัส</option>
          <option value="text">ตัวรหัสอย่างเดียว</option>
        </select>
      </label>
    </fieldset>
  );
}

// CSV of the whole pool: load into the shop's POS, or check who got which code.
export function downloadPool(c: Campaign, codes: PoolCode[]) {
  downloadCSV(`codes-${c.id.slice(0, 8)}.csv`, [
    ['รหัสคูปอง', 'คิว', 'สถานะ'],
    ...codes.map((p) => [p.code, p.queueNo ?? '', p.queueNo == null ? 'ยังไม่มีผู้ได้' : p.redeemed ? 'ใช้แล้ว' : 'ได้สิทธิ์แล้ว']),
  ]);
}

// For text customers or shops wrote: a spreadsheet must not run it as a formula.
export const plain = (s: string) => (/^[=+\-@\t]/.test(s) ? `'${s}` : s);

export function downloadCSV(name: string, rows: (string | number)[][]) {
  const esc = (v: string | number) => `"${String(v).replaceAll('"', '""')}"`;
  const text = '\ufeff' + rows.map((r) => r.map(esc).join(',')).join('\r\n');
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([text], { type: 'text/csv;charset=utf-8' }));
  a.download = name;
  a.click();
  URL.revokeObjectURL(a.href);
}
