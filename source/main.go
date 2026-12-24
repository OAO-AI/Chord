package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	var (
		dataDirFlag = flag.String("data-dir", "", "数据目录（默认：Chord.exe 同级的 Chord-data）")
		apiPort     = flag.Int("api-port", defaultPort, "本地界面端口")
		noBrowser   = flag.Bool("no-browser", false, "启动时不打开应用窗口")
		noTray      = flag.Bool("no-tray", false, "不创建系统托盘图标")
		minimized   = flag.Bool("minimized", false, "启动后只驻留托盘，不打开窗口")
		noSingle    = flag.Bool("no-single-instance", false, "允许运行多个实例（测试用）")
		showVersion = flag.Bool("version", false, "打印版本号并退出")
	)
	flag.Parse()
	if *showVersion {
		fmt.Println(appName + " " + appVersion)
		return
	}

	dataDir, err := resolveDataDir(*dataDirFlag)
	if err != nil {
		fatalDialog("Chord 无法准备数据目录：\n" + err.Error())
		return
	}
	closeLog := initLogging(dataDir)
	defer closeLog()
	cleanUiCache(filepath.Join(dataDir, "ui-profile"), 1)
	log.Printf("%s %s starting; data=%s api=%d", appName, appVersion, dataDir, *apiPort)

	if !*noSingle {
		ok, err := acquireSingleInstance()
		if err != nil {
			log.Printf("single-instance check failed: %v", err)
		} else if !ok {
			if p := findRunningAPI(dataDir); p > 0 {
				if !*noBrowser && !*minimized {
					if !requestShowWindow(p) {
						if hwnd := findChordWindow(0); hwnd != 0 {
							activateChordWindow(hwnd)
						} else {
							_ = openAppWindow(fmt.Sprintf("http://127.0.0.1:%d/", p), filepath.Join(dataDir, "ui-profile"))
						}
					}
				}
				return
			}
			fatalDialog("Chord 已在运行，但本地界面暂时没有响应。\n请稍候再试，或在任务管理器中结束 Chord.exe 后重新启动。")
			return
		}
	}

	opts := Options{
		DataDir:   dataDir,
		APIPort:   *apiPort,
		NoBrowser: *noBrowser,
		NoTray:    *noTray,
		Minimized: *minimized,
		ExitFunc:  func() { os.Exit(0) },
	}
	app, err := NewApp(opts)
	if err != nil {
		log.Printf("init failed: %v", err)
		fatalDialog("Chord 启动失败：\n" + err.Error())
		return
	}
	if err := app.Start(); err != nil {
		log.Printf("start failed: %v", err)
		fatalDialog("Chord 启动失败：\n" + err.Error())
		return
	}
	log.Printf("started: api=%d", app.apiPort)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	app.Quit()
}

func resolveDataDir(explicit string) (string, error) {
	dir := explicit
	if dir == "" {
		dir = os.Getenv("CHORD_DATA_DIR")
	}
	if dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		if err := ensureWritableDir(abs); err != nil {
			return "", fmt.Errorf("数据目录不可写：%w", err)
		}
		return abs, nil
	}
	if exe, err := os.Executable(); err == nil {
		portable := filepath.Join(filepath.Dir(exe), "Chord-data")
		if err := ensureWritableDir(portable); err == nil {
			return portable, nil
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		fallback := filepath.Join(local, "Chord", "data")
		if err := ensureWritableDir(fallback); err == nil {
			return fallback, nil
		}
	}
	return "", errors.New("找不到可写的数据目录，请使用 --data-dir 指定")
}

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".chord-write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

func initLogging(dataDir string) func() {
	path := filepath.Join(dataDir, "chord.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1500*1024 {
		old := path + ".old"
		_ = os.Remove(old)
		_ = os.Rename(path, old)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.SetOutput(io.Discard)
		return func() {}
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if os.Getenv("CHORD_LOG_STDERR") == "1" {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	} else {
		log.SetOutput(f)
	}
	return func() { _ = f.Close() }
}

func readRuntimeInfo(dataDir string) (runtimeInfo, error) {
	var rt runtimeInfo
	raw, err := os.ReadFile(filepath.Join(dataDir, "runtime.json"))
	if err != nil {
		return rt, err
	}
	err = json.Unmarshal(raw, &rt)
	return rt, err
}

func isChordHealthy(port int) bool {
	if port <= 0 {
		return false
	}
	client := &http.Client{
		Timeout:   700 * time.Millisecond,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var v struct {
		App string `json:"app"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&v) != nil {
		return false
	}
	return v.App == "chord"
}

func findRunningAPI(dataDir string) int {
	if rt, err := readRuntimeInfo(dataDir); err == nil && isChordHealthy(rt.APIPort) {
		return rt.APIPort
	}
	for p := defaultPort; p <= defaultPort+20; p++ {
		if isChordHealthy(p) {
			return p
		}
	}
	return 0
}
