//go:build linux && !android

package sdl3

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
	"github.com/sixnineone/meui/platform"
)

// dbusTray is the Linux system tray: a StatusNotifierItem plus a DBusMenu,
// registered with the desktop's StatusNotifierWatcher.
//
// Ported from the widget-layer implementation that sat unused in
// meui/widgets/systemtray*.go — it had no consumer there, and the tray is an OS
// capability rather than a widget, so it belongs behind platform.Tray where an
// app reaches it the same way it reaches permissions or notifications.
//
// The widget copy's MenuItem carried its own Action closure; the seam's TrayItem
// carries an ID instead, which is the app's identifier and is used verbatim as
// the D-Bus item id, so the click callback needs no side table.
type dbusTray struct {
	conn   *dbus.Conn
	ownBus string

	title string

	mu        sync.Mutex
	iconPix   []iconPixmap
	iconName  string
	tooltip   tooltipData
	status    string
	attention bool
	removed   atomic.Bool

	menuMu   sync.Mutex
	menuTree []dbusMenuItem
	menuRev  uint32

	cbMu       sync.Mutex
	onActivate func()
	onSecond   func()
	onMenu     func(id int)
	onScroll   func(delta int, orientation string)
}

type iconPixmap struct {
	Width  int32
	Height int32
	Data   []byte
}

type tooltipData struct {
	IconName    string
	IconPixmaps []iconPixmap
	Title       string
	Description string
}

// dbusMenuItem uses []dbus.Variant for Children: the D-Bus type system has no
// recursive signature, and the spec defines children as "av". Signature (ia{sv}av).
type dbusMenuItem struct {
	Id         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}

type dbusGroupProperty struct {
	Id         int32
	Properties map[string]dbus.Variant
}

const (
	sniPath       dbus.ObjectPath = "/StatusNotifierItem"
	sniIface                      = "org.kde.StatusNotifierItem"
	watcherName                   = "org.kde.StatusNotifierWatcher"
	watcherPath   dbus.ObjectPath = "/StatusNotifierWatcher"
	watcherIface                  = "org.kde.StatusNotifierWatcher"
	propsIface                    = "org.freedesktop.DBus.Properties"
	dbusMenuPath  dbus.ObjectPath = "/com/canonical/dbusmenu"
	dbusMenuIface                 = "com.canonical.dbusmenu"
)

// newTray returns a registered tray, or (nil, false) when there is no session
// bus or no StatusNotifierWatcher — which is what App.Tray's contract means by
// "this backend has no tray support". A desktop without a tray host is not an
// error, so it reports absence rather than failing.
func newTray(title string) (platform.Tray, bool) {
	t := &dbusTray{title: title, status: "Active"}
	if err := t.register(); err != nil {
		log.Printf("tray: unavailable: %v", err)
		return nil, false
	}
	return t, true
}

func (t *dbusTray) register() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}
	t.conn = conn
	if len(conn.Names()) == 0 {
		conn.Close()
		return fmt.Errorf("connection has no assigned name")
	}
	t.ownBus = conn.Names()[0]

	for _, e := range []struct {
		path  dbus.ObjectPath
		iface string
	}{
		{sniPath, sniIface},
		{sniPath, propsIface},
		{dbusMenuPath, dbusMenuIface},
	} {
		if err := conn.Export(t, e.path, e.iface); err != nil {
			conn.Close()
			return fmt.Errorf("export %s: %w", e.iface, err)
		}
	}

	watcher := conn.Object(watcherName, watcherPath)
	if call := watcher.Call(watcherIface+".RegisterStatusNotifierItem", 0, t.ownBus); call.Err != nil {
		conn.Close()
		return fmt.Errorf("no StatusNotifierWatcher: %w", call.Err)
	}
	// Signals emitted before registration are lost, so re-announce the icon now.
	t.mu.Lock()
	t.emitIconLocked()
	t.mu.Unlock()
	return nil
}

// ── platform.Tray ───────────────────────────────────────────────────────────

func (t *dbusTray) SetIconPNG(data []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(data) == 0 {
		t.iconPix = nil
		return nil
	}
	pix, err := pngToARGB32(data)
	if err != nil {
		return err
	}
	t.iconPix = pix
	t.emitIconLocked()
	return nil
}

func (t *dbusTray) SetIconName(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.iconName = name
	if t.conn != nil {
		t.conn.Emit(sniPath, sniIface+".NewIcon")
	}
}

func (t *dbusTray) SetTooltip(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tooltip = tooltipData{Title: text, IconPixmaps: t.iconPix}
	if t.conn != nil {
		t.conn.Emit(sniPath, sniIface+".NewToolTip")
	}
}

func (t *dbusTray) SetTitle(title string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.title = title
	if t.conn != nil {
		t.conn.Emit(sniPath, sniIface+".NewTitle")
	}
}

func (t *dbusTray) SetMenu(items []platform.TrayItem) {
	t.menuMu.Lock()
	defer t.menuMu.Unlock()
	t.menuTree = buildMenu(items)
	t.menuRev++
	if t.conn != nil {
		t.conn.Emit(dbusMenuPath, dbusMenuIface+".LayoutUpdated", t.menuRev, int32(0))
	}
}

// Show and Hide map to the SNI Status property: a tray host hides an item whose
// status is Passive. Remove is terminal — it unregisters.
func (t *dbusTray) Show() {
	t.setStatus("Active")
}

func (t *dbusTray) Hide() {
	t.setStatus("Passive")
}

func (t *dbusTray) setStatus(status string) {
	t.mu.Lock()
	t.status = status
	t.mu.Unlock()
	if t.conn != nil {
		t.conn.Emit(sniPath, sniIface+".NewStatus", status)
	}
}

func (t *dbusTray) Remove() {
	if t.removed.Swap(true) {
		return
	}
	if t.conn != nil {
		w := t.conn.Object(watcherName, watcherPath)
		_ = w.Call(watcherIface+".UnregisterStatusNotifierItem", 0, t.ownBus)
		t.conn.Close()
		t.conn = nil
	}
}

func (t *dbusTray) SetOnActivate(fn func())          { t.cbMu.Lock(); t.onActivate = fn; t.cbMu.Unlock() }
func (t *dbusTray) SetOnSecondaryActivate(fn func()) { t.cbMu.Lock(); t.onSecond = fn; t.cbMu.Unlock() }
func (t *dbusTray) SetOnMenu(fn func(id int))        { t.cbMu.Lock(); t.onMenu = fn; t.cbMu.Unlock() }
func (t *dbusTray) SetOnScroll(fn func(int, string)) { t.cbMu.Lock(); t.onScroll = fn; t.cbMu.Unlock() }

func (t *dbusTray) emitIconLocked() {
	if t.conn == nil {
		return
	}
	t.conn.Emit(sniPath, sniIface+".NewIcon")
	t.conn.Emit(sniPath, sniIface+".NewToolTip")
}

// ── StatusNotifierItem D-Bus methods ────────────────────────────────────────

func (t *dbusTray) Activate(x, y int32) *dbus.Error {
	t.cbMu.Lock()
	fn := t.onActivate
	t.cbMu.Unlock()
	if fn != nil {
		platform.InvokeTask(fn)
	}
	return nil
}

func (t *dbusTray) SecondaryActivate(x, y int32) *dbus.Error {
	t.cbMu.Lock()
	fn := t.onSecond
	t.cbMu.Unlock()
	if fn != nil {
		platform.InvokeTask(fn)
	}
	return nil
}

func (t *dbusTray) ContextMenu(x, y int32) *dbus.Error {
	// DBusMenu renders the menu at the tray's position; this is the fallback for
	// desktops that do not implement it.
	return nil
}

func (t *dbusTray) Scroll(delta int32, orientation string) *dbus.Error {
	t.cbMu.Lock()
	fn := t.onScroll
	t.cbMu.Unlock()
	if fn != nil {
		platform.InvokeTask(func() { fn(int(delta), orientation) })
	}
	return nil
}

// ── org.freedesktop.DBus.Properties ─────────────────────────────────────────

func (t *dbusTray) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != sniIface {
		return nil, &dbus.ErrMsgUnknownInterface
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.propertiesLocked(), nil
}

func (t *dbusTray) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	if iface != sniIface {
		return dbus.Variant{}, &dbus.ErrMsgUnknownInterface
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.propertiesLocked()[prop]
	if !ok {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty",
			[]interface{}{"Unknown property: " + prop})
	}
	return v, nil
}

func (t *dbusTray) Set(iface, prop string, value dbus.Variant) *dbus.Error {
	return dbus.NewError("org.freedesktop.DBus.Error.PropertyReadOnly",
		[]interface{}{"StatusNotifierItem properties are read-only"})
}

func (t *dbusTray) propertiesLocked() map[string]dbus.Variant {
	id := sanitizeID(t.title)
	if id == "" {
		id = "meui-app"
	}
	p := map[string]dbus.Variant{
		"Category":             dbus.MakeVariant("Application"),
		"Id":                   dbus.MakeVariant(id),
		"Title":                dbus.MakeVariant(t.title),
		"Status":               dbus.MakeVariant(t.status),
		"WindowId":             dbus.MakeVariant(uint32(0)),
		"IconThemePath":        dbus.MakeVariant(""),
		"AttentionIconName":    dbus.MakeVariant(""),
		"AttentionIconPixmaps": dbus.MakeVariant([]iconPixmap{}),
		"AttentionMovieName":   dbus.MakeVariant(""),
		"ItemIsMenu":           dbus.MakeVariant(false),
		"IconName":             dbus.MakeVariant(t.iconName),
		"ToolTip":              dbus.MakeVariant(t.tooltip),
		"Menu":                 dbus.MakeVariant(dbusMenuPath),
	}
	if len(t.iconPix) > 0 {
		p["IconPixmaps"] = dbus.MakeVariant(t.iconPix)
	} else {
		p["IconPixmaps"] = dbus.MakeVariant([]iconPixmap{})
	}
	return p
}

// ── com.canonical.dbusmenu ─────────────────────────────────────────────────

func (t *dbusTray) GetLayout(parentId, recursionDepth int32, propertyNames []string) (uint32, dbusMenuItem, *dbus.Error) {
	t.menuMu.Lock()
	tree, rev := t.menuTree, t.menuRev
	t.menuMu.Unlock()

	root := dbusMenuItem{
		Id: 0,
		Properties: map[string]dbus.Variant{
			"visible": dbus.MakeVariant(false),
			"label":   dbus.MakeVariant("root"),
		},
	}
	for _, item := range tree {
		root.Children = append(root.Children, dbus.MakeVariant(item))
	}
	return rev, root, nil
}

func (t *dbusTray) Event(id int32, eventId string, data dbus.Variant, timestamp uint32) *dbus.Error {
	if eventId != "clicked" || id <= 0 {
		return nil
	}
	t.cbMu.Lock()
	fn := t.onMenu
	t.cbMu.Unlock()
	if fn != nil {
		// The id IS the app's TrayItem.ID, so it is handed back unchanged.
		platform.InvokeTask(func() { fn(int(id)) })
	}
	return nil
}

func (t *dbusTray) AboutToShow(id int32) (bool, *dbus.Error) { return true, nil }

func (t *dbusTray) GetGroupProperties(ids []int32, propertyNames []string) ([]dbusGroupProperty, *dbus.Error) {
	t.menuMu.Lock()
	tree := t.menuTree
	t.menuMu.Unlock()

	var all []dbusMenuItem
	var collect func(items []dbusMenuItem)
	collect = func(items []dbusMenuItem) {
		for _, item := range items {
			all = append(all, item)
			for _, cv := range item.Children {
				if v, ok := cv.Value().(dbusMenuItem); ok {
					collect([]dbusMenuItem{v})
				}
			}
		}
	}
	collect(tree)

	if len(ids) == 0 {
		for _, item := range all {
			ids = append(ids, item.Id)
		}
	}
	byID := make(map[int32]dbusMenuItem, len(all))
	for _, item := range all {
		byID[item.Id] = item
	}
	out := make([]dbusGroupProperty, 0, len(ids))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			out = append(out, dbusGroupProperty{Id: item.Id, Properties: item.Properties})
		}
	}
	return out, nil
}

// buildMenu assigns D-Bus ids from the app's TrayItem.ID. An item that leaves ID
// zero gets one from the counter, so a menu can be built without the app caring
// about ids — but an id the app DID set is never rewritten, because it is what
// SetOnMenu hands back.
func buildMenu(items []platform.TrayItem) []dbusMenuItem {
	next := int32(1)
	var build func(items []platform.TrayItem) []dbusMenuItem
	build = func(items []platform.TrayItem) []dbusMenuItem {
		out := make([]dbusMenuItem, 0, len(items))
		for _, item := range items {
			id := int32(item.ID)
			if id <= 0 {
				id = next
			}
			if id >= next {
				next = id + 1
			}
			node := dbusMenuItem{Id: id, Properties: trayItemProps(item)}
			if len(item.Children) > 0 {
				for _, child := range build(item.Children) {
					node.Children = append(node.Children, dbus.MakeVariant(child))
				}
			}
			out = append(out, node)
		}
		return out
	}
	return build(items)
}

func trayItemProps(item platform.TrayItem) map[string]dbus.Variant {
	props := map[string]dbus.Variant{}
	if item.Separator {
		props["type"] = dbus.MakeVariant("separator")
		props["visible"] = dbus.MakeVariant(true)
		return props
	}
	props["type"] = dbus.MakeVariant("standard")
	props["enabled"] = dbus.MakeVariant(!item.Disabled)
	props["visible"] = dbus.MakeVariant(true)
	props["label"] = dbus.MakeVariant(item.Label)
	// The seam's TrayItem has no "is a checkbox" flag, only Checked, so a checked
	// item is a checkmark item.
	if item.Checked {
		props["toggle-type"] = dbus.MakeVariant("checkmark")
		props["toggle-state"] = dbus.MakeVariant(int32(1))
	}
	if len(item.Children) > 0 {
		props["children-display"] = dbus.MakeVariant("submenu")
	}
	return props
}

func sanitizeID(title string) string {
	b := []byte(title)
	for i, c := range b {
		if c == ' ' || c == '\t' {
			b[i] = '_'
		}
	}
	return string(b)
}
