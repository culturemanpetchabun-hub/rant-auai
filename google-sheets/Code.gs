/**
 * ที่เก็บโน้ตเพลงออนไลน์ของแอป "ฝึกตีดนตรีไทย" บน Google Sheets
 * วิธีใช้: ดู google-sheets/README.md
 *
 * 1) เปลี่ยน ACCESS_KEY ด้านล่างเป็นรหัสของคุณเอง (ตัวอักษร/ตัวเลข อย่างน้อย 8 ตัว)
 *    แล้วใส่รหัสเดียวกันในแอป ใครไม่มีรหัสนี้จะอ่าน/เขียนเพลงไม่ได้
 * 2) Deploy > New deployment > Web app
 *    Execute as: Me   ·   Who has access: Anyone
 */
const ACCESS_KEY = 'เปลี่ยนเป็นรหัสของคุณ';
const SHEET_NAME = 'songs';
// tun = การตั้งเสียง (pp ทางปี่พาทย์ / ks ทางเครื่องสาย) · nt = หน้าทับของเพลง · band = โน้ตเครื่องอื่นในวง (รวมวง) (เก็บเป็นข้อความ JSON)
const HEADERS = ['id', 'name', 'ins', 'text', 'bpm', 'mode', 'chapType', 'chapOn', 'updated', 'tun', 'nt', 'band'];

function sheet_() {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  let sh = ss.getSheetByName(SHEET_NAME);
  if (!sh) {
    sh = ss.insertSheet(SHEET_NAME);
    sh.getRange(1, 1, 1, HEADERS.length).setValues([HEADERS]).setFontWeight('bold');
    sh.setFrozenRows(1);
    // เก็บทุกช่องเป็นข้อความล้วน กันไม่ให้โน้ตที่ขึ้นต้นด้วย = ถูกตีความเป็นสูตร
    sh.getRange('A:L').setNumberFormat('@');
  }
  // ชีตที่สร้างจากสคริปต์รุ่นเก่า: เติมหัวคอลัมน์ใหม่ (tun, nt, band) ให้ครบ
  if (sh.getLastColumn() < HEADERS.length) {
    sh.getRange(1, 1, 1, HEADERS.length).setValues([HEADERS]).setFontWeight('bold');
    sh.getRange('A:L').setNumberFormat('@');
  }
  return sh;
}

function json_(obj) {
  return ContentService.createTextOutput(JSON.stringify(obj)).setMimeType(ContentService.MimeType.JSON);
}

function listSongs_() {
  const values = sheet_().getDataRange().getValues();
  const head = values.shift() || HEADERS;
  return values.filter(r => r[0] !== '').map(r => {
    const o = {};
    head.forEach((k, i) => { o[k] = r[i]; });
    return o;
  });
}

function findRow_(sh, id) {
  const ids = sh.getRange(1, 1, Math.max(1, sh.getLastRow()), 1).getValues();
  for (let i = 1; i < ids.length; i++) if (String(ids[i][0]) === String(id)) return i + 1;
  return -1;
}

// ทดสอบในเบราว์เซอร์: เปิด URL ของ Web app จะเห็นข้อความนี้ (ไม่แสดงข้อมูลเพลง)
function doGet() {
  return json_({ ok: true, app: 'ranat-practice', message: 'ที่เก็บโน้ตเพลงพร้อมใช้งาน' });
}

function doPost(e) {
  let body;
  try { body = JSON.parse(e.postData.contents); } catch (err) { return json_({ ok: false, error: 'bad-request' }); }
  if (!body || body.key !== ACCESS_KEY) return json_({ ok: false, error: 'key' });

  // อ่านภาพใช้เวลานาน จึงทำก่อนล็อกตาราง ไม่ให้คนอื่นบันทึกเพลงไม่ได้ระหว่างรอ
  if (body.action === 'readStatus') return json_({ ok: true, ready: !!readKey_(), limit: readLimit_(), left: Math.max(0, readLimit_() - readCount_(0)) });
  if (body.action === 'read') return json_(readPage_(body));

  const lock = LockService.getScriptLock();
  lock.waitLock(10000);
  try {
    const sh = sheet_();
    if (body.action === 'list') return json_({ ok: true, songs: listSongs_() });

    if (body.action === 'put') {
      const s = body.song || {};
      if (!body.id || typeof s.name !== 'string' || typeof s.text !== 'string') return json_({ ok: false, error: 'bad-song' });
      const row = HEADERS.map(k => k === 'id' ? String(body.id) : (s[k] === undefined || s[k] === null ? '' : typeof s[k] === 'object' ? JSON.stringify(s[k]) : String(s[k])));
      const at = findRow_(sh, body.id);
      if (at > 0) sh.getRange(at, 1, 1, HEADERS.length).setValues([row]);
      else sh.getRange(sh.getLastRow() + 1, 1, 1, HEADERS.length).setValues([row]);
      return json_({ ok: true });
    }

    if (body.action === 'delete') {
      const at = findRow_(sh, body.id);
      if (at > 0) sh.deleteRow(at);
      return json_({ ok: true });
    }
    return json_({ ok: false, error: 'bad-action' });
  } finally {
    lock.releaseLock();
  }
}

// ===== อ่านโน้ตจากภาพด้วย Claude =====
// กุญแจ API ไม่ได้อยู่ในโค้ดนี้: ใส่ที่ ⚙ การตั้งค่าโปรเจ็กต์ (Project Settings) > พร็อพเพอร์ตี้ของสคริปต์ (Script properties)
//   ANTHROPIC_API_KEY = กุญแจของคุณ
//   READ_LIMIT        = จำนวนหน้าที่อ่านได้ต่อวัน รวมทุกคน (ไม่ใส่ = 20)
const READ_MODEL = 'claude-opus-5-5';
const READ_URL = 'https://api.anthropic.com/v1/';

function readKey_() {
  return String(PropertiesService.getScriptProperties().getProperty('ANTHROPIC_API_KEY') || '').trim();
}

function readLimit_() {
  const v = PropertiesService.getScriptProperties().getProperty('READ_LIMIT');
  const n = parseInt(v, 10);
  return v === null || v === '' || isNaN(n) || n < 0 ? 20 : n;
}

// นับจำนวนหน้าของวันนี้ · add = 1 จอง 1 หน้า · -1 คืนเมื่ออ่านไม่สำเร็จและไม่เสียเงิน · 0 ดูอย่างเดียว · คืน -1 = ครบเพดานแล้ว
function readCount_(add) {
  const lock = LockService.getScriptLock();
  lock.waitLock(10000);
  try {
    const p = PropertiesService.getScriptProperties();
    const day = Utilities.formatDate(new Date(), 'Asia/Bangkok', 'yyyy-MM-dd');
    const old = String(p.getProperty('READ_USED') || '').split(' ');
    let n = old[0] === day ? Number(old[1]) || 0 : 0;
    if (add > 0 && n >= readLimit_()) return -1;
    if (add) { n = Math.max(0, n + add); p.setProperty('READ_USED', day + ' ' + n); }
    return n;
  } finally {
    lock.releaseLock();
  }
}

function readError_(code, text) {
  let m = '';
  try { m = String(JSON.parse(text).error.message || ''); } catch (err) { m = ''; }
  if (code === 401 || code === 403) return 'ai-key';
  if (/credit balance/i.test(m)) return 'ai-credit';
  if (code === 429) return 'ai-rate';
  if (code >= 500) return 'ai-busy';
  return 'ai-bad:' + (m || 'HTTP ' + code).slice(0, 160);
}

function readPage_(body) {
  const key = readKey_();
  if (!key) return { ok: false, error: 'ai-nokey' };
  const images = Array.isArray(body.images) ? body.images : [];
  const prompt = typeof body.prompt === 'string' ? body.prompt : '';
  if (!prompt || prompt.length > 12000 || !images.length || images.length > 4 || images.some(x => typeof x !== 'string' || x.length > 6000000)) return { ok: false, error: 'bad-request' };
  if (readCount_(1) < 0) return { ok: false, error: 'ai-limit', limit: readLimit_() };

  const text = { type: 'string' };
  const words = { type: 'array', items: text };
  const schema = {
    type: 'object', additionalProperties: false, required: ['title', 'natab', 'lines', 'unsure'],
    properties: {
      title: text, natab: text, unsure: words, error: text,
      lines: {
        type: 'array',
        items: {
          type: 'object', additionalProperties: false, required: ['before', 'rows', 'after'],
          properties: {
            before: words, after: words,
            rows: { type: 'object', additionalProperties: false, required: ['1'], properties: { '1': text, '2': text, '3': text } }
          }
        }
      }
    }
  };
  const payload = {
    model: READ_MODEL,
    max_tokens: 24000,
    thinking: { type: 'adaptive' },
    output_config: { effort: 'medium', format: { type: 'json_schema', schema: schema } },
    fallbacks: 'default',
    messages: [{
      role: 'user',
      content: images.map(d => ({ type: 'image', source: { type: 'base64', media_type: 'image/jpeg', data: d } })).concat([{ type: 'text', text: prompt }])
    }]
  };

  let res;
  try {
    res = UrlFetchApp.fetch(READ_URL + 'messages', {
      method: 'post', contentType: 'application/json', muteHttpExceptions: true, timeoutSeconds: 330,
      headers: { 'x-api-key': key, 'anthropic-version': '2026-10-21', 'anthropic-beta': 'server-side-fallback-2026-07-01' },
      payload: JSON.stringify(payload)
    });
  } catch (err) {
    // หมดเวลา = อาจเสียค่าอ่านไปแล้ว จึงไม่คืนโควตา
    if (/permission|authoriz|สิทธิ์/i.test(String(err))) { readCount_(-1); return { ok: false, error: 'ai-auth' }; }
    return { ok: false, error: 'ai-slow' };
  }
  const code = res.getResponseCode();
  if (code !== 200) { readCount_(-1); return { ok: false, error: readError_(code, res.getContentText()) }; }

  const msg = JSON.parse(res.getContentText());
  if (msg.stop_reason === 'refusal') return { ok: false, error: 'ai-refused' };
  if (msg.stop_reason === 'max_tokens') return { ok: false, error: 'ai-long' };
  const out = (msg.content || []).filter(b => b.type === 'text').map(b => b.text).join('');
  return { ok: true, text: out, left: Math.max(0, readLimit_() - readCount_(0)) };
}

// กด ▶ เรียกใช้ (Run) ฟังก์ชันนี้ 1 ครั้งหลังใส่กุญแจ เพื่ออนุญาตสิทธิ์และตรวจกุญแจ (ไม่เสียเงิน)
function testReader() {
  const key = readKey_();
  if (!key) throw new Error('ยังไม่ได้ใส่ ANTHROPIC_API_KEY ในพร็อพเพอร์ตี้ของสคริปต์');
  const res = UrlFetchApp.fetch(READ_URL + 'models/' + READ_MODEL, { muteHttpExceptions: true, headers: { 'x-api-key': key, 'anthropic-version': '2026-10-21' } });
  if (res.getResponseCode() !== 200) throw new Error('กุญแจใช้ไม่ได้: ' + readError_(res.getResponseCode(), res.getContentText()));
  console.log('พร้อมอ่านโน้ตจากภาพแล้ว วันนี้ใช้ไป ' + readCount_(0) + ' จาก ' + readLimit_() + ' หน้า ขั้นต่อไป: Deploy เวอร์ชันใหม่');
}
