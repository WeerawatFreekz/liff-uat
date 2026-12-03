import liff from '@line/liff';
import './style.css';

const LIFF_ID = import.meta.env.VITE_LIFF_ID;

const $ = (id) => document.getElementById(id);
const show = (id, visible = true) => ($(id).hidden = !visible);

function setStatus(text) {
  $('status').textContent = text;
}

function showError(message) {
  $('error').textContent = message;
  show('error');
  setStatus('ผิดพลาด');
}

async function permissionState(scope) {
  try {
    return (await liff.permission.query(scope)).state; // granted | prompt | unavailable
  } catch (e) {
    return `error: ${e.message}`;
  }
}

async function renderEnv() {
  const ctx = liff.getContext();
  const rows = {
    'LIFF ID': LIFF_ID,
    'SDK version': liff.getVersion(),
    'In LINE client': liff.isInClient() ? 'yes' : 'no',
    OS: liff.getOS(),
    Language: liff.getLanguage(),
    'LINE version': liff.getLineVersion() ?? '-',
    Context: ctx?.type ?? '-',
    'Logged in': liff.isLoggedIn() ? 'yes' : 'no',
    // Scopes this LIFF app is configured with in the console (for this stage).
    'App scopes': ctx?.scope?.join(', ') || '-',
    // Whether this user has agreed to the scope.
    'chat_message.write': liff.isLoggedIn() ? await permissionState('chat_message.write') : '-',
  };
  // Build with textContent (not innerHTML) so values can never inject markup.
  const items = Object.entries(rows).flatMap(([k, v]) => {
    const dt = document.createElement('dt');
    const dd = document.createElement('dd');
    dt.textContent = k;
    dd.textContent = String(v);
    return [dt, dd];
  });
  $('env').replaceChildren(...items);
}

async function renderProfile() {
  const profile = await liff.getProfile();
  $('avatar').src = profile.pictureUrl ?? '';
  $('displayName').textContent = profile.displayName;
  $('userId').textContent = profile.userId;
  $('statusMessage').textContent = profile.statusMessage ?? '';
  show('profile');
}

// A scope turned on in the console later is not granted automatically:
// the user has to agree to it. Check first and, if needed, show LINE's
// consent screen instead of failing with "permission not granted".
async function ensurePermission(scope) {
  let state;
  try {
    ({ state } = await liff.permission.query(scope));
  } catch {
    return true; // query not supported here: let the API call itself decide
  }
  if (state === 'granted') return true;
  if (state === 'unavailable') {
    alert(`ยังไม่ได้เปิด scope "${scope}" ใน LINE Developers Console`);
    return false;
  }
  // state === 'prompt'
  try {
    await liff.permission.requestAll();
  } catch (e) {
    if (String(e.message).includes('skipChannelVerificationScreen')) {
      alert(
        'LINE ไม่ได้ขอสิทธิ์ส่งข้อความตอนเปิดแอป และ channel นี้ขอสิทธิ์เพิ่มทีหลังไม่ได้\n\n' +
          'ตรวจใน LINE Developers Console:\n' +
          '1) Scope "chat_message.write" เปิดในส่วนที่ตรงกับลิงก์ที่ใช้ (Developing)\n' +
          '2) เปิด "Channel consent simplification"\n\n' +
          'ดูแถว "App scopes" ในกรอบ Environment ว่ามี chat_message.write หรือยัง',
      );
    } else {
      alert(`ขอสิทธิ์ไม่สำเร็จ: ${e.message}`);
    }
    return false;
  }
  return (await liff.permission.query(scope)).state === 'granted';
}

function bindActions() {
  const loggedIn = liff.isLoggedIn();
  const inClient = liff.isInClient();

  show('btnLogin', !loggedIn);
  show('btnLogout', loggedIn && !inClient);
  show('btnSend', loggedIn && inClient);
  show('btnShare', loggedIn && liff.isApiAvailable('shareTargetPicker'));
  show('btnScan', loggedIn && liff.isApiAvailable('scanCodeV2'));
  show('btnClose', inClient);

  $('btnLogin').onclick = () => liff.login({ redirectUri: location.href });
  $('btnLogout').onclick = () => {
    liff.logout();
    location.reload();
  };
  $('btnSend').onclick = async () => {
    if (!(await ensurePermission('chat_message.write'))) return;
    try {
      await liff.sendMessages([{ type: 'text', text: 'ทดสอบจาก LIFF UAT' }]);
      alert('ส่งข้อความแล้ว');
    } catch (e) {
      alert(`ส่งไม่สำเร็จ: ${e.message}`);
    }
  };
  $('btnShare').onclick = async () => {
    try {
      const res = await liff.shareTargetPicker([
        { type: 'text', text: `ลองเปิด LIFF UAT: https://liff.line.me/${LIFF_ID}` },
      ]);
      if (res) alert(`แชร์แล้ว (${res.status})`);
    } catch (e) {
      alert(`แชร์ไม่สำเร็จ: ${e.message}`);
    }
  };
  $('btnScan').onclick = async () => {
    try {
      const { value } = await liff.scanCodeV2();
      alert(`ผลสแกน: ${value ?? '-'}`);
    } catch (e) {
      alert(`สแกนไม่สำเร็จ: ${e.message}`);
    }
  };
  $('btnClose').onclick = () => liff.closeWindow();
}

async function main() {
  if (!LIFF_ID) {
    showError('ไม่พบ VITE_LIFF_ID — คัดลอก .env.example เป็น .env แล้วใส่ LIFF ID');
    return;
  }

  try {
    await liff.init({ liffId: LIFF_ID });
  } catch (e) {
    showError(`liff.init ล้มเหลว: ${e.message}`);
    return;
  }

  await renderEnv();
  bindActions();

  if (liff.isLoggedIn()) {
    setStatus('พร้อมใช้งาน');
    try {
      await renderProfile();
    } catch (e) {
      showError(`ดึงโปรไฟล์ไม่สำเร็จ: ${e.message}`);
    }
  } else {
    setStatus('ยังไม่ได้ login');
  }
}

main();
