package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Gotarr/lost-ui/internal/eve"
)

// savePage stores settings files of the current profile in another settings folder.
// EVE only uses settings_Default, so other folders are storage that the Load page
// copies back from.
type savePage struct {
	u      *ui
	target *widget.Select
	groups []*importGroup
	body   *fyne.Container
	root   fyne.CanvasObject
}

func newSavePage(u *ui) *savePage {
	p := &savePage{u: u, body: container.NewStack()}
	p.target = widget.NewSelect(nil, nil)
	p.target.PlaceHolder = "Select a folder"
	create := widget.NewButtonWithIcon("New folder", theme.FolderNewIcon(), p.newFolder)
	sel := widget.NewButtonWithIcon("Save selected", theme.DocumentSaveIcon(), func() { p.run(false) })
	sel.Importance = widget.HighImportance
	all := widget.NewButton("Save all", func() { p.run(true) })

	help := widget.NewLabel("EVE always uses settings_Default. Save settings into another folder to keep " +
		"them, then copy them back on the Load page. Files overwritten in the target folder are backed up there.")
	help.Wrapping = fyne.TextWrapWord
	bar := container.NewBorder(nil, nil, widget.NewLabel("Save to"), create, p.target)
	top := container.NewVBox(heading("Save settings"), help, bar, widget.NewSeparator())
	p.root = container.NewBorder(top, container.NewHBox(sel, all), nil, nil, p.body)
	return p
}

func (p *savePage) content() fyne.CanvasObject { return p.root }

func (p *savePage) refresh() {
	p.refreshTargets("")
	// Keep the ticked files: refresh also runs when character names arrive.
	keep := map[eve.File]bool{}
	for _, f := range p.chosen(false) {
		keep[f] = true
	}
	p.groups = nil
	var row []fyne.CanvasObject
	for _, k := range []eve.Kind{eve.Char, eve.User} {
		g := &importGroup{files: p.u.sorted(p.u.files, k)}
		if len(g.files) == 0 {
			continue
		}
		var opts, selected []string
		for _, f := range g.files {
			opts = append(opts, importLabel(p.u, f))
			if keep[f] {
				selected = append(selected, importLabel(p.u, f))
			}
		}
		g.check = widget.NewCheckGroup(opts, nil)
		g.check.Selected = selected
		p.groups = append(p.groups, g)
		title := "Characters"
		if k == eve.User {
			title = "Accounts"
		}
		row = append(row, container.NewVBox(heading(title), g.check))
	}
	if len(row) == 0 {
		p.body.Objects = []fyne.CanvasObject{placeholder("No settings files in this profile")}
	} else {
		p.body.Objects = []fyne.CanvasObject{container.NewVScroll(container.NewGridWithColumns(2, row...))}
	}
	p.body.Refresh()
}

// refreshTargets lists the other profiles of the server and selects want (or keeps
// the current choice).
func (p *savePage) refreshTargets(want string) {
	if want == "" {
		want = p.target.Selected
	}
	var opts []string
	if p.u.profile != nil {
		profiles, err := p.u.store.Profiles(p.u.profile.Server)
		if err != nil {
			p.u.showError(err)
		}
		for _, name := range profiles {
			if name != p.u.profile.Name {
				opts = append(opts, name)
			}
		}
	}
	p.target.Options = opts
	p.target.ClearSelected()
	for _, o := range opts {
		if o == want {
			p.target.SetSelected(o)
		}
	}
}

func (p *savePage) newFolder() {
	if p.u.profile == nil {
		return
	}
	name := widget.NewEntry()
	name.SetPlaceHolder("e.g. PvP")
	items := []*widget.FormItem{widget.NewFormItem("settings_", name)}
	d := dialog.NewForm("New settings folder", "Create", "Cancel", items, func(ok bool) {
		if !ok {
			return
		}
		prof, err := p.u.store.CreateProfile(p.u.profile.Server, strings.TrimSpace(name.Text))
		if err != nil {
			p.u.showError(err)
			return
		}
		p.refreshTargets(prof.Name)
		p.u.setStatus("Created " + prof.Name)
	}, p.u.win)
	d.Resize(fyne.NewSize(420, 0))
	d.Show()
}

// chosen returns the ticked files, or all files of the page.
func (p *savePage) chosen(all bool) []eve.File {
	var files []eve.File
	for _, g := range p.groups {
		ticked := map[string]bool{}
		for _, s := range g.check.Selected {
			ticked[s] = true
		}
		for _, f := range g.files {
			if all || ticked[importLabel(p.u, f)] {
				files = append(files, f)
			}
		}
	}
	return files
}

func (p *savePage) run(all bool) {
	if p.target.Selected == "" {
		p.u.showError(fmt.Errorf("select or create a folder to save to"))
		return
	}
	files := p.chosen(all)
	if len(files) == 0 {
		return
	}
	dst := eve.Profile{Store: p.u.store, Server: p.u.profile.Server, Name: p.target.Selected}
	if err := p.u.profile.SaveTo(dst, files); err != nil {
		p.u.showError(err)
		return
	}
	p.u.setStatus(fmt.Sprintf("Saved %d files to %s", len(files), dst.Name))
	p.u.reload() // the Load page lists the saved files
}
