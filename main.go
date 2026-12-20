package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.WhenReady(func() {
		dir, _ := mygo.App.Path(mygo.PathUserData)
		st := loadStore(dir)
		it := NewInnerTube()
		a := newApp(it, st)
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Musictune Desktop",
			Width:     1280,
			Height:    820,
			MinWidth:  1060,
			MinHeight: 620,
			// Opens where the user left it last time.
			StateKey: "main",
			// The view draws the title bar itself, so the traffic lights sit
			// inside the dark sidebar like the design.
			TitleBarStyle:        mygo.TitleBarHiddenInset,
			TrafficLightPosition: &mygo.Point{X: 20, Y: 18},
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(a.view),
		})
		a.win = win
		a.startTicker()
		a.refreshAccount()
		a.keepSession()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
