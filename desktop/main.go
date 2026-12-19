// AUAI MTTeacher สำหรับ Windows
// ไฟล์ .exe เดียว ฝังตัวแอปทั้งหมดไว้ข้างใน เปิดแล้วแสดงเป็นหน้าต่างแอป (ใช้ Microsoft Edge ที่มีในเครื่อง)
// ไม่ต้องใช้อินเทอร์เน็ต · เพลงที่บันทึกเก็บไว้ในเครื่อง (%LOCALAPPDATA%\AUAI-MTTeacher)
package main

import (
	"bytes"
	"embed"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"time"
)

//go:embed web
var webFS embed.FS

// พอร์ตคงที่ เพื่อให้เพลงที่บันทึก (localStorage) อยู่ที่เดิมทุกครั้งที่เปิด
const addr = "127.0.0.1:47651"
const url = "http://" + addr + "/"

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
// ไม่มีสัญญาณนาน 3 นาที (เผื่อหน้าต่างถูกย่อแล้วเบราว์เซอร์ส่งช้าลง) = ปิดหน้าต่างแอปหมดแล้ว โปรแกรมจึงปิดตัวเอง
const beatJS = `<script>(function(){function b(){fetch('/__alive',{cache:'no-store'}).catch(function(){})}b();setInterval(b,5000)})()</script>`

var lastBeat atomic.Int64

var gfontRe = regexp.MustCompile(`<link href="https://fonts.googleapis.com/[^"]*" rel="stylesheet">`)

func main() {
	sub, _ := fs.Sub(webFS, "web")
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall()
		return
	}
	if maybeInstall(sub) {
		return
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// แอปเปิดอยู่แล้ว: เปิดหน้าต่างใหม่อย่างเดียว
		openWindow()
		return
	}
	page, _ := fs.ReadFile(sub, "index.html")
	page = bytes.Replace(page, []byte("</body></html>"), []byte(beatJS+"</body></html>"), 1)
	// ใช้ฟอนต์ที่ฝังในโปรแกรม (web/fonts) แทนการโหลดจาก Google จึงใช้ได้แม้ไม่มีอินเทอร์เน็ต
	page = gfontRe.ReplaceAll(page, []byte(`<link href="/fonts/fonts.css" rel="stylesheet">`))
	mux := http.NewServeMux()
	files := http.FileServer(http.FS(sub))
	mux.HandleFunc("/__alive", func(w http.ResponseWriter, r *http.Request) {
		lastBeat.Store(time.Now().Unix())
		w.WriteHeader(http.StatusNoContent)
	})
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
	openWindow()
	// รอให้หน้าต่างเปิดเสร็จก่อนเริ่มนับ แล้วปิดตัวเองเมื่อไม่มีสัญญาณจากหน้าแอปนาน 3 นาที
	time.Sleep(60 * time.Second)
	for time.Now().Unix()-lastBeat.Load() < 180 {
		time.Sleep(5 * time.Second)
	}
}
