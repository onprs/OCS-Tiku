package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/onprs/OCS-Tiku/internal/app"
	"github.com/onprs/OCS-Tiku/internal/uiapp"
	"github.com/onprs/OCS-Tiku/internal/webui"
)

//go:embed tray.png
var trayIcon []byte

// version 可由链接参数或 mygo build 自动注入。
var version = "dev"

func resolveVersion() string {
	if v := mygo.App.Version(); v != "" && v != "0.0.0" {
		return v
	}
	return version
}

func resolveDataDir(flagDir string) string {
	if flagDir != "" {
		return flagDir
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".ocs-tiku")
	}
	return "."
}

func main() {
	dataDirFlag := flag.String("data-dir", "", "配置、数据库、图片和模型库缓存目录（默认使用系统应用数据目录）")
	frontendDir := flag.String("frontend-dir", "", "使用指定目录的网页文件（默认使用内置网页）")
	listen := flag.String("listen", "", "监听地址（覆盖配置文件）")
	background := flag.Bool("background", false, "启动后仅驻留系统托盘，不自动打开主窗口")
	showVersion := flag.Bool("version", false, "显示版本号并退出")
	flag.Parse()

	if *showVersion {
		fmt.Printf("OCS-Tiku Desktop %s\n", resolveVersion())
		return
	}

	mygo.App.SetName("OCS-Tiku")
	if version != "dev" {
		mygo.App.SetVersion(version)
	}

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	embedded, err := webui.FS()
	if err != nil {
		log.Fatal(err)
	}

	dataDir := resolveDataDir(*dataDirFlag)
	rt, startErr := app.Open(app.Options{
		DataDir:     dataDir,
		Listen:      *listen,
		Assets:      embedded,
		FrontendDir: *frontendDir,
		Version:     resolveVersion(),
	})

	var mainWin *mygo.Window
	var application *uiapp.App
	var quitting atomic.Bool

	showMainWindow := func() {
		if mainWin == nil {
			return
		}
		if mainWin.IsMinimized() {
			mainWin.Restore()
		}
		mainWin.Show()
		mainWin.Focus()
	}

	navigateTo := func(path string) {
		showMainWindow()
		if application != nil && mainWin != nil {
			mainWin.Update(func() {
				application.Navigate(path)
			})
		}
	}

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		showMainWindow()
	})

	mygo.App.OnWindowAllClosed(func() {
		// 保持托盘常驻，不随主窗口关闭退出题库服务。
	})

	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			showMainWindow()
		}
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		quitting.Store(true)
	})

	mygo.App.OnQuit(func() {
		if rt != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = rt.Close(ctx)
		}
	})

	mygo.App.WhenReady(func() {
		if startErr != nil {
			mygo.Dialog.Error("OCS 题库启动失败", startErr.Error())
			quitting.Store(true)
			mygo.App.Quit()
			return
		}

		rt.StartBackground()
		log.Printf("OCS 题库服务: %s (数据目录: %s)", rt.BaseURL(), rt.DataDir())

		application = uiapp.New(uiapp.Options{
			Client:      uiapp.NewHTTPClient(rt.BaseURL()),
			InitialPath: "/",
			HistoryMode: ui.HistoryMemory,
			OnTitle: func(title string) {
				if mainWin != nil {
					mainWin.SetTitle(title)
				}
			},
		})

		hideOnStart := *background || mygo.App.WasOpenedAtLogin()
		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     "OCS 题库",
			Width:     1180,
			Height:    800,
			MinWidth:  420,
			MinHeight: 520,
			Hidden:    hideOnStart,
			StateKey:  "main",
			Content:   ui.View(application.View()),
		})

		appMenu := mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{
				Label: "文件",
				Submenu: []*mygo.MenuItem{
					{
						Label:       "复制 OCS 题库配置",
						Accelerator: "CmdOrCtrl+Shift+C",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							mygo.Clipboard.WriteText(rt.OCSConfigJSON())
						},
					},
					{
						Label: "在浏览器中打开",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							_ = mygo.Shell.OpenExternal(rt.BaseURL())
						},
					},
					{
						Label: "打开数据目录",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							_ = mygo.Shell.OpenPath(rt.DataDir())
						},
					},
					mygo.Separator(),
					{
						Label:       "隐藏到托盘",
						Accelerator: "CmdOrCtrl+W",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							if mainWin != nil {
								mainWin.Hide()
							}
						},
					},
					{
						Label:       "退出 OCS 题库",
						Accelerator: "CmdOrCtrl+Q",
						Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
							quitting.Store(true)
							mygo.App.Quit()
						},
					},
				},
			},
			{Role: mygo.RoleEditMenu},
			{
				Label: "视图",
				Submenu: []*mygo.MenuItem{
					{
						Label:       "数据看板",
						Accelerator: "CmdOrCtrl+1",
						Click:       func(_ *mygo.MenuItem, _ *mygo.Window) { navigateTo("/") },
					},
					{
						Label:       "题库记录",
						Accelerator: "CmdOrCtrl+2",
						Click:       func(_ *mygo.MenuItem, _ *mygo.Window) { navigateTo("/records") },
					},
					{
						Label:       "系统设置",
						Accelerator: "CmdOrCtrl+3",
						Click:       func(_ *mygo.MenuItem, _ *mygo.Window) { navigateTo("/settings") },
					},
					mygo.Separator(),
					{Role: mygo.RoleToggleFullScreen},
				},
			},
			{Role: mygo.RoleWindowMenu},
		})
		mygo.App.SetMenu(appMenu)

		autoStartItem := &mygo.MenuItem{
			ID:      "open-at-login",
			Label:   "开机自动启动",
			Type:    mygo.MenuItemCheckbox,
			Checked: mygo.App.OpenAtLogin(),
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(item.Checked); err != nil {
					item.Checked = mygo.App.OpenAtLogin()
					mygo.Dialog.Error("开机自启设置失败", err.Error())
				}
			},
		}

		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{
				Label: "显示主窗口",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					showMainWindow()
				},
			},
			{
				Label: "复制 OCS 题库配置",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					mygo.Clipboard.WriteText(rt.OCSConfigJSON())
				},
			},
			{
				Label: "在浏览器中打开",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					_ = mygo.Shell.OpenExternal(rt.BaseURL())
				},
			},
			{
				Label: "打开数据目录",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					_ = mygo.Shell.OpenPath(rt.DataDir())
				},
			},
			mygo.Separator(),
			autoStartItem,
			mygo.Separator(),
			{
				Label: "退出 OCS 题库",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					quitting.Store(true)
					mygo.App.Quit()
				},
			},
		})

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "ocs-tiku-tray",
			Icon:    trayIcon,
			ToolTip: "OCS 题库 · " + rt.BaseURL(),
			Menu:    trayMenu,
		})
		if err != nil {
			log.Printf("系统托盘初始化失败: %v", err)
			// 无法创建托盘时，关闭主窗口直接退出，避免后台失去入口。
			mainWin.OnClose(func(_ *mygo.CloseEvent) {
				quitting.Store(true)
				mygo.App.Quit()
			})
			if hideOnStart {
				showMainWindow()
			}
			return
		}

		// 托盘创建成功后，关闭窗口默认隐藏到托盘保持题库服务常驻。
		mainWin.OnClose(func(e *mygo.CloseEvent) {
			if quitting.Load() {
				return
			}
			e.PreventDefault()
			mainWin.Hide()
		})

		tray.OnClick(func() {
			if runtime.GOOS == "darwin" {
				return
			}
			if mainWin.IsVisible() && !mainWin.IsMinimized() {
				mainWin.Hide()
			} else {
				showMainWindow()
			}
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
