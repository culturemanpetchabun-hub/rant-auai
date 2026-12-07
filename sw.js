// ตัวช่วยใช้งานแบบไม่มีอินเทอร์เน็ต (Service Worker) ของ AUAI MTTeacher
// เปิดแอปครั้งแรกตอนมีเน็ต ไฟล์แอป ไอคอน และฟอนต์จะถูกเก็บไว้ในเครื่อง ครั้งต่อไปเปิดได้แม้ไม่มีเน็ต
// ตัวแอป (index.html): มีเน็ตใช้ฉบับใหม่ล่าสุดเสมอแล้วเก็บไว้ · ไม่มีเน็ตใช้ฉบับที่เก็บไว้
// ฟอนต์ Google: ใช้ฉบับที่เก็บไว้ก่อน ไม่มีจึงโหลดแล้วเก็บ
const CACHE = 'mtteacher-v1';
const CORE = ['./', './index.html', './manifest.webmanifest', './icons/icon-192.png', './icons/icon-512.png', './icons/icon-maskable-512.png', './icons/apple-touch-icon.png'];

self.addEventListener('install', e => {
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(CORE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', e => {
  e.waitUntil(caches.keys().then(ks => Promise.all(ks.filter(k => k !== CACHE).map(k => caches.delete(k)))).then(() => self.clients.claim()));
});

self.addEventListener('fetch', e => {
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  // ฟอนต์จาก Google Fonts
  if (url.hostname === 'fonts.googleapis.com' || url.hostname === 'fonts.gstatic.com') {
    e.respondWith(caches.open(CACHE).then(c => c.match(req).then(hit => hit || fetch(req).then(r => { c.put(req, r.clone()); return r; }))));
    return;
  }
  if (url.origin !== location.origin) return;
  // หน้าแอป: ลองเน็ตก่อน (ได้ฉบับใหม่) ถ้าไม่มีเน็ตใช้ฉบับที่เก็บไว้
  if (req.mode === 'navigate' || url.pathname.endsWith('/index.html')) {
    e.respondWith(fetch(req).then(r => {
      if (r.ok) { const cp = r.clone(); caches.open(CACHE).then(c => c.put('./index.html', cp)); }
      return r;
    }).catch(() => caches.match('./index.html').then(r => r || caches.match('./'))));
    return;
  }
  // ไฟล์อื่นของแอป (ไอคอน manifest): ใช้ที่เก็บไว้ก่อน
  e.respondWith(caches.match(req).then(hit => hit || fetch(req).then(r => {
    if (r.ok) { const cp = r.clone(); caches.open(CACHE).then(c => c.put(req, cp)); }
    return r;
  })));
});
