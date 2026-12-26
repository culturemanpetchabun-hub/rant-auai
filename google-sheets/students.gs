/**
 * ทะเบียนขออนุญาตใช้แอป "บรรเลงเพลงไทย" บนเว็บ (แยกจากไฟล์เก็บโน้ตเพลง)
 * วางใน Google Sheets ไฟล์ใหม่: ส่วนขยาย > Apps Script แล้ว Deploy > New deployment > Web app
 *   Execute as: Me   ·   Who has access: Anyone
 * ครูอนุญาตได้ในตาราง: เปลี่ยนช่อง "สถานะ" หรือใช้เมนู "นักเรียน" ด้านบน
 * ลิงก์นี้ทำได้แค่ส่งคำขอ และถามสถานะของเครื่องตัวเอง อ่านรายชื่อคนอื่นไม่ได้
 */
const ST_SHEET = 'นักเรียน';
const ST_HEAD = ['ขอเมื่อ', 'ชื่อ-นามสกุล', 'ชั้น', 'เลขที่', 'สถานะ', 'ใช้ได้ถึง', 'เข้าใช้ล่าสุด', 'รหัสเครื่อง'];
const WAIT = 'รออนุญาต', YES = 'อนุญาต', NO = 'ไม่อนุญาต';
const MAX_WAIT = 200; // คำขอที่ค้างได้สูงสุด กันคนส่งรบกวน
const TZ = 'Asia/Bangkok';

function stSheet_() {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  let sh = ss.getSheetByName(ST_SHEET);
  if (sh) return sh;
  sh = ss.insertSheet(ST_SHEET);
  sh.getRange(1, 1, 1, ST_HEAD.length).setValues([ST_HEAD]).setFontWeight('bold');
  sh.setFrozenRows(1);
  // ข้อความล้วน กันข้อความที่ขึ้นต้นด้วย = ถูกตีความเป็นสูตร
  sh.getRange('B2:E').setNumberFormat('@');
  sh.getRange('H2:H').setNumberFormat('@');
  sh.getRange('A2:A').setNumberFormat('d/M/yyyy H:mm');
  sh.getRange('F2:F').setNumberFormat('d/M/yyyy');
  sh.getRange('G2:G').setNumberFormat('d/M/yyyy');
  sh.getRange('E2:E').setDataValidation(SpreadsheetApp.newDataValidation().requireValueInList([WAIT, YES, NO], true).setAllowInvalid(false).build());
  sh.getRange('F2:F').setDataValidation(SpreadsheetApp.newDataValidation().requireDate().setAllowInvalid(false).build());
  const rule = (t, c) => SpreadsheetApp.newConditionalFormatRule().whenTextEqualTo(t).setBackground(c).setRanges([sh.getRange('E2:E')]).build();
  sh.setConditionalFormatRules([rule(WAIT, '#fff2cc'), rule(YES, '#d9ead3'), rule(NO, '#f4cccc')]);
  sh.setColumnWidth(2, 220);
  return sh;
}

function onOpen() {
  SpreadsheetApp.getUi().createMenu('นักเรียน')
    .addItem('อนุญาตแถวที่เลือก', 'allowSelected')
    .addItem('อนุญาตทุกคนที่รออยู่', 'allowAll')
    .addItem('ไม่อนุญาตแถวที่เลือก', 'denySelected')
    .addSeparator().addItem('เตรียมตาราง (ใช้ครั้งแรก)', 'setup').addToUi();
}
function setup() { stSheet_(); }
function setSelected_(v) {
  const sh = stSheet_();
  if (SpreadsheetApp.getActiveSheet().getName() !== ST_SHEET) return;
  sh.getActiveRangeList().getRanges().forEach(r => {
    for (let i = r.getRow(); i <= Math.min(r.getLastRow(), sh.getLastRow()); i++) if (i > 1) sh.getRange(i, 5).setValue(v);
  });
}
function allowSelected() { setSelected_(YES); }
function denySelected() { setSelected_(NO); }
function allowAll() {
  const sh = stSheet_();
  rows_(sh).forEach((r, i) => { if (r[4] === WAIT) sh.getRange(i + 2, 5).setValue(YES); });
}

function out_(o) { return ContentService.createTextOutput(JSON.stringify(o)).setMimeType(ContentService.MimeType.JSON); }
function rows_(sh) { const n = sh.getLastRow() - 1; return n > 0 ? sh.getRange(2, 1, n, ST_HEAD.length).getValues() : []; }
function day_(d) { return Utilities.formatDate(d, TZ, 'yyyy-MM-dd'); }
// วันหมดอายุ: พิมพ์ปี พ.ศ. ก็ได้ · ใช้ได้ถึงสิ้นวันนั้น
function until_(v) {
  if (!(v instanceof Date)) return '';
  const s = day_(v), y = +s.slice(0, 4);
  return (y > 2400 ? y - 543 : y) + s.slice(4);
}
function state_(r) {
  if (r[4] === NO) return { ok: true, st: 'no' };
  if (r[4] !== YES) return { ok: true, st: 'wait', name: r[1] };
  const u = until_(r[5]);
  if (u && u < day_(new Date())) return { ok: true, st: 'end', name: r[1], until: u };
  return { ok: true, st: 'yes', name: r[1], until: u };
}
// ตัดอักขระต้นข้อความที่ตารางอาจตีความเป็นสูตร
function clean_(v, n) { return String(v == null ? '' : v).replace(/[\u0000-\u001f<>]/g, ' ').replace(/\s+/g, ' ').replace(/^[\s=+\-@]+/, '').trim().slice(0, n); }

function doGet() { return out_({ ok: true, app: 'student-gate', message: 'ทะเบียนนักเรียนพร้อมใช้งาน' }); }

function doPost(e) {
  let b;
  try { b = JSON.parse(e.postData.contents); } catch (err) { return out_({ ok: false, error: 'bad-request' }); }
  if (!b || !/^[0-9a-f]{32}$/.test(String(b.token))) return out_({ ok: false, error: 'bad-request' });
  const lock = LockService.getScriptLock();
  lock.waitLock(15000);
  try {
    const sh = stSheet_(), all = rows_(sh), i = all.findIndex(r => String(r[7]) === b.token), now = new Date();
    if (b.action === 'check') {
      if (i < 0) return out_({ ok: true, st: 'none' });
      const s = state_(all[i]);
      if (s.st === 'yes' && !(all[i][6] instanceof Date && day_(all[i][6]) === day_(now))) sh.getRange(i + 2, 7).setValue(now);
      return out_(s);
    }
    if (b.action === 'join') {
      const name = clean_(b.name, 80), cls = clean_(b.cls, 20), no = clean_(b.no, 6);
      if (name.length < 2 || !cls) return out_({ ok: false, error: 'bad-form' });
      if (i >= 0) {
        const s = state_(all[i]);
        if (s.st === 'yes' || s.st === 'no') return out_(s); // คนที่ถูกปฏิเสธ ส่งซ้ำเองไม่ได้ ครูต้องเปลี่ยนให้
        sh.getRange(i + 2, 1, 1, 6).setValues([[now, name, cls, no, WAIT, '']]);
        return out_({ ok: true, st: 'wait', name: name });
      }
      if (all.filter(r => r[4] === WAIT).length >= MAX_WAIT) return out_({ ok: false, error: 'full' });
      sh.getRange(sh.getLastRow() + 1, 1, 1, ST_HEAD.length).setValues([[now, name, cls, no, WAIT, '', '', b.token]]);
      return out_({ ok: true, st: 'wait', name: name });
    }
    return out_({ ok: false, error: 'bad-action' });
  } finally { lock.releaseLock(); }
}
