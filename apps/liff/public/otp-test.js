// Temporary, see otp-test.html.
function h(tag, props, ...kids) {
  // The app's own helper: properties where the element has them, else attributes.
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k in el) el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat()) if (kid != null && kid !== false) el.append(kid instanceof Node ? kid : String(kid));
  return el;
}

const input = h('input', { type: 'text', class: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', pattern: '[0-9]*', maxLength: 8, required: true });
document.getElementById('b').append(h('form', { class: 'card stack', novalidate: true }, input, h('button', { type: 'submit' }, 'ยืนยัน')));

let n = 600;
setInterval(() => {
  n -= 1;
  for (const id of ['tc', 'td']) document.getElementById(id).textContent = `ขอรหัสใหม่ได้ใน ${n} วินาที`;
}, 1000);
