// AUAI MTTeacher สำหรับ Windows
// ไฟล์ .exe เดียว ฝังตัวแอปทั้งหมดไว้ข้างใน เปิดแล้วแสดงเป็นหน้าต่างแอป (ใช้ Microsoft Edge ที่มีในเครื่อง)
// ไม่ต้องใช้อินเทอร์เน็ต · เพลงที่บันทึกเก็บไว้ในเครื่อง (%LOCALAPPDATA%\AUAI-MTTeacher)
package main

import (
	"bytes"
	"embed"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"
)

//go:embed web
var webFS embed.FS

// พอร์ตคงที่ เพื่อให้เพลงที่บันทึก (localStorage) อยู่ที่เดิมทุกครั้งที่เปิด
var addr = envOr("AUAI_ADDR", "127.0.0.1:47651")
var url = "http://" + addr + "/"

// AUAI_ADDR ใช้ตอนทดสอบเท่านั้น: เปิดเซิร์ฟเวอร์ที่พอร์ตอื่น ไม่ถามติดตั้งและไม่เปิดหน้าต่าง
var testing = os.Getenv("AUAI_ADDR") != ""

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// เติมสคริปต์สัญญาณก่อน </body> ตัวสุดท้ายของไฟล์เท่านั้น (ในสคริปต์ของแอปมีข้อความ </body></html> ของใบงานพิมพ์อยู่ด้วย ห้ามแทรกตรงนั้น)
func buildPage(page []byte) []byte {
	if i := bytes.LastIndex(page, []byte("</body>")); i >= 0 {
		page = append(append(append([]byte{}, page[:i]...), beatJS...), page[i:]...)
	}
	// ใช้ฟอนต์ที่ฝังในโปรแกรม (web/fonts) แทนการโหลดจาก Google จึงใช้ได้แม้ไม่มีอินเทอร์เน็ต
	return gfontRe.ReplaceAll(page, []byte(`<link href="/fonts/fonts.css" rel="stylesheet">`))
}

// ปิด AUAI-MTTeacher ตัวอื่นที่ยังทำงานค้างอยู่ (ไม่รวมตัวนี้)
// keep = ตัวที่เรียกตัวนี้ขึ้นมา (ตอนขอสิทธิ์ผู้ดูแลเครื่อง) ห้ามปิด
func stopOthers(keep ...int) {
	a := []string{"/F", "/IM", "AUAI-MTTeacher.exe", "/FI", "PID ne " + strconv.Itoa(os.Getpid())}
	for _, p := range keep {
		if p > 0 {
			a = append(a, "/FI", "PID ne "+strconv.Itoa(p))
		}
	}
	hidden("taskkill", a...)
	time.Sleep(500 * time.Millisecond)
}

// ตัวที่เปิดค้างอยู่เป็นรุ่นเดียวกับตัวนี้หรือไม่
func sameVersion(ver string) bool {
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Get(url + "__ver")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 100))
	return string(b) == ver
}

func browser() string {
	pf := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")}
	rel := []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`}
	for _, r := range rel {
		for _, p := range pf {
			if p == "" {
				continue
			}
			f := filepath.Join(p, r)
			if _, err := os.Stat(f); err == nil {
				return f
			}
		}
	}
	return ""
}

func openWindow() *exec.Cmd {
	b := browser()
	if b == "" {
		// ไม่มี Edge/Chrome: เปิดด้วยเบราว์เซอร์หลักของเครื่อง
		c := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
		c.Start()
		return nil
	}
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "AUAI-MTTeacher", "browser")
	os.MkdirAll(data, 0o755)
	c := exec.Command(b, "--app="+url, "--user-data-dir="+data, "--no-first-run",
		"--no-default-browser-check", "--window-size=1280,860", "--autoplay-policy=no-user-gesture-required")
	if err := c.Start(); err != nil {
		return nil
	}
	return c
}

// หน้าแอปส่งสัญญาณ "ยังเปิดอยู่" มาทุก 5 วินาที (สคริปต์เล็ก ๆ ที่เติมตอนส่ง index.html)
// ไม่มีสัญญาณนาน 5 นาที (เผื่อหน้าต่างถูกย่อแล้วเบราว์เซอร์ส่งช้าลง) = ปิดหน้าต่างแอปหมดแล้ว โปรแกรมจึงปิดตัวเอง
const beatJS = `<script>(function(){function b(){fetch('/__alive',{cache:'no-store'}).catch(function(){})}b();setInterval(b,5000)})()</script>`

var lastBeat atomic.Int64

var gfontRe = regexp.MustCompile(`<link href="https://fonts.googleapis.com/[^"]*" rel="stylesheet">`)

func main() {
	sub, _ := fs.Sub(webFS, "web")
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall()
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "--install-all" || os.Args[1] == "--uninstall-all") {
		os.Exit(adminTask(sub, os.Args[1:]))
	}
	if !testing && maybeInstall(sub) {
		return
	}
	page, _ := fs.ReadFile(sub, "index.html")
	page = buildPage(page)
	ver := fmt.Sprintf("%08x", crc32.ChecksumIEEE(page))
	ln, err := net.Listen("tcp", addr)
	if err != nil && !testing && !sameVersion(ver) {
		// รุ่นเก่ายังเปิดค้างอยู่: ปิดก่อน แล้วใช้รุ่นนี้แทน
		stopOthers()
		ln, err = net.Listen("tcp", addr)
	}
	if err != nil {
		// แอปเปิดอยู่แล้ว: เปิดหน้าต่างใหม่อย่างเดียว
		openWindow()
		return
	}
	mux := http.NewServeMux()
	files := http.FileServer(http.FS(sub))
	mux.HandleFunc("/__alive", func(w http.ResponseWriter, r *http.Request) {
		lastBeat.Store(time.Now().Unix())
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__ver", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, ver) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			lastBeat.Store(time.Now().Unix())
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		files.ServeHTTP(w, r)
	})
	go http.Serve(ln, mux)

	lastBeat.Store(time.Now().Unix())
	if !testing {
		openWindow()
	}
	// รอให้หน้าต่างเปิดเสร็จก่อนเริ่มนับ แล้วปิดตัวเองเมื่อไม่มีสัญญาณจากหน้าแอปนาน 5 นาที
	time.Sleep(60 * time.Second)
	// นับเฉพาะเวลาที่เครื่องทำงานอยู่จริง: คอมพักเครื่อง (sleep) แล้วตื่น ต้องไม่ถือว่าหน้าแอปปิดไปแล้ว
	for idle, last := 0, lastBeat.Load(); idle < 60; idle++ {
		time.Sleep(5 * time.Second)
		if b := lastBeat.Load(); b != last {
			idle, last = 0, b
		}
	}
}
