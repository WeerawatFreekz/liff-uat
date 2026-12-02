import { StrictMode, useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';

const API_URL = import.meta.env.VITE_API_URL ?? '';

function App() {
  const [api, setApi] = useState('กำลังตรวจสอบ…');

  useEffect(() => {
    fetch(`${API_URL}/v1/ping`)
      .then((r) => (r.ok ? r.json() : Promise.reject(r.status)))
      .then((d: { message: string }) => setApi(`เชื่อมต่อได้ (${d.message})`))
      .catch(() => setApi('เชื่อมต่อไม่ได้'));
  }, []);

  return (
    <main style={{ fontFamily: 'system-ui, sans-serif', maxWidth: 640, margin: '40px auto', padding: 16 }}>
      <h1>Admin Console</h1>
      <p>หน้าสำหรับลูกค้าสมัคร, จ่ายเงิน และตั้งค่าพื้นที่ของร้าน</p>
      <p>
        API: <strong>{api}</strong>
      </p>
    </main>
  );
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
