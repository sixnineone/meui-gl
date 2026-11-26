//go:build linux && !android

package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
)

// TestTrayMenuKeepsTheAppsIDs pins the one piece of the tray the click callback
// depends on: the D-Bus item id IS the app's TrayItem.ID, so SetOnMenu can hand
// back what the app set without a side table. A backend that renumbered items
// would still show a menu and would report the wrong entry on every click, with
// nothing failing anywhere — which is why this is asserted rather than assumed.
func TestTrayMenuKeepsTheAppsIDs(t *testing.T) {
	tree := buildMenu([]platform.TrayItem{
		{Label: "Open", ID: 101},
		{Label: "Pause", ID: 102, Checked: true},
		{Separator: true},
		{Label: "Nested", ID: 103, Children: []platform.TrayItem{{Label: "Child", ID: 104}}},
		{Label: "Quit", ID: 105},
	})
	if len(tree) != 5 {
		t.Fatalf("root has %d items, want 5", len(tree))
	}
	for i, want := range []int32{101, 102, 0, 103, 105} {
		if want != 0 && tree[i].Id != want {
			t.Errorf("item %d (%q) got id %d, want the app's %d",
				i, tree[i].Properties["label"].Value(), tree[i].Id, want)
		}
	}
	// The separator carries no label; find the nested one by its own id.
	var nested *dbusMenuItem
	for i := range tree {
		if tree[i].Id == 103 {
			nested = &tree[i]
		}
	}
	if nested == nil {
		t.Fatal("the item with ID 103 is missing")
	}
	if len(nested.Children) != 1 {
		t.Fatalf("nested item has %d children, want 1", len(nested.Children))
	}
	child, ok := nested.Children[0].Value().(dbusMenuItem)
	if !ok || child.Id != 104 {
		t.Errorf("child id = %v (ok=%v), want the app's 104", child.Id, ok)
	}
}

// TestTrayMenuAssignsIDsWhenTheAppDoesNot covers the other half: an app may build
// a menu without caring about ids, and then every item still needs a distinct one
// or the host cannot tell the clicks apart.
func TestTrayMenuAssignsIDsWhenTheAppDoesNot(t *testing.T) {
	tree := buildMenu([]platform.TrayItem{
		{Label: "One"}, {Label: "Two"}, {Label: "Three"},
	})
	seen := map[int32]bool{}
	for i, it := range tree {
		if it.Id <= 0 {
			t.Errorf("item %d got id %d; unset ids must be assigned", i, it.Id)
		}
		if seen[it.Id] {
			t.Errorf("id %d used twice", it.Id)
		}
		seen[it.Id] = true
	}
}

// TestTrayItemProperties pins the translation an app's flags go through, because
// a wrong one is invisible: a disabled item that still fires, or a checked item
// that never shows a checkmark, both look like a working menu.
func TestTrayItemProperties(t *testing.T) {
	sep := trayItemProps(platform.TrayItem{Separator: true})
	if sep["type"].Value() != "separator" {
		t.Errorf("separator type = %v, want \"separator\"", sep["type"].Value())
	}

	off := trayItemProps(platform.TrayItem{Label: "x", Disabled: true})
	if off["enabled"].Value() != false {
		t.Errorf("a disabled item reports enabled=%v", off["enabled"].Value())
	}
	on := trayItemProps(platform.TrayItem{Label: "x"})
	if on["enabled"].Value() != true {
		t.Errorf("an enabled item reports enabled=%v", on["enabled"].Value())
	}

	chk := trayItemProps(platform.TrayItem{Label: "x", Checked: true})
	if chk["toggle-type"].Value() != "checkmark" || chk["toggle-state"].Value() != int32(1) {
		t.Errorf("a checked item reports toggle-type=%v toggle-state=%v",
			chk["toggle-type"].Value(), chk["toggle-state"].Value())
	}

	sub := trayItemProps(platform.TrayItem{Label: "x", Children: []platform.TrayItem{{Label: "y"}}})
	if sub["children-display"].Value() != "submenu" {
		t.Errorf("an item with children reports children-display=%v", sub["children-display"].Value())
	}
}
