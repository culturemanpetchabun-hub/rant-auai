// ติดตั้ง / ถอนการติดตั้ง AUAI MTTeacher บน Windows (ไม่ต้องใช้สิทธิ์ผู้ดูแลระบบ)
//   - เปิด exe จากที่อื่น (เช่น Downloads หรือแฟลชไดรฟ์) จะถามว่าจะติดตั้งไหม
//     ตอบ "ใช่" = คัดลอกไปไว้ที่ %LOCALAPPDATA%\Programs\AUAI-MTTeacher และสร้างไอคอนบนหน้าจอ + เมนู Start
//     ตอบ "ไม่" = ใช้งานเลยโดยไม่ติดตั้ง
//   - ถอนการติดตั้ง: การตั้งค่า Windows > แอป > AUAI MTTeacher > ถอนการติดตั้ง (เรียก exe --uninstall)
//     เพลงที่บันทึกไว้ไม่ถูกลบ
package main

import (
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const appName = "บรรเลงเพลงไทย"
const regKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\AUAI-MTTeacher`

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "AUAI-MTTeacher")
}

var msgBox = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

const (
	mbOK       = 0x0
	mbYesNo    = 0x4
	mbInfo     = 0x40
	mbQuestion = 0x20
	mbError    = 0x10
	idYes      = 6
)

func ask(text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(appName)
	r, _, _ := msgBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags|0x10000 /* MB_SETFOREGROUND */)
	return int(r)
}

// รันคำสั่งโดยไม่ให้มีหน้าต่างดำเด้งขึ้นมา
func hidden(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c.Run()
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func samePath(a, b string) bool {
	a, _ = filepath.Abs(a)
	b, _ = filepath.Abs(b)
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// ไฟล์ .ico ที่ข้างในเป็นภาพ PNG (Windows Vista ขึ้นไปอ่านได้) ใช้เป็นไอคอนของทางลัด
func writeIcon(sub fs.FS, path string) {
	png, err := fs.ReadFile(sub, "icons/icon-192.png")
	if err != nil {
		return
	}
	h := make([]byte, 22)
	binary.LittleEndian.PutUint16(h[2:], 1) // ชนิด: ไอคอน
	binary.LittleEndian.PutUint16(h[4:], 1) // จำนวนภาพ
	h[6], h[7] = 192, 192
	binary.LittleEndian.PutUint16(h[10:], 1)
	binary.LittleEndian.PutUint16(h[12:], 32)
	binary.LittleEndian.PutUint32(h[14:], uint32(len(png)))
	binary.LittleEndian.PutUint32(h[18:], 22)
	os.WriteFile(path, append(h, png...), 0o644)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	out.Close()
	os.Remove(dst)
	return os.Rename(tmp, dst)
}

// คืนค่า true = ติดตั้งแล้วและเปิดตัวที่ติดตั้งให้แล้ว (ตัวนี้ปิดได้เลย)
func maybeInstall(sub fs.FS) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	dir := installDir()
	target := filepath.Join(dir, "AUAI-MTTeacher.exe")
	if samePath(self, target) {
		return false
	}
	_, statErr := os.Stat(target)
	q := "ต้องการติดตั้ง บรรเลงเพลงไทย ลงในคอมพิวเตอร์เครื่องนี้หรือไม่?\n\n" +
		"• สร้างไอคอนบนหน้าจอ (Desktop) และในเมนู Start\n" +
		"• ใช้งานได้โดยไม่ต้องต่ออินเทอร์เน็ต\n" +
		"• เพลงที่บันทึกเก็บไว้ในเครื่องนี้\n\n" +
		"กด \"ไม่\" เพื่อใช้งานเลยโดยไม่ติดตั้ง"
	if statErr == nil {
		q = "เครื่องนี้ติดตั้ง บรรเลงเพลงไทย ไว้แล้ว\n\nต้องการอัปเดตเป็นไฟล์นี้หรือไม่? (เพลงที่บันทึกไว้ยังอยู่ครบ)\n\nกด \"ไม่\" เพื่อใช้งานเลยโดยไม่อัปเดต"
	}
	if ask(q, mbYesNo|mbQuestion) != idYes {
		return false
	}
	os.MkdirAll(dir, 0o755)
	if statErr == nil {
		stopOthers() // ตัวเก่าที่เปิดค้างทำให้เขียนทับไฟล์ไม่ได้
	}
	if err := copyFile(self, target); err != nil {
		ask("ติดตั้งไม่สำเร็จ: "+err.Error()+"\n\nถ้าแอปเปิดอยู่ ให้ปิดหน้าต่างแอปทั้งหมด รอสักครู่ แล้วลองใหม่", mbOK|mbError)
		return false
	}
	ico := filepath.Join(dir, "AUAI-MTTeacher.ico")
	writeIcon(sub, ico)

	// ทางลัดบน Desktop และเมนู Start
	ps := "$w=New-Object -ComObject WScript.Shell;" +
		"foreach($d in @([Environment]::GetFolderPath('Desktop'),[Environment]::GetFolderPath('Programs'))){" +
		"Remove-Item -LiteralPath (Join-Path $d 'AUAI MTTeacher.lnk') -ErrorAction SilentlyContinue;$s=$w.CreateShortcut((Join-Path $d 'บรรเลงเพลงไทย.lnk'));" +
		"$s.TargetPath=" + psQuote(target) + ";$s.WorkingDirectory=" + psQuote(dir) + ";" +
		"$s.IconLocation=" + psQuote(ico) + ";$s.Description='บรรเลงเพลงไทย - ฝึกดนตรีไทย';$s.Save()}"
	hidden("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps)

	// รายการใน "แอปที่ติดตั้ง" ของ Windows เพื่อถอนการติดตั้งได้
	reg := func(name, typ, val string) { hidden("reg", "add", regKey, "/v", name, "/t", typ, "/d", val, "/f") }
	reg("DisplayName", "REG_SZ", appName)
	reg("DisplayIcon", "REG_SZ", ico)
	reg("Publisher", "REG_SZ", "AUAI")
	reg("InstallLocation", "REG_SZ", dir)
	reg("UninstallString", "REG_SZ", `"`+target+`" --uninstall`)
	reg("NoModify", "REG_DWORD", "1")
	reg("NoRepair", "REG_DWORD", "1")

	ask("ติดตั้งเรียบร้อย\n\nครั้งต่อไปเปิดแอปจากไอคอน \"บรรเลงเพลงไทย\" บนหน้าจอหรือในเมนู Start\nไฟล์ที่ดาวน์โหลดมานี้ลบทิ้งได้", mbOK|mbInfo)
	c := exec.Command(target)
	c.Dir = dir
	if c.Start() != nil {
		return false
	}
	return true
}

func uninstall() {
	if ask("ต้องการถอนการติดตั้ง บรรเลงเพลงไทย หรือไม่?\n\n(เพลงที่บันทึกไว้ในเครื่องจะไม่ถูกลบ ติดตั้งใหม่แล้วยังอยู่)", mbYesNo|mbQuestion) != idYes {
		return
	}
	ps := "foreach($d in @([Environment]::GetFolderPath('Desktop'),[Environment]::GetFolderPath('Programs'))){" +
		"Remove-Item -LiteralPath (Join-Path $d 'AUAI MTTeacher.lnk') -ErrorAction SilentlyContinue;Remove-Item -LiteralPath (Join-Path $d 'บรรเลงเพลงไทย.lnk') -ErrorAction SilentlyContinue}"
	hidden("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps)
	hidden("reg", "delete", regKey, "/f")
	ask("ถอนการติดตั้งเรียบร้อย", mbOK|mbInfo)
	// ลบโฟลเดอร์โปรแกรมหลังจากตัวนี้ปิดไปแล้ว
	c := exec.Command("cmd", "/c", "ping -n 3 127.0.0.1 >nul & rmdir /s /q \""+installDir()+"\"")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	c.Start()
}
