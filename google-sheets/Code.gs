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
