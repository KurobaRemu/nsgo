package nsgotest

import (
	"bytes"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ValueDrag drives an in-progress desktop value drag across views and windows
// in a headless test. Start one with App.StartValueDrag or
// Surface.StartValueDrag, move it over candidate targets with MoveTo,
// MoveToPoint or Leave, and finish with DropOn, DropAt or Cancel.
type ValueDrag struct {
	source    *App
	sourceID  core.NodeID
	value     core.DragValue
	allowMove bool
	overApp   *App
	overID    core.NodeID
	lastLocal core.Point
	lastPage  core.Point
	ended     bool
}

// Value returns a copy of the DragValue payload carried by this drag.
func (d *ValueDrag) Value() core.DragValue {
	return core.DragValue{Type: d.value.Type, Data: bytes.Clone(d.value.Data)}
}

// StartValueDrag starts a desktop value drag from the view selector matches,
// or the nearest ancestor around it with Desktop.DragValue within the modal it
// is in. It fails when that view offers no value (empty Type) or is disabled,
// or when none matches.
func (a *App) StartValueDrag(selector string) *ValueDrag {
	a.t.Helper()
	a.step("startValueDrag(%s)", selector)
	if a.target != nil {
		a.t.Skipf("nsgotest: the test reports what a platform would (%s): it runs headless only", a.stepName)
	}
	v := a.pick(selector, "view dragging a value", func(m *View) (*View, bool) {
		for p := m; p != nil; p = p.Parent {
			if p.Props.DragValue != nil && p.Props.DragValue.Type != "" {
				return p, !p.disabled(nil)
			}
			if p.Kind == KindModal {
				break
			}
		}
		return nil, false
	})
	val := core.DragValue{
		Type: v.Props.DragValue.Type,
		Data: bytes.Clone(v.Props.DragValue.Data),
	}
	return &ValueDrag{
		source:    a,
		sourceID:  v.ID,
		value:     val,
		allowMove: v.Props.DragValueMove,
	}
}

// DragValueTo drags a value from fromSelector onto toSelector in target (or
// this surface when target is nil), delivering enter, drop, leave and source
// end events, and returns the DragOperation reported to the source.
func (a *App) DragValueTo(fromSelector string, target *Surface, toSelector string) core.DragOperation {
	a.t.Helper()
	return a.StartValueDrag(fromSelector).DropOn(target, toSelector)
}

// DropValue drops value directly on the view selector matches (or the nearest
// enabled ancestor accepting value.Type within its modal), delivering enter,
// drop and leave events. It fails when value.Type is empty or no enabled
// accepting view matches.
func (a *App) DropValue(selector string, value core.DragValue) {
	a.t.Helper()
	a.step("dropValue(%s)", selector)
	if a.target != nil {
		a.t.Skipf("nsgotest: the test reports what a platform would (%s): it runs headless only", a.stepName)
	}
	if value.Type == "" {
		a.t.Fatalf("nsgotest: DropValue requires a non-empty DragValue.Type")
	}
	v := a.pick(selector, "view hearing value drops", func(m *View) (*View, bool) {
		return matchValueDropAncestor(m, value.Type)
	})
	local, page := v.center()
	a.dispatch(driver.Event{Kind: driver.EventValueDragEnter, ID: v.ID, Text: value.Type, Point: local, Page: page})
	a.dispatch(driver.Event{Kind: driver.EventValueDrop, ID: v.ID, Text: value.Type, Data: bytes.Clone(value.Data), Point: local, Page: page})
	a.dispatch(driver.Event{Kind: driver.EventValueDragLeave, ID: v.ID, Text: value.Type, Point: local, Page: page})
}

// DragValueOut drags a value out from the view selector matches, returning the
// offered DragValue and ending the drag with op on OnDragValueEnd. It fails
// when that view offers no value or is disabled, or when none matches.
func (a *App) DragValueOut(selector string, op core.DragOperation) core.DragValue {
	a.t.Helper()
	d := a.StartValueDrag(selector)
	val := d.Value()
	d.finish(op)
	return val
}

// MoveTo moves the drag to the center of the view selector matches in target
// (or the source's surface when target is nil), delivering leave/enter/move
// events as the accepting target changes.
func (d *ValueDrag) MoveTo(target *Surface, selector string) {
	d.source.t.Helper()
	d.ensureActive("MoveTo")
	dstApp := d.surfaceApp(target)
	dstApp.step("valueDrag.moveTo(%s)", selector)
	matched := d.findExact(dstApp, selector)
	local, page := matched.center()
	d.moveAt(dstApp, matched, local, page)
}

// MoveToPoint moves the drag to local coordinates inside the view selector
// matches in target (or the source's surface when target is nil), delivering
// leave/enter/move events as the accepting target changes.
func (d *ValueDrag) MoveToPoint(target *Surface, selector string, local core.Point) {
	d.source.t.Helper()
	d.ensureActive("MoveToPoint")
	dstApp := d.surfaceApp(target)
	dstApp.step("valueDrag.moveToPoint(%s)", selector)
	matched := d.findExact(dstApp, selector)
	page := matched.pagePoint(local)
	d.moveAt(dstApp, matched, local, page)
}

// Leave moves the drag off any currently hovered target view, delivering
// OnValueDragLeave if one was entered.
func (d *ValueDrag) Leave() {
	d.source.t.Helper()
	d.ensureActive("Leave")
	d.leaveCurrent()
}

// DropOn moves the drag to the center of selector in target (or the source's
// surface when target is nil) and drops it there. If an enabled view accepting
// the value's Type is reached, it delivers OnValueDrop and OnValueDragLeave to
// that target and OnDragValueEnd (DragMoved when DragValueMove is set, else
// DragCopied) to the source. Otherwise it cancels the drag and reports
// DragCancelled to the source.
func (d *ValueDrag) DropOn(target *Surface, selector string) core.DragOperation {
	d.source.t.Helper()
	d.ensureActive("DropOn")
	dstApp := d.surfaceApp(target)
	dstApp.step("valueDrag.dropOn(%s)", selector)
	matched := d.findExact(dstApp, selector)
	local, page := matched.center()
	return d.dropAt(dstApp, matched, local, page)
}

// DropAt drops the drag at local coordinates inside the view selector matches
// in target (or the source's surface when target is nil).
func (d *ValueDrag) DropAt(target *Surface, selector string, local core.Point) core.DragOperation {
	d.source.t.Helper()
	d.ensureActive("DropAt")
	dstApp := d.surfaceApp(target)
	dstApp.step("valueDrag.dropAt(%s)", selector)
	matched := d.findExact(dstApp, selector)
	page := matched.pagePoint(local)
	return d.dropAt(dstApp, matched, local, page)
}

// Cancel leaves any hovered target view and ends the drag on the source with
// core.DragCancelled.
func (d *ValueDrag) Cancel() {
	d.source.t.Helper()
	d.ensureActive("Cancel")
	d.source.step("valueDrag.cancel()")
	d.leaveCurrent()
	d.finish(core.DragCancelled)
}

func (d *ValueDrag) ensureActive(method string) {
	d.source.t.Helper()
	if d.ended {
		d.source.t.Fatalf("nsgotest: ValueDrag.%s called after drag already ended", method)
	}
}

func (d *ValueDrag) surfaceApp(target *Surface) *App {
	d.source.t.Helper()
	if target == nil {
		return d.source
	}
	return target.open()
}

func (d *ValueDrag) findExact(dstApp *App, selector string) *View {
	dstApp.t.Helper()
	sel, err := parseSelector(selector)
	if err != nil {
		dstApp.t.Fatalf("nsgotest: %v", err)
	}
	vs := dstApp.resolve(sel)
	if len(vs) != 1 {
		dstApp.failWithDumpf("nsgotest: %d views match %q", len(vs), selector)
	}
	return vs[0]
}

// matchValueDropAncestor walks upward from m within its modal scope and
// returns the innermost view that matches valueType, along with whether it is
// enabled.
func matchValueDropAncestor(m *View, valueType string) (*View, bool) {
	for p := m; p != nil; p = p.Parent {
		dp := p.Props.driverProps()
		if driver.MatchesValueDropType(&dp, valueType) {
			return p, !p.disabled(nil)
		}
		if p.Kind == KindModal {
			break
		}
	}
	return nil, false
}

// topModalView returns the newest visible modal on dstApp, or nil if none.
func topModalView(dstApp *App) *View {
	root := dstApp.views[dstApp.rootID]
	if root == nil {
		return nil
	}
	var top *View
	var walk func(v *View)
	walk = func(v *View) {
		if v == nil || v.Style.Hidden || v.Style.Opacity <= 0 {
			return
		}
		if v.Kind == KindModal {
			top = v
		}
		for _, c := range v.Children {
			walk(c)
		}
	}
	walk(root)
	return top
}

// resolveDropTarget finds the accepting enabled target ancestor of matched,
// respecting the topmost modal on dstApp, and returns the local coordinates
// inside that target.
func (d *ValueDrag) resolveDropTarget(dstApp *App, matched *View, page core.Point) (*View, core.Point) {
	if modal := topModalView(dstApp); modal != nil && !matched.within(modal) {
		return nil, core.Point{}
	}
	target, enabled := matchValueDropAncestor(matched, d.value.Type)
	if target == nil || !enabled {
		return nil, core.Point{}
	}
	return target, target.localPoint(page)
}

func (d *ValueDrag) moveAt(dstApp *App, matched *View, _ core.Point, page core.Point) {
	target, targetLocal := d.resolveDropTarget(dstApp, matched, page)
	if target == nil {
		d.leaveCurrent()
		return
	}
	if d.overApp == dstApp && d.overID == target.ID {
		d.lastLocal = targetLocal
		d.lastPage = page
		dstApp.dispatch(driver.Event{
			Kind:  driver.EventValueDragMove,
			ID:    target.ID,
			Text:  d.value.Type,
			Point: targetLocal,
			Page:  page,
		})
		return
	}
	d.leaveCurrent()
	d.overApp = dstApp
	d.overID = target.ID
	d.lastLocal = targetLocal
	d.lastPage = page
	dstApp.dispatch(driver.Event{
		Kind:  driver.EventValueDragEnter,
		ID:    target.ID,
		Text:  d.value.Type,
		Point: targetLocal,
		Page:  page,
	})
}

func (d *ValueDrag) dropAt(dstApp *App, matched *View, _ core.Point, page core.Point) core.DragOperation {
	target, targetLocal := d.resolveDropTarget(dstApp, matched, page)
	if target == nil {
		d.leaveCurrent()
		d.finish(core.DragCancelled)
		return core.DragCancelled
	}
	if d.overApp != dstApp || d.overID != target.ID {
		d.leaveCurrent()
		d.overApp = dstApp
		d.overID = target.ID
		d.lastLocal = targetLocal
		d.lastPage = page
		dstApp.dispatch(driver.Event{
			Kind:  driver.EventValueDragEnter,
			ID:    target.ID,
			Text:  d.value.Type,
			Point: targetLocal,
			Page:  page,
		})
	} else {
		d.lastLocal = targetLocal
		d.lastPage = page
	}
	dstApp.dispatch(driver.Event{
		Kind:  driver.EventValueDrop,
		ID:    target.ID,
		Text:  d.value.Type,
		Data:  bytes.Clone(d.value.Data),
		Point: targetLocal,
		Page:  page,
	})
	d.leaveCurrent()
	op := core.DragCopied
	if d.allowMove {
		op = core.DragMoved
	}
	d.finish(op)
	return op
}

func (d *ValueDrag) leaveCurrent() {
	if d.overApp == nil || d.overID == 0 {
		return
	}
	app, id := d.overApp, d.overID
	local, page := d.lastLocal, d.lastPage
	d.overApp, d.overID = nil, 0
	if app.tree != nil && !app.tree.Closed() {
		app.dispatch(driver.Event{
			Kind:  driver.EventValueDragLeave,
			ID:    id,
			Text:  d.value.Type,
			Point: local,
			Page:  page,
		})
	}
}

func (d *ValueDrag) finish(op core.DragOperation) {
	if d.ended {
		return
	}
	d.ended = true
	if d.source.tree != nil && !d.source.tree.Closed() {
		d.source.dispatch(driver.Event{
			Kind:  driver.EventDragValueEnd,
			ID:    d.sourceID,
			Index: int(op),
		})
	}
}
