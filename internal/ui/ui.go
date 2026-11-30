// Package ui is the Fyne desktop interface of Lost UI.
package ui

import (
	"fmt"
	"image/color"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Gotarr/lost-ui/internal/esi"
	"github.com/Gotarr/lost-ui/internal/eve"
)

// darkTheme always uses the dark variant, like EVE Buddy and the game itself.
type darkTheme struct{ fyne.Theme }

func (t darkTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(n, theme.VariantDark)
}

type page interface {
	refresh()
	content() fyne.CanvasObject
}

type ui struct {
	win     fyne.Window
	store   eve.Store
	profile *eve.Profile
	esi     *esi.Client

	files     []eve.File
	names     map[string]string // character ID -> name
	links     []eve.Link
	portraits map[string]fyne.Resource

	pages    []page
	location *widget.Label
	status   *widget.Label
}

// Run opens the main window and blocks until it is closed.
func Run(version string) {
	a := app.NewWithID("io.github.gotarr.lostui")
	a.Settings().SetTheme(darkTheme{theme.DefaultTheme()})
	if md := a.Metadata(); version == "dev" && md.Release {
		version = "v" + md.Version // from FyneApp.toml via "fyne package --release"
	}
	u := &ui{
		win:       a.NewWindow("Lost UI"),
		esi:       esi.New(),
		names:     map[string]string{},
		portraits: map[string]fyne.Resource{},
		location:  widget.NewLabel(""),
		status:    widget.NewLabel(""),
	}
	u.win.SetContent(u.layout(version))
	u.win.Resize(fyne.NewSize(1100, 750))

	base, err := eve.DefaultBaseDir()
	if err == nil {
		u.store = eve.Store{Base: base}
		var server, profile string
		if server, profile, err = u.store.DefaultLocation(); err == nil {
			u.setProfile(server, profile)
		}
	}
	if err != nil {
		u.setStatus("No EVE settings found: " + err.Error())
	}
	u.win.ShowAndRun()
}

func (u *ui) layout(version string) fyne.CanvasObject {
	u.pages = []page{
		newCopyPage(u, eve.Char),
		newCopyPage(u, eve.User),
		newBackupPage(u),
		newSavePage(u),
		newImportPage(u),
		newLinkPage(u),
	}
	navItems := []struct {
		title string
		icon  fyne.Resource
	}{
		{"Characters", theme.AccountIcon()},
		{"Accounts", theme.ComputerIcon()},
		{"Backups", theme.HistoryIcon()},
		{"Save", theme.DocumentSaveIcon()},
		{"Load", theme.DownloadIcon()},
		{"Link accounts", theme.LoginIcon()},
	}
	stack := container.NewStack()
	show := func(i int) {
		stack.Objects = []fyne.CanvasObject{u.pages[i].content()}
		stack.Refresh()
	}
	nav := widget.NewList(
		func() int { return len(navItems) },
		func() fyne.CanvasObject {
			return container.NewHBox(widget.NewIcon(theme.AccountIcon()), widget.NewLabel("Link accounts"))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			box := o.(*fyne.Container)
			box.Objects[0].(*widget.Icon).SetResource(navItems[i].icon)
			box.Objects[1].(*widget.Label).SetText(navItems[i].title)
		},
	)
	nav.OnSelected = func(i widget.ListItemID) { show(i) }
	nav.Select(0)

	title := widget.NewLabelWithStyle("Lost UI", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	sidebar := container.NewBorder(title, widget.NewLabel(version), nil, nil, nav)

	change := widget.NewButtonWithIcon("Change folder", theme.FolderOpenIcon(), u.chooseFolder)
	statusBar := container.NewBorder(nil, nil,
		container.NewHBox(widget.NewIcon(theme.FolderIcon()), u.location, change), u.status)

	split := container.NewHSplit(sidebar, stack)
	split.Offset = 0.18
	return container.NewBorder(nil, container.NewVBox(widget.NewSeparator(), statusBar), nil, nil, split)
}

func (u *ui) setStatus(s string) { u.status.SetText(s) }

func (u *ui) setProfile(server, profile string) {
	u.profile = &eve.Profile{Store: u.store, Server: server, Name: profile}
	u.location.SetText(server + " / " + profile)
	u.reload()
}

// reload rereads the profile from disk and refreshes all pages.
// Character names come from ESI in the background.
func (u *ui) reload() {
	if u.profile == nil {
		return
	}
	files, err := u.profile.Files()
	if err != nil {
		u.showError(err)
		return
	}
	links, err := u.store.Links()
	if err != nil {
		u.showError(fmt.Errorf("reading lostui.conf: %w", err))
	}
	u.files, u.links = files, links
	u.refreshPages()
	go u.resolveNames(charIDs(files))
}

func (u *ui) resolveNames(ids []string) {
	names := u.esi.Names(ids)
	fyne.Do(func() {
		changed := false
		for id, n := range names {
			if u.names[id] != n {
				u.names[id] = n
				changed = true
			}
		}
		if changed {
			u.refreshPages()
		}
	})
}

func (u *ui) refreshPages() {
	for _, p := range u.pages {
		p.refresh()
	}
}

func (u *ui) showError(err error) { dialog.ShowError(err, u.win) }

// name returns the display name of a settings file.
func (u *ui) name(f eve.File) string {
	if f.Kind == eve.Char {
		if n, ok := u.names[f.ID]; ok {
			return n
		}
	}
	return f.ID
}

// sorted returns the files of a kind, sorted by display name.
func (u *ui) sorted(files []eve.File, k eve.Kind) []eve.File {
	var out []eve.File
	for _, f := range files {
		if f.Kind == k {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(u.name(out[i])), strings.ToLower(u.name(out[j]))
		if isNumber(a) && isNumber(b) && len(a) != len(b) {
			return len(a) < len(b) // unresolved IDs in numeric order
		}
		return a < b
	})
	return out
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// linkOf returns the account a character is linked to.
func (u *ui) linkOf(charID string) (eve.Link, bool) {
	for _, l := range u.links {
		for _, c := range l.CharIDs {
			if c == charID {
				return l, true
			}
		}
	}
	return eve.Link{}, false
}

func (u *ui) charNames(ids []string) string {
	var out []string
	for _, id := range ids {
		if n, ok := u.names[id]; ok {
			out = append(out, n)
		} else {
			out = append(out, id)
		}
	}
	return strings.Join(out, ", ")
}

// card shows a settings file as a card, with the portrait loaded in the background.
func (u *ui) card(f eve.File, subtitle string, content fyne.CanvasObject) *widget.Card {
	name := widget.NewLabelWithStyle(u.name(f), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	name.Truncation = fyne.TextTruncateEllipsis
	box := container.NewVBox(name)
	if subtitle != "" {
		sub := widget.NewLabel(subtitle)
		sub.Truncation = fyne.TextTruncateEllipsis
		sub.SizeName = theme.SizeNameCaptionText
		box.Add(sub)
	}
	if content != nil {
		box.Add(content)
	}
	c := widget.NewCard("", "", box)
	if f.Kind != eve.Char {
		return c
	}
	if res, ok := u.portraits[f.ID]; ok {
		c.SetImage(portrait(res))
		return c
	}
	go func() {
		b, err := u.esi.Portrait(f.ID)
		if err != nil {
			return
		}
		fyne.Do(func() {
			res := fyne.NewStaticResource(f.ID+".jpg", b)
			u.portraits[f.ID] = res
			c.SetImage(portrait(res))
		})
	}()
	return c
}

func portrait(res fyne.Resource) *canvas.Image {
	img := canvas.NewImageFromResource(res)
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSize(128, 128))
	return img
}

func charIDs(files []eve.File) []string {
	var ids []string
	for _, f := range files {
		if f.Kind == eve.Char {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// chooseFolder lets the user pick another server and profile folder.
func (u *ui) chooseFolder() {
	if u.store.Base == "" {
		u.showError(fmt.Errorf("EVE settings folder not found"))
		return
	}
	servers, err := u.store.Servers()
	if err != nil {
		u.showError(err)
		return
	}
	profile := widget.NewSelect(nil, nil)
	server := widget.NewSelect(servers, func(s string) {
		p, err := u.store.Profiles(s)
		if err != nil {
			u.showError(err)
			return
		}
		profile.Options = p
		profile.ClearSelected()
		if len(p) > 0 {
			profile.SetSelectedIndex(0)
		}
	})
	if u.profile != nil {
		server.SetSelected(u.profile.Server)
		profile.SetSelected(u.profile.Name)
	}
	form := []*widget.FormItem{
		widget.NewFormItem("Server", server),
		widget.NewFormItem("Profile", profile),
	}
	d := dialog.NewForm("Change folder", "Select", "Cancel", form, func(ok bool) {
		if ok && server.Selected != "" && profile.Selected != "" {
			u.setProfile(server.Selected, profile.Selected)
		}
	}, u.win)
	d.Resize(fyne.NewSize(500, 0))
	d.Show()
}

// heading is a page title in the style of the sidebar.
func heading(s string) fyne.CanvasObject {
	return widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

// cardGrid lays out cards in rows that wrap with the window width.
// Character cards are taller because they show a portrait.
func cardGrid(cards []fyne.CanvasObject, k eve.Kind) fyne.CanvasObject {
	size := fyne.NewSize(160, 260)
	if k == eve.User {
		size = fyne.NewSize(160, 130)
	}
	return container.NewVScroll(container.NewGridWrap(size, cards...))
}

func placeholder(s string) fyne.CanvasObject {
	return container.NewCenter(widget.NewLabel(s))
}
