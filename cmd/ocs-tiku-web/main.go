//go:build js && wasm

package main

import (
	"log"
	"syscall/js"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/onprs/OCS-Tiku/internal/uiapp"
)

func browserInitialPath() string {
	loc := js.Global().Get("location")
	if !loc.IsUndefined() && !loc.IsNull() {
		if path := loc.Get("pathname").String(); path != "" {
			return path
		}
	}
	return "/"
}

func main() {
	var win *mygo.Window
	application := uiapp.New(uiapp.Options{
		Client:      uiapp.NewBrowserClient(),
		InitialPath: browserInitialPath(),
		HistoryMode: ui.HistoryPath,
		OnTitle: func(title string) {
			if win != nil {
				win.SetTitle(title)
			}
			doc := js.Global().Get("document")
			if !doc.IsUndefined() && !doc.IsNull() {
				doc.Set("title", title)
			}
		},
	})
	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "OCS 题库",
			Content: ui.View(application.View()),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
