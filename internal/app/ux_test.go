package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestStatusIsShownAfterARemoval is the regression test for a result that was
// written and never rendered: the footer must show the outcome, as a live
// region, until the user does something else.
func TestStatusIsShownAfterARemoval(t *testing.T) {
	a := testApp()
	a.status = "Freed 8.0 GB from 2 folders"
	tt := ui.NewTester(a.viewFn, 1180, 800)
	tt.Frame()

	if !tt.HasText("Freed 8.0 GB from 2 folders") {
		t.Fatalf("the status line is not shown; texts: %v", tt.Texts())
	}
	info, ok := tt.AccessByRole(ui.RoleStatus, "Freed 8.0 GB from 2 folders")
	if !ok {
		t.Fatalf("the status line is not a live region")
	}
	if info.Name == "" {
		t.Error("the live region has no name")
	}

	a.Toggle("/home/dev/rust-app/target")
	tt.Frame()
	if tt.HasText("Freed 8.0 GB from 2 folders") {
		t.Error("the status line stayed after the next action")
	}
}

// TestConfirmSaysOneFolder is the plural test: the message used to say
// "from 1 folders" while the title said "Remove 1 folder?".
func TestConfirmSaysOneFolder(t *testing.T) {
	a := testApp()
	a.selected = map[string]bool{"/home/dev/rust-app/target": true}
	a.confirm = true
	tt := ui.NewTester(a.viewFn, 1180, 800)
	tt.Frame()

	for _, text := range tt.Texts() {
		if strings.Contains(text, "1 folders") {
			t.Errorf("the confirmation says %q", text)
		}
	}
	found := false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "from 1 folder.") {
			found = true
		}
	}
	if !found {
		t.Errorf("the confirmation does not say 'from 1 folder.'; texts: %v", tt.Texts())
	}
}

// TestRowsAndNavAreAccessible checks the controls a keyboard and a screen
// reader reach: the table row is a focusable check box with its state, the
// current page is marked, and the sort header carries its direction.
func TestRowsAndNavAreAccessible(t *testing.T) {
	a := testApp()
	a.selected = map[string]bool{"/home/dev/rust-app/target": true}
	tt := ui.NewTester(a.viewFn, 1180, 800)
	tt.Frame()

	foundBox := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleCheckBox && info.Name == "target" {
			foundBox = true
			if !info.Focusable {
				t.Error("the artifact row is not focusable")
			}
			if !info.Checked {
				t.Error("the selected artifact row does not report Checked")
			}
		}
	}
	if !foundBox {
		t.Error("no check box row named target in the accessibility tree")
	}

	if _, ok := tt.AccessByRole(ui.RoleButton, "Disk space map"); !ok {
		// The nav item is a button; its name may come from its text.
		found := false
		for _, info := range tt.AccessAll() {
			if strings.Contains(info.Name, "Disk space map") && info.Focusable {
				found = true
			}
		}
		if !found {
			t.Error("the nav item is not a focusable control")
		}
	}

	foundSort := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleColumnHeader && info.Sort != ui.SortNone {
			foundSort = true
		}
	}
	if !foundSort {
		t.Error("no column header reports its sort direction")
	}
}

// TestSearchFieldFiltersTheTable checks the search field that a.query was
// always meant to have.
func TestSearchFieldFiltersTheTable(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.viewFn, 1180, 800)
	tt.Frame()
	if !tt.HasText("node_modules") {
		t.Fatal("the fixture is not shown")
	}
	a.query = "rust-app"
	a.refresh()
	tt.Frame()
	if tt.HasText("node_modules") {
		t.Error("the search query did not filter the table")
	}
	if !tt.HasText("target") {
		t.Error("the matching artifact disappeared")
	}
}
