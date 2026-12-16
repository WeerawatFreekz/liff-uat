// Pricing page: which plan costs least for the claims a shop expects.
import { RULE, billFor, bestPlan, maxClaims, fmt, baht, baht2 } from './plans';

function render(out: HTMLElement, raw: number, signup: string) {
  const n = Math.max(0, Math.round(raw || 0));
  if (n >= RULE.enterpriseFrom) {
    out.innerHTML = `<div class="rec-name"><h3>Enterprise</h3><span class="badge">เหมาะที่สุด</span></div><p class="lead" style="margin-top:10px">${fmt(n)} สิทธิ์ต่อเดือน เป็นปริมาณระดับองค์กร ทีมธุรกิจจะเสนอราคาที่ถูกกว่าแพ็กมาตรฐาน</p>`;
    return;
  }
  const b = bestPlan(n);
  const p = b.plan;
  const per = n > 0 ? b.total / n : null;
  const rows = RULE.plans
    .map((q, i) => `<tr class="${q.id === p.id ? 'on' : ''}"><td>${q.name}</td><td>${fmt(q.quota)}</td><td>${n > maxClaims(q) ? '<span class="muted">เกินเพดาน</span>' : baht(billFor(i, n).total)}</td></tr>`)
    .join('');
  out.innerHTML = `
    <div class="rec-name"><h3>แพ็ก ${p.name}</h3><span class="badge">จ่ายน้อยที่สุด</span></div>
    <div class="rec-total">${baht(b.total)}<small class="muted" style="font:400 15px var(--font-b)"> /เดือน ก่อน VAT</small></div>
    <div class="lines">
      <div><span>ค่าแพ็ก ${fmt(p.quota)} สิทธิ์</span><span>${baht(p.price)}</span></div>
      ${b.over > 0 ? `<div><span>เกินโควตา ${fmt(b.over)} สิทธิ์ × ${baht2(p.over)}</span><span>${baht(b.overCost)}</span></div>` : ''}
      ${b.protectedBy ? `<div><span>Best Price Protection: เก็บไม่เกินราคาแพ็ก ${b.protectedBy.name}</span><span>${baht(b.total)}</span></div>` : ''}
      <div><span>ต้นทุนจริงต่อสิทธิ์ที่กดรับ</span><span>${per ? baht2(per) : '–'}</span></div>
    </div>
    ${n > 0 && n < p.quota ? `<p class="small muted" style="margin-top:12px">ใช้ไม่ครบโควตา ${fmt(p.quota)} สิทธิ์ ต้นทุนต่อสิทธิ์จึงสูงกว่าค่าเฉลี่ยบนการ์ดแพ็ก</p>` : ''}
    ${n === 0 ? `<p class="small muted" style="margin-top:12px">ใส่จำนวนที่คาดไว้ เพื่อดูค่าใช้จ่ายของร้านคุณ</p>` : ''}
    <table class="cmp"><thead><tr><th>แพ็ก</th><th>โควตา</th><th>จ่ายต่อเดือน</th></tr></thead><tbody>${rows}</tbody></table>
    <div class="row" style="margin-top:20px"><a class="btn" href="${signup}">เริ่มทดลองใช้ฟรี ${RULE.trialDays} วัน</a></div>`;
}

export function bindCalc(signup: string) {
  const r = document.querySelector<HTMLInputElement>('#cr')!;
  const n = document.querySelector<HTMLInputElement>('#cn')!;
  const out = document.querySelector<HTMLElement>('#cout')!;
  const set = (v: number) => {
    r.value = String(Math.min(30000, v));
    n.value = String(v);
    render(out, v, signup);
  };
  r.addEventListener('input', () => set(Number(r.value)));
  n.addEventListener('input', () => {
    const v = Math.max(0, Number(n.value) || 0);
    r.value = String(Math.min(30000, v));
    render(out, v, signup);
  });
  document.querySelectorAll<HTMLButtonElement>('.presets button').forEach((b) => b.addEventListener('click', () => set(Number(b.dataset.n))));
  set(Number(n.value) || 1200);
}
