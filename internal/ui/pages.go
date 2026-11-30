package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Gotarr/lost-ui/internal/eve"
)

// copyPage copies the settings of one character or account to others.
type copyPage struct {
	u        *ui
	kind     eve.Kind
	items    []eve.File
	sourceID string

	source       *widget.Select
	both         *widget.Check
	toggle, copy *widget.Button
	checks       map[string]*widget.Check
	body         *fyne.Container
	root         fyne.CanvasObject
}

func newCopyPage(u *ui, k eve.Kind) *copyPage {
	p := &copyPage{u: u, kind: k, checks: map[string]*widget.Check{}, body: container.NewStack()}
	noun := "character"
	if k == eve.User {
		noun = "account"
	}
	p.source = widget.NewSelect(nil, func(string) {
		if i := p.source.SelectedIndex(); i >= 0 {
			p.sourceID = p.items[i].ID
		}
		p.update()
	})
	p.source.PlaceHolder = "Select source " + noun
	p.both = widget.NewCheck("Also copy linked account settings", nil)
	p.toggle = widget.NewButton("Select all", p.toggleAll)
	p.copy = widget.NewButtonWithIcon("Copy settings", theme.ContentCopyIcon(), p.run)
	p.copy.Importance = widget.HighImportance
	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), u.reload)

	title := "Characters"
	if k == eve.User {
		title = "Accounts"
	}
	bar := container.NewBorder(nil, nil, widget.NewLabel("Copy from"), container.NewHBox(p.toggle, p.copy, refresh), p.source)
	top := container.NewVBox(heading(title), bar)
	if k == eve.Char {
		top.Add(p.both)
	}
	top.Add(widget.NewSeparator())
	p.root = container.NewBorder(top, nil, nil, nil, p.body)
	return p
}

func (p *copyPage) content() fyne.CanvasObject { return p.root }

func (p *copyPage) refresh() {
	p.items = p.u.sorted(p.u.files, p.kind)
	checked := map[string]bool{}
	for id, c := range p.checks {
		checked[id] = c.Checked
	}
	p.checks = map[string]*widget.Check{}
	var names []string
	var cards []fyne.CanvasObject
	sourceIdx := -1
	for i, f := range p.items {
		names = append(names, p.u.name(f))
		if f.ID == p.sourceID {
			sourceIdx = i
		}
		c := widget.NewCheck("Copy here", func(bool) { p.update() })
		c.Checked = checked[f.ID]
		p.checks[f.ID] = c
		cards = append(cards, p.u.card(f, p.subtitle(f), c))
	}
	p.source.Options = names
	if sourceIdx >= 0 {
		p.source.SetSelectedIndex(sourceIdx)
	} else {
		p.sourceID = ""
		p.source.ClearSelected()
	}
	if len(cards) == 0 {
		p.body.Objects = []fyne.CanvasObject{placeholder("No settings files in this profile")}
	} else {
		p.body.Objects = []fyne.CanvasObject{cardGrid(cards, p.kind)}
	}
	p.body.Refresh()
	p.update()
}

func (p *copyPage) subtitle(f eve.File) string {
	if f.Kind == eve.User {
		for _, l := range p.u.links {
			if l.AccID == f.ID {
				return p.u.charNames(l.CharIDs)
			}
		}
		return ""
	}
	if l, ok := p.u.linkOf(f.ID); ok {
		return "Account " + l.AccID
	}
	return ""
}

// update syncs the buttons and checkboxes with the current selection.
func (p *copyPage) update() {
	n := 0
	for id, c := range p.checks {
		if id == p.sourceID {
			c.SetChecked(false)
			c.Disable()
			continue
		}
		if p.sourceID == "" {
			c.Disable()
		} else {
			c.Enable()
		}
		if c.Checked {
			n++
		}
	}
	if n == 0 {
		p.copy.SetText("Copy settings")
		p.copy.Disable()
	} else {
		p.copy.SetText(fmt.Sprintf("Copy settings (%d)", n))
		p.copy.Enable()
	}
	if p.sourceID == "" {
		p.toggle.Disable()
	} else {
		p.toggle.Enable()
	}
	if n > 0 && n == len(p.checks)-1 {
		p.toggle.SetText("Deselect all")
	} else {
		p.toggle.SetText("Select all")
	}
	_, linked := p.u.linkOf(p.sourceID)
	if linked {
		p.both.Show()
	} else {
		p.both.SetChecked(false)
		p.both.Hide()
	}
}

func (p *copyPage) toggleAll() {
	all := p.toggle.Text == "Select all"
	for id, c := range p.checks {
		if id != p.sourceID {
			c.Checked = all
			c.Refresh()
		}
	}
	p.update()
}

func (p *copyPage) selected() []string {
	var ids []string
	for _, f := range p.items {
		if c := p.checks[f.ID]; c.Checked && f.ID != p.sourceID {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

func (p *copyPage) run() {
	targets := p.selected()
	if p.sourceID == "" || len(targets) == 0 {
		return
	}
	var err error
	if accs, srcAcc := p.linkedAccounts(targets); len(accs) > 0 {
		err = p.u.profile.CopyBoth(p.sourceID, srcAcc, targets, accs)
	} else {
		err = p.u.profile.Copy(p.kind, p.sourceID, targets)
	}
	if err != nil {
		p.u.showError(err)
		return
	}
	for _, c := range p.checks {
		c.Checked = false
	}
	p.both.SetChecked(false)
	p.u.setStatus(fmt.Sprintf("Settings copied to %d, backup created", len(targets)))
	p.u.reload()
}

// linkedAccounts returns the accounts linked to the target characters (excluding the
// source's own account) when "also copy account settings" is checked.
func (p *copyPage) linkedAccounts(targets []string) (accs []string, srcAcc string) {
	if p.kind != eve.Char || !p.both.Checked {
		return nil, ""
	}
	src, ok := p.u.linkOf(p.sourceID)
	if !ok {
		return nil, ""
	}
	seen := map[string]bool{}
	for _, t := range targets {
		if l, ok := p.u.linkOf(t); ok && l.AccID != src.AccID && !seen[l.AccID] {
			seen[l.AccID] = true
			accs = append(accs, l.AccID)
		}
	}
	return accs, src.AccID
}

// backupPage lists the backups of the profile and restores them.
type backupPage struct {
	u       *ui
	backups []eve.Backup
	current int
	list    *widget.List
	files   *fyne.Container
	restore *widget.Button
	root    fyne.CanvasObject
}

func newBackupPage(u *ui) *backupPage {
	p := &backupPage{u: u, current: -1, files: container.NewStack()}
	p.list = widget.NewList(
		func() int { return len(p.backups) },
		func() fyne.CanvasObject { return widget.NewLabel("2006-01-02 15:04:05 characters") },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			b := p.backups[i]
			o.(*widget.Label).SetText(b.Time.Local().Format("2006-01-02 15:04:05") + "  " + backupKind(b.Name))
		},
	)
	p.list.OnSelected = p.selectBackup
	p.restore = widget.NewButtonWithIcon("Restore", theme.HistoryIcon(), p.run)
	p.restore.Importance = widget.HighImportance
	p.restore.Disable()

	top := container.NewVBox(heading("Backups"),
		widget.NewLabel("A backup is created before every copy and load. Restoring writes the files back and removes the backup."),
		widget.NewSeparator())
	right := container.NewBorder(nil, container.NewHBox(p.restore), nil, nil, p.files)
	split := container.NewHSplit(p.list, right)
	split.Offset = 0.3
	p.root = container.NewBorder(top, nil, nil, nil, split)
	return p
}

func backupKind(name string) string {
	switch name[:4] {
	case "char":
		return "characters"
	case "user":
		return "accounts"
	case "impt":
		return "before load"
	case "save":
		return "before save"
	}
	return "characters + accounts"
}

func (p *backupPage) content() fyne.CanvasObject { return p.root }

func (p *backupPage) refresh() {
	p.backups = nil
	if p.u.profile != nil {
		b, err := p.u.profile.Backups()
		if err != nil {
			p.u.showError(err)
		}
		p.backups = b
	}
	p.current = -1
	p.list.UnselectAll()
	p.list.Refresh()
	p.restore.Disable()
	msg := "Select a backup to see what it contains"
	if len(p.backups) == 0 {
		msg = "Nothing to restore"
	}
	p.files.Objects = []fyne.CanvasObject{placeholder(msg)}
	p.files.Refresh()
}

func (p *backupPage) selectBackup(i widget.ListItemID) {
	p.current = i
	files, err := p.u.profile.BackupFiles(p.backups[i])
	if err != nil {
		p.u.showError(err)
		return
	}
	var cards []fyne.CanvasObject
	for _, k := range []eve.Kind{eve.Char, eve.User} {
		for _, f := range p.u.sorted(files, k) {
			sub := "Character"
			if k == eve.User {
				sub = "Account"
			}
			cards = append(cards, p.u.card(f, sub, nil))
		}
	}
	p.files.Objects = []fyne.CanvasObject{cardGrid(cards, eve.Char)}
	p.files.Refresh()
	p.restore.Enable()
}

func (p *backupPage) run() {
	if p.current < 0 {
		return
	}
	b := p.backups[p.current]
	dialog.ShowConfirm("Restore backup",
		"Overwrite the current files with the backup from "+b.Time.Local().Format("2006-01-02 15:04:05")+"?",
		func(ok bool) {
			if !ok {
				return
			}
			if err := p.u.profile.Restore(b); err != nil {
				p.u.showError(err)
				return
			}
			p.u.setStatus("Backup restored")
			p.u.reload()
		}, p.u.win)
}

// importPage copies settings files from other profiles of the same server.
type importPage struct {
	u      *ui
	groups []*importGroup
	body   *fyne.Container
	root   fyne.CanvasObject
}

type importGroup struct {
	files []eve.File
	check *widget.CheckGroup
}

func newImportPage(u *ui) *importPage {
	p := &importPage{u: u, body: container.NewStack()}
	sel := widget.NewButton("Load selected", func() { p.run(false) })
	sel.Importance = widget.HighImportance
	all := widget.NewButton("Load all", func() { p.run(true) })
	help := widget.NewLabel("Copy settings files from other folders of this server (for example ones you " +
		"saved on the Save page) into the current profile. Overwritten files are backed up first.")
	help.Wrapping = fyne.TextWrapWord
	top := container.NewVBox(heading("Load settings"), help, widget.NewSeparator())
	p.root = container.NewBorder(top, container.NewHBox(sel, all), nil, nil, p.body)
	return p
}

func (p *importPage) content() fyne.CanvasObject { return p.root }

func (p *importPage) refresh() {
	p.groups = nil
	var files []eve.File
	if p.u.profile != nil {
		var err error
		if files, err = p.u.profile.ImportCandidates(); err != nil {
			p.u.showError(err)
		}
	}
	byProfile := map[string][]eve.File{}
	var profiles []string
	var missing []string
	for _, f := range files {
		if _, ok := byProfile[f.Profile]; !ok {
			profiles = append(profiles, f.Profile)
		}
		byProfile[f.Profile] = append(byProfile[f.Profile], f)
		if _, ok := p.u.names[f.ID]; !ok && f.Kind == eve.Char {
			missing = append(missing, f.ID)
		}
	}
	if len(profiles) == 0 {
		p.body.Objects = []fyne.CanvasObject{placeholder("Nothing to import")}
		p.body.Refresh()
		return
	}
	acc := widget.NewAccordion()
	for _, prof := range profiles {
		var row []fyne.CanvasObject
		for _, k := range []eve.Kind{eve.Char, eve.User} {
			g := &importGroup{files: p.u.sorted(byProfile[prof], k)}
			if len(g.files) == 0 {
				continue
			}
			var opts []string
			for _, f := range g.files {
				opts = append(opts, importLabel(p.u, f))
			}
			g.check = widget.NewCheckGroup(opts, nil)
			p.groups = append(p.groups, g)
			title := "Characters"
			if k == eve.User {
				title = "Accounts"
			}
			row = append(row, container.NewVBox(heading(title), g.check))
		}
		acc.Append(widget.NewAccordionItem(prof, container.NewGridWithColumns(2, row...)))
	}
	p.body.Objects = []fyne.CanvasObject{container.NewVScroll(acc)}
	p.body.Refresh()
	if len(missing) > 0 {
		go p.u.resolveNames(missing)
	}
}

func importLabel(u *ui, f eve.File) string {
	if n := u.name(f); n != f.ID {
		return n + " (" + f.ID + ")"
	}
	return f.ID
}

func (p *importPage) run(all bool) {
	var files []eve.File
	for _, g := range p.groups {
		chosen := map[string]bool{}
		for _, s := range g.check.Selected {
			chosen[s] = true
		}
		for _, f := range g.files {
			if all || chosen[importLabel(p.u, f)] {
				files = append(files, f)
			}
		}
	}
	if len(files) == 0 {
		return
	}
	msg := fmt.Sprintf("Copy %d files into %s?\n\nClose EVE first: the client writes its settings "+
		"back when it exits and would undo this.", len(files), p.u.profile.Name)
	dialog.ShowConfirm("Load settings", msg, func(ok bool) {
		if !ok {
			return
		}
		if err := p.u.profile.Import(files); err != nil {
			p.u.showError(err)
			return
		}
		p.u.setStatus(fmt.Sprintf("Loaded %d files, backup created", len(files)))
		p.u.reload()
	}, p.u.win)
}

// linkPage ties up to three characters to the account they belong to.
type linkPage struct {
	u       *ui
	chars   []eve.File
	selects []*widget.Select
	links   *fyne.Container
	root    fyne.CanvasObject
}

func newLinkPage(u *ui) *linkPage {
	p := &linkPage{u: u, links: container.NewVBox()}
	row := container.NewGridWithColumns(3)
	for range 3 {
		s := widget.NewSelect(nil, nil)
		s.PlaceHolder = "Character"
		p.selects = append(p.selects, s)
		row.Add(s)
	}
	link := widget.NewButtonWithIcon("Link to last used account", theme.LoginIcon(), p.run)
	link.Importance = widget.HighImportance
	help := widget.NewLabel("Pick up to three characters of one account, then log in to that account in EVE " +
		"and log out again. Lost UI links them to the account that was used last. Linked accounts can be " +
		"edited below: remove single characters or add ones that are not linked yet.")
	help.Wrapping = fyne.TextWrapWord
	top := container.NewVBox(heading("Link accounts"), help, row, container.NewHBox(link),
		widget.NewSeparator(), heading("Linked accounts"))
	p.root = container.NewBorder(top, nil, nil, nil, container.NewVScroll(p.links))
	return p
}

func (p *linkPage) content() fyne.CanvasObject { return p.root }

func (p *linkPage) refresh() {
	p.chars = nil
	var names []string
	for _, f := range p.u.sorted(p.u.files, eve.Char) {
		if _, linked := p.u.linkOf(f.ID); !linked {
			p.chars = append(p.chars, f)
			names = append(names, p.u.name(f))
		}
	}
	for _, s := range p.selects {
		s.Options = names
		s.ClearSelected()
	}
	p.links.RemoveAll()
	if len(p.u.links) == 0 {
		p.links.Add(widget.NewLabel("No accounts linked yet"))
	}
	for _, l := range p.u.links {
		p.links.Add(p.linkRow(l))
	}
}

// linkRow shows one linked account: each character can be removed, and characters
// that are not linked yet can be added until the account has three.
func (p *linkPage) linkRow(l eve.Link) fyne.CanvasObject {
	row := container.NewHBox(widget.NewLabelWithStyle("Account "+l.AccID, fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true}))
	for _, id := range l.CharIDs {
		id := id
		rest := without(l.CharIDs, id)
		remove := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { p.save(l.AccID, rest) })
		remove.Importance = widget.LowImportance
		row.Add(container.NewHBox(widget.NewLabel(p.u.charNames([]string{id})), remove))
	}
	if len(l.CharIDs) < maxCharsPerAccount && len(p.chars) > 0 {
		chars := p.chars
		var names []string
		for _, f := range chars {
			names = append(names, p.u.name(f))
		}
		add := widget.NewSelect(names, nil)
		add.PlaceHolder = "Add character"
		add.OnChanged = func(string) {
			if i := add.SelectedIndex(); i >= 0 {
				p.save(l.AccID, append(append([]string{}, l.CharIDs...), chars[i].ID))
			}
		}
		row.Add(add)
	}
	unlink := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { p.save(l.AccID, nil) })
	return container.NewBorder(nil, nil, nil, unlink, row)
}

// save stores the characters of an account; no characters removes the link.
func (p *linkPage) save(accID string, charIDs []string) {
	if err := p.u.store.SetLink(accID, charIDs); err != nil {
		p.u.showError(err)
		return
	}
	p.u.reload()
}

// maxCharsPerAccount is the number of character slots of an EVE account.
const maxCharsPerAccount = 3

func without(ids []string, drop string) []string {
	var out []string
	for _, id := range ids {
		if id != drop {
			out = append(out, id)
		}
	}
	return out
}

func (p *linkPage) run() {
	seen := map[string]bool{}
	var ids []string
	for _, s := range p.selects {
		if i := s.SelectedIndex(); i >= 0 && !seen[p.chars[i].ID] {
			seen[p.chars[i].ID] = true
			ids = append(ids, p.chars[i].ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	acc, err := p.u.profile.LatestAccount()
	if err != nil {
		p.u.showError(err)
		return
	}
	// Add to an existing link instead of replacing its characters.
	for _, l := range p.u.links {
		if l.AccID == acc {
			ids = append(append([]string{}, l.CharIDs...), ids...)
		}
	}
	if len(ids) > maxCharsPerAccount {
		p.u.showError(fmt.Errorf("account %s would have %d characters; an account has only %d slots. "+
			"Remove characters from it below first", acc, len(ids), maxCharsPerAccount))
		return
	}
	p.save(acc, ids)
	p.u.setStatus("Linked to account " + acc)
}
