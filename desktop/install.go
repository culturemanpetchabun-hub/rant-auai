// ติดตั้ง / ถอนการติดตั้ง บรรเลงเพลงไทย บน Windows
//   - เปิด exe จากที่อื่น (เช่น Downloads หรือแฟลชไดรฟ์) จะถามว่าจะติดตั้งไหม
//     ตอบ "ใช่" = Windows ถามสิทธิ์ผู้ดูแลเครื่อง แล้วติดตั้งที่ C:\Program Files\AUAI-MTTeacher ใช้ได้ทุกบัญชี (ผู้ใช้ขอ 2026-12-26)
//     ไม่ได้รับสิทธิ์ = ถามว่าจะติดตั้งเฉพาะบัญชีนี้แทนไหม (%LOCALAPPDATA%\Programs\AUAI-MTTeacher แบบเดิม)
//     ตอบ "ไม่" = ใช้งานเลยโดยไม่ติดตั้ง
//   - ตัวที่ขอสิทธิ์แล้วถูกเรียกด้วย --install-all / --uninstall-all <pid ของตัวที่เรียก>
//   - ถอนการติดตั้ง: การตั้งค่า Windows > แอป > บรรเลงเพลงไทย (เรียก exe --uninstall) · เพลงที่บันทึกไว้ไม่ถูกลบ
//   - เพลงของแต่ละบัญชีอยู่แยกกันที่ %LOCALAPPDATA%\AUAI-MTTeacher เหมือนเดิม
package main

import (
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const appName = "บรรเลงเพลงไทย"
const regTail = `\Software\Microsoft\Windows\CurrentVersion\Uninstall\AUAI-MTTeacher`
const exeName = "AUAI-MTTeacher.exe"

// ที่ติดตั้ง: ทั้งเครื่อง (ทุกบัญชี) หรือเฉพาะบัญชีนี้
type scope struct{ dir, reg, desktop, menu string }

func allUsers() scope {
	pf := os.Getenv("ProgramW6432")
	if pf == "" {
		pf = os.Getenv("ProgramFiles")
	}
	if pf == "" {
		pf = `C:\Program Files`
	}
	return scope{filepath.Join(pf, "AUAI-MTTeacher"), "HKLM" + regTail, "CommonDesktopDirectory", "CommonPrograms"}
}

func oneUser() scope {
	return scope{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "AUAI-MTTeacher"), "HKCU" + regTail, "Desktop", "Programs"}
}

func (s scope) exe() string { return filepath.Join(s.dir, exeName) }

func (s scope) installed() bool { _, err := os.Stat(s.exe()); return err == nil }

// เรียกคำสั่งของ Windows ด้วยที่อยู่เต็ม (ตัวที่มีสิทธิ์ผู้ดูแลต้องไม่หยิบไฟล์ชื่อเดียวกันจากที่อื่น)
func sys(name string) string {
	d := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if name == "powershell" {
		return filepath.Join(d, "WindowsPowerShell", "v1.0", "powershell.exe")
	}
	return filepath.Join(d, name+".exe")
}

type shellExecuteInfo struct {
	cbSize                  uint32
	fMask                   uint32
	hwnd                    uintptr
	verb, file, params, dir *uint16
	nShow                   int32
	hInstApp, idList        uintptr
	class                   *uint16
	hkeyClass               uintptr
	hotKey                  uint32
	hIcon                   uintptr
	hProcess                syscall.Handle
}

// เปิดโปรแกรมนี้อีกตัวแบบมีสิทธิ์ผู้ดูแลเครื่อง แล้วรอจนเสร็จ
// allowed = ผู้ใช้กดอนุญาต · ok = ทำงานสำเร็จ
func elevated(flag string) (allowed, ok bool) {
	self, err := os.Executable()
	if err != nil {
		return false, false
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(self)
	params, _ := syscall.UTF16PtrFromString(flag + " " + strconv.Itoa(os.Getpid()))
	i := shellExecuteInfo{fMask: 0x40 /* SEE_MASK_NOCLOSEPROCESS */, verb: verb, file: file, params: params, nShow: 1}
	i.cbSize = uint32(unsafe.Sizeof(i))
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&i)))
	if r == 0 || i.hProcess == 0 {
		return false, false
	}
	defer syscall.CloseHandle(i.hProcess)
	syscall.WaitForSingleObject(i.hProcess, syscall.INFINITE)
	var code uint32
	syscall.GetExitCodeProcess(i.hProcess, &code)
	return true, code == 0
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
	c := exec.Command(sys(name), args...)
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

func runPS(script string) error {
	return hidden("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
}

// คัดลอกโปรแกรม สร้างทางลัด และลงรายการใน "แอปที่ติดตั้ง"
func (s scope) install(sub fs.FS, keep ...int) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	stopOthers(keep...) // ตัวเก่าที่เปิดค้างทำให้เขียนทับไฟล์ไม่ได้
	if err := copyFile(self, s.exe()); err != nil {
		return err
	}
	ico := filepath.Join(s.dir, "AUAI-MTTeacher.ico")
	writeIcon(sub, ico)
	runPS("$w=New-Object -ComObject WScript.Shell;" +
		"foreach($d in @([Environment]::GetFolderPath('" + s.desktop + "'),[Environment]::GetFolderPath('" + s.menu + "'))){" +
		"Remove-Item -LiteralPath (Join-Path $d 'AUAI MTTeacher.lnk') -ErrorAction SilentlyContinue;$s=$w.CreateShortcut((Join-Path $d 'บรรเลงเพลงไทย.lnk'));" +
		"$s.TargetPath=" + psQuote(s.exe()) + ";$s.WorkingDirectory=" + psQuote(s.dir) + ";" +
		"$s.IconLocation=" + psQuote(ico) + ";$s.Description='บรรเลงเพลงไทย - ฝึกดนตรีไทย';$s.Save()}")
	reg := func(name, typ, val string) { hidden("reg", "add", s.reg, "/v", name, "/t", typ, "/d", val, "/f") }
	reg("DisplayName", "REG_SZ", appName)
	reg("DisplayIcon", "REG_SZ", ico)
	reg("Publisher", "REG_SZ", "AUAI")
	reg("InstallLocation", "REG_SZ", s.dir)
	reg("UninstallString", "REG_SZ", `"`+s.exe()+`" --uninstall`)
	reg("NoModify", "REG_DWORD", "1")
	reg("NoRepair", "REG_DWORD", "1")
	return nil
}

// ลบทางลัดและรายการ "แอปที่ติดตั้ง" เฉพาะที่ชี้มาที่โฟลเดอร์นี้ (ไม่แตะของที่ติดตั้งไว้ที่อื่น)
func (s scope) unlink() {
	runPS("$dir=" + psQuote(s.dir) + ";$w=New-Object -ComObject WScript.Shell;" +
		"foreach($d in @([Environment]::GetFolderPath('" + s.desktop + "'),[Environment]::GetFolderPath('" + s.menu + "'))){" +
		"foreach($n in @('AUAI MTTeacher.lnk','บรรเลงเพลงไทย.lnk')){$p=Join-Path $d $n;" +
		"if((Test-Path -LiteralPath $p) -and ($w.CreateShortcut($p).TargetPath -eq (Join-Path $dir '" + exeName + "'))){Remove-Item -LiteralPath $p -Force}}};" +
		"$k='Registry::" + strings.Replace(strings.Replace(s.reg, "HKLM", "HKEY_LOCAL_MACHINE", 1), "HKCU", "HKEY_CURRENT_USER", 1) + "';" +
		"if((Get-ItemProperty -LiteralPath $k -ErrorAction SilentlyContinue).InstallLocation -eq $dir){Remove-Item -LiteralPath $k -Recurse -Force}")
}

// มีตัวที่ติดตั้งทั้งเครื่องแล้ว: เอาตัวเก่าที่ติดตั้งเฉพาะบัญชีนี้ออก จะได้ไม่มีไอคอนซ้ำ (เพลงอยู่คนละโฟลเดอร์ ไม่ถูกลบ)
func cleanOld() {
	o := oneUser()
	if os.Getenv("LOCALAPPDATA") == "" || !o.installed() {
		return
	}
	o.unlink()
	os.Remove(o.exe())
	os.Remove(filepath.Join(o.dir, "AUAI-MTTeacher.ico"))
	os.Remove(o.dir) // ลบเฉพาะเมื่อว่าง
}

// คืนค่า true = ติดตั้งแล้วและเปิดตัวที่ติดตั้งให้แล้ว (ตัวนี้ปิดได้เลย)
func maybeInstall(sub fs.FS) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	all, one := allUsers(), oneUser()
	if samePath(self, all.exe()) {
		cleanOld()
		return false
	}
	if samePath(self, one.exe()) {
		return false
	}
	q := "ต้องการติดตั้ง บรรเลงเพลงไทย ลงในคอมพิวเตอร์เครื่องนี้หรือไม่?\n\n" +
		"• ติดตั้งใน Program Files ใช้ได้ทุกบัญชีในเครื่อง\n" +
		"• สร้างไอคอนบนหน้าจอ (Desktop) และในเมนู Start\n" +
		"• ใช้งานได้โดยไม่ต้องต่ออินเทอร์เน็ต\n\n" +
		"Windows จะถามสิทธิ์ผู้ดูแลเครื่อง ให้กด \"ใช่\"\n\n" +
		"กด \"ไม่\" เพื่อใช้งานเลยโดยไม่ติดตั้ง"
	if all.installed() || one.installed() {
		q = "เครื่องนี้ติดตั้ง บรรเลงเพลงไทย ไว้แล้ว\n\nต้องการอัปเดตเป็นไฟล์นี้หรือไม่? (เพลงที่บันทึกไว้ยังอยู่ครบ)\n\n" +
			"ติดตั้งใน Program Files ใช้ได้ทุกบัญชีในเครื่อง\nWindows จะถามสิทธิ์ผู้ดูแลเครื่อง ให้กด \"ใช่\"\n\nกด \"ไม่\" เพื่อใช้งานเลยโดยไม่อัปเดต"
	}
	if ask(q, mbYesNo|mbQuestion) != idYes {
		return false
	}
	at := all
	if allowed, ok := elevated("--install-all"); ok && all.installed() {
		cleanOld()
	} else if allowed {
		return false // ตัวที่ติดตั้งแจ้งสาเหตุแล้ว
	} else {
		if ask("ไม่ได้รับสิทธิ์ผู้ดูแลเครื่อง จึงติดตั้งลง Program Files ไม่ได้\n\nต้องการติดตั้งเฉพาะบัญชี Windows นี้แทนหรือไม่? (ไม่ต้องใช้สิทธิ์ผู้ดูแล)", mbYesNo|mbQuestion) != idYes {
			return false
		}
		if err := one.install(sub); err != nil {
			installFailed(err)
			return false
		}
		at = one
	}
	who := "ใช้ได้ทุกบัญชีในเครื่องนี้"
	if at == one {
		who = "ใช้ได้เฉพาะบัญชี Windows นี้"
	}
	ask("ติดตั้งเรียบร้อย "+who+"\n"+at.dir+"\n\nครั้งต่อไปเปิดแอปจากไอคอน \"บรรเลงเพลงไทย\" บนหน้าจอหรือในเมนู Start\nไฟล์ที่ดาวน์โหลดมานี้ลบทิ้งได้", mbOK|mbInfo)
	c := exec.Command(at.exe())
	c.Dir = at.dir
	return c.Start() == nil
}

func installFailed(err error) {
	ask("ติดตั้งไม่สำเร็จ: "+err.Error()+"\n\nถ้าแอปเปิดอยู่ ให้ปิดหน้าต่างแอปทั้งหมด รอสักครู่ แล้วลองใหม่", mbOK|mbError)
}

func (s scope) remove(keep ...int) {
	stopOthers(keep...)
	s.unlink()
	// ลบโฟลเดอร์โปรแกรมหลังจากตัวนี้ปิดไปแล้ว (รวมตัวที่เรียกมา ซึ่งอยู่ในโฟลเดอร์เดียวกัน)
	c := exec.Command(sys("cmd"))
	c.Dir = os.Getenv("SystemRoot")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000,
		CmdLine: `cmd /c "for /l %i in (1,1,150) do if exist "` + s.dir + `" (ping -n 3 127.0.0.1 >nul & rmdir /s /q "` + s.dir + `")"`}
	c.Start()
}

func uninstall() {
	if ask("ต้องการถอนการติดตั้ง บรรเลงเพลงไทย หรือไม่?\n\n(เพลงที่บันทึกไว้ในเครื่องจะไม่ถูกลบ ติดตั้งใหม่แล้วยังอยู่)", mbYesNo|mbQuestion) != idYes {
		return
	}
	self, _ := os.Executable()
	if samePath(self, oneUser().exe()) {
		oneUser().remove()
	} else if allowed, ok := elevated("--uninstall-all"); !allowed || !ok {
		ask("ถอนการติดตั้งไม่ได้ เพราะไม่ได้รับสิทธิ์ผู้ดูแลเครื่อง", mbOK|mbError)
		return
	}
	ask("ถอนการติดตั้งเรียบร้อย", mbOK|mbInfo)
}

// ส่วนที่ทำด้วยสิทธิ์ผู้ดูแลเครื่อง · คืนค่ารหัสจบการทำงาน
func adminTask(sub fs.FS, args []string) int {
	parent := 0
	if len(args) > 1 {
		parent, _ = strconv.Atoi(args[1])
	}
	if args[0] == "--uninstall-all" {
		allUsers().remove(parent)
		return 0
	}
	if err := allUsers().install(sub, parent); err != nil {
		installFailed(err)
		return 1
	}
	return 0
}
