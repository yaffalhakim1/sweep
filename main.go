package main

import (
	"log"

	"github.com/egoist/mygo"

	"github.com/oneo-me/onevra/source/shells/sidebar"

	"sweep/internal/app"
)

func main() {
	a := app.New(app.LoadSettings())

	mygo.App.WhenReady(func() {
		// The window is Onevra's sidebar Shell: it draws the navigation
		// column, the floating header the window is dragged by, and the
		// resize handle, and it installs the theme before any content is
		// built. The app supplies only the two regions.
		shell := sidebar.NewShell(sidebar.ShellOptions{
			Title:        "Sweep",
			Width:        1180,
			Height:       800,
			MinWidth:     820,
			MinHeight:    560,
			StateKey:     "main",
			LeftWidth:    248,
			LeftMinWidth: 208,
			LeftMaxWidth: 320,
			Left:         a.ViewLeft,
			Content:      a.ViewContent,
			LeftHeader:   a.ViewLeftHeader,
			Theme:        a.ViewTheme,
		})
		a.SetWindow(shell.Window())
		setMenu(a)
		// The sidebar paints its own surface, so the window does not need a
		// native material behind it. Turning Mica off is what keeps the
		// column opaque: with it on, the Shell leaves the sidebar transparent
		// for the material to show through, and the page's rows appear behind
		// the navigation.
		shell.Window().SetVibrancy(mygo.VibrancyNone)
		// The remembered appearance is what the native chrome follows, not
		// just the drawn content.
		if a.Dark() {
			mygo.Theme.SetSource(mygo.ThemeDark)
		}
		a.Start()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// setMenu installs the window's menu bar. Every command the window offers is
// listed here with its shortcut, so the keyboard and the menu agree and the
// commands stay discoverable on each platform.
func setMenu(a *app.App) {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "File", Submenu: []*mygo.MenuItem{
			{Label: "Rescan", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.Rescan()
			}},
			{Label: "Choose Folder…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ChooseRoot()
			}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Disk Space Map", Accelerator: "CmdOrCtrl+1", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.Show(app.PageMap)
			}},
			{Label: "Build Artifacts", Accelerator: "CmdOrCtrl+2", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.Show(app.PageArtifacts)
			}},
			{Label: "Package Caches", Accelerator: "CmdOrCtrl+3", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.Show(app.PageCaches)
			}},
			{Label: "Settings & Rules", Accelerator: "CmdOrCtrl+4", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.Show(app.PageSettings)
			}},
			mygo.Separator(),
			{Label: "Switch Appearance", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ToggleTheme()
			}},
		}},
		{Role: mygo.RoleWindowMenu},
	}))
}
