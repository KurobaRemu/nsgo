//go:build linux && !android

package linux

import (
	"bytes"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// valueDrop is the surface's GtkDropTargetAsync for application-defined
// DragValue payloads dragged across windows (via X11 XDND or Wayland
// wl_data_device). Installed while at least one view accepts value drops, it
// filters incoming drops by MIME prefix (driver.DragValueMIMEPrefix) so file
// drags stay on fileDrop's GtkDropTarget untouched.
type valueDrop struct {
	target    uintptr      // GtkDropTargetAsync, 0 while no view takes value drops
	views     int          // views whose props.AcceptsValueDrop is true
	over      *view        // the destination the drag is currently over
	valueType string       // DragValue.Type while over != nil
	lastLocal driver.Point // last view-local point reported to over
	lastPage  driver.Point // last root/modal page point reported to over
}

// maxValueDropBytes caps cross-process async stream reads so a hostile or
// malformed sender cannot exhaust memory.
const maxValueDropBytes = 64 << 20
const valueDropReadChunk = 64 << 10

// setValueDropProps updates the window's value-drop target count and clears
// any active hover if v stopped accepting value drops or became disabled.
func (w *window) setValueDropProps(v *view, hadAccept bool) {
	hasAccept := v.props.AcceptsValueDrop
	switch {
	case !hadAccept && hasAccept:
		w.valueDrop.views++
	case hadAccept && !hasAccept:
		w.valueDrop.views--
	}
	if w.valueDrop.over == v && !driver.AcceptsValueDrop(&v.props, w.valueDrop.valueType) {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
	}
}

// forgetValueDestination removes a deleted view from value-drop tracking.
func (w *window) forgetValueDestination(v *view) {
	if w.dragOut.from == v {
		w.dragOut.from = nil
	}
	if w.valueDrop.over == v {
		w.valueDrop.over = nil
		w.valueDrop.valueType = ""
	}
	if v.props.AcceptsValueDrop {
		w.valueDrop.views--
		v.props.AcceptsValueDrop = false
	}
}

// updateValueDropTarget installs GtkDropTargetAsync while at least one view
// accepts value drops and removes it when none does.
func (w *window) updateValueDropTarget() {
	if w.surface == 0 {
		return
	}
	switch d := &w.valueDrop; {
	case d.views > 0 && d.target == 0:
		t := gtkDropTargetAsyncNew(0, gdkActionCopy|gdkActionMove)
		gtkEventControllerSetPropagationPhase(t, propagationPhaseCapture)
		gSignalConnect(t, "accept", cbValueDropAccept, w.handle)
		gSignalConnect(t, "drag-enter", cbValueDropEnter, w.handle)
		gSignalConnect(t, "drag-motion", cbValueDropMotion, w.handle)
		gSignalConnect(t, "drag-leave", cbValueDropLeave, w.handle)
		gSignalConnect(t, "drop", cbValueDrop, w.handle)
		gtkWidgetAddController(w.surface, t)
		d.target = t
	case d.views <= 0 && d.target != 0:
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		gtkWidgetRemoveController(w.surface, d.target)
		d.target = 0
	}
}

// valueDropDestination returns the innermost enabled view under surface point
// at accepting valueType, bounded by the topmost modal, along with its local
// and page coordinates.
func (w *window) valueDropDestination(at driver.Point, valueType string) (dest *view, local, page driver.Point) {
	if valueType == "" {
		return nil, driver.Point{}, driver.Point{}
	}
	root := w.view(w.root)
	if root == nil {
		return nil, driver.Point{}, driver.Point{}
	}
	scope := topModal(root)
	hitPt := at
	page = at
	if scope != root {
		origin := w.frameAt(scope.parent)
		hitPt = driver.Point{X: at.X - origin.X, Y: at.Y - origin.Y}
		page = scope.surfacePoint(at)
	}
	for v := hit(scope, hitPt, func(*view) bool { return true }); v != nil; v = v.parent {
		if driver.MatchesValueDropType(&v.props, valueType) {
			if v.props.Disabled {
				return nil, driver.Point{}, driver.Point{}
			}
			return v, v.surfacePoint(at), page
		}
		if v == scope {
			break
		}
	}
	return nil, driver.Point{}, driver.Point{}
}

// setValueDropOver transitions the hovered value-drop destination, reporting
// EventValueDragLeave, EventValueDragEnter or EventValueDragMove.
func (w *window) setValueDropOver(v *view, valueType string, local, page driver.Point) {
	d := &w.valueDrop
	old := d.over
	if old == v {
		if v != nil && !v.deleted {
			d.valueType = valueType
			d.lastLocal = local
			d.lastPage = page
			w.engine.Dispatch(driver.Event{
				Kind:  driver.EventValueDragMove,
				ID:    v.id,
				Text:  valueType,
				Point: local,
				Page:  page,
			})
		}
		return
	}
	if old != nil && !old.deleted {
		w.engine.Dispatch(driver.Event{
			Kind:  driver.EventValueDragLeave,
			ID:    old.id,
			Text:  d.valueType,
			Point: d.lastLocal,
			Page:  d.lastPage,
		})
	}
	d.over = v
	if v == nil {
		d.valueType = ""
		d.lastLocal = driver.Point{}
		d.lastPage = driver.Point{}
		return
	}
	d.valueType = valueType
	d.lastLocal = local
	d.lastPage = page
	w.engine.Dispatch(driver.Event{
		Kind:  driver.EventValueDragEnter,
		ID:    v.id,
		Text:  valueType,
		Point: local,
		Page:  page,
	})
}

func chosenValueDropAction(offered uint32) uint32 {
	switch {
	case offered&gdkActionMove != 0:
		return gdkActionMove
	case offered&gdkActionCopy != 0:
		return gdkActionCopy
	default:
		return 0
	}
}

func (w *window) valueDragOver(drop uintptr, at driver.Point) uint32 {
	valueType, _, ok := valueDropType(drop)
	if !ok {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		return 0
	}
	v, local, page := w.valueDropDestination(at, valueType)
	if v == nil {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		return 0
	}
	action := chosenValueDropAction(gdkDropGetActions(drop))
	if action == 0 {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		return 0
	}
	w.setValueDropOver(v, valueType, local, page)
	return action
}

func (w *window) handleValueDrop(drop uintptr, at driver.Point) bool {
	valueType, mime, ok := valueDropType(drop)
	if !ok {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		return false
	}
	v, local, page := w.valueDropDestination(at, valueType)
	if v == nil {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		return false
	}
	action := chosenValueDropAction(gdkDropGetActions(drop))
	if action == 0 {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
		return false
	}
	if w.valueDrop.over != v {
		w.setValueDropOver(v, valueType, local, page)
	}
	// Fast synchronous path for same-process cross-window drags.
	if drag := gdkDropGetDrag(drop); drag != 0 {
		if val, found := activeValueDrags[drag]; found && val.Type == valueType {
			w.deliverValueDrop(v, valueType, bytes.Clone(val.Data), local, page)
			gdkDropFinish(drop, action)
			return true
		}
	}
	// Cross-process fallback: read raw MIME bytes asynchronously from GdkDrop.
	gObjectRef(drop)
	mimes := stringArray([]string{mime})
	gdkDropReadAsync(drop, mimes.array(), 0, 0, cbAsync, async(func(source, result uintptr) {
		stream := gdkDropReadFinish(source, result, 0, 0)
		if stream == 0 {
			if !w.closing.Load() {
				w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
			}
			gdkDropFinish(drop, 0)
			gObjectUnref(drop)
			return
		}
		if w.closing.Load() {
			closePasteStream(stream)
			gdkDropFinish(drop, 0)
			gObjectUnref(drop)
			return
		}
		w.readValueDropChunk(drop, stream, v, valueType, local, page, action, nil)
	}))
	runtime.KeepAlive(mimes)
	return true
}

func (w *window) readValueDropChunk(drop, stream uintptr, v *view, valueType string, local, page driver.Point, action uint32, buf []byte) {
	gInputStreamReadBytesAsync(stream, valueDropReadChunk, 0, 0, cbAsync, async(func(source, result uintptr) {
		b := gInputStreamReadBytesFinish(source, result, 0)
		if b == 0 {
			closePasteStream(stream)
			if !w.closing.Load() {
				w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
			}
			gdkDropFinish(drop, 0)
			gObjectUnref(drop)
			return
		}
		var n uintptr
		ptr := gBytesGetData(b, &n)
		if n == 0 {
			gBytesUnref(b)
			closePasteStream(stream)
			if !w.closing.Load() && !v.deleted && driver.AcceptsValueDrop(&v.props, valueType) {
				w.deliverValueDrop(v, valueType, buf, local, page)
				gdkDropFinish(drop, action)
			} else {
				if !w.closing.Load() {
					w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
				}
				gdkDropFinish(drop, 0)
			}
			gObjectUnref(drop)
			return
		}
		if ptr != 0 && len(buf)+int(n) <= maxValueDropBytes {
			buf = append(buf, unsafe.Slice((*byte)(cPointer(ptr)), n)...)
		} else {
			gBytesUnref(b)
			closePasteStream(stream)
			if !w.closing.Load() {
				w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
			}
			gdkDropFinish(drop, 0)
			gObjectUnref(drop)
			return
		}
		gBytesUnref(b)
		w.readValueDropChunk(drop, stream, v, valueType, local, page, action, buf)
	}))
}

func (w *window) deliverValueDrop(v *view, valueType string, data []byte, local, page driver.Point) {
	w.engine.Dispatch(driver.Event{
		Kind:  driver.EventValueDrop,
		ID:    v.id,
		Text:  valueType,
		Data:  data,
		Point: local,
		Page:  page,
	})
	w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
}

// valueDropType inspects drop's GdkContentFormats for an NSGo value MIME type
// and returns the decoded DragValue.Type and the raw MIME string.
func valueDropType(drop uintptr) (valueType, mime string, ok bool) {
	if drop == 0 {
		return "", "", false
	}
	formats := gdkDropGetFormats(drop)
	if formats == 0 {
		return "", "", false
	}
	var n uintptr
	mimes := gdkContentFormatsGetMimeTypes(formats, &n)
	if mimes == 0 {
		return "", "", false
	}
	for i := uintptr(0); ; i++ {
		ptr := *(*uintptr)(cPointer(mimes + i*unsafe.Sizeof(uintptr(0))))
		if ptr == 0 {
			break
		}
		m := goString(ptr)
		if vt, matched := driver.DecodeDragValueMIME(m); matched {
			return vt, m, true
		}
	}
	return "", "", false
}

func valueDropAcceptCallback(target, drop, data uintptr) int32 {
	w := windowOf(data)
	if w == nil || w.closing.Load() {
		return 0
	}
	_, _, ok := valueDropType(drop)
	return boolInt(ok)
}

func valueDropMotionCallback(target, drop uintptr, x, y float64, data uintptr) uint32 {
	w := windowOf(data)
	if w == nil || w.closing.Load() {
		return 0
	}
	return w.valueDragOver(drop, driver.Point{X: driver.Points(x), Y: driver.Points(y)})
}

func valueDropLeaveCallback(target, drop, data uintptr) {
	if w := windowOf(data); w != nil && !w.closing.Load() {
		w.setValueDropOver(nil, "", driver.Point{}, driver.Point{})
	}
}

func valueDropCallback(target, drop uintptr, x, y float64, data uintptr) int32 {
	w := windowOf(data)
	if w == nil || w.closing.Load() {
		return 0
	}
	return boolInt(w.handleValueDrop(drop, driver.Point{X: driver.Points(x), Y: driver.Points(y)}))
}

var (
	gtkDropTargetAsyncNew         func(uintptr, uint32) uintptr
	gdkDropGetFormats             func(uintptr) uintptr
	gdkDropGetActions             func(uintptr) uint32
	gdkDropGetDrag                func(uintptr) uintptr
	gdkDropFinish                 func(uintptr, uint32)
	gdkDropReadAsync              func(uintptr, uintptr, int32, uintptr, uintptr, uintptr)
	gdkDropReadFinish             func(uintptr, uintptr, uintptr, uintptr) uintptr
	gdkContentFormatsGetMimeTypes func(uintptr, *uintptr) uintptr
	cbValueDropAccept             uintptr
	cbValueDropEnter              uintptr
	cbValueDropMotion             uintptr
	cbValueDropLeave              uintptr
	cbValueDrop                   uintptr
)

func bindValueDrop() {
	gtk := func(fn any, name string) { purego.RegisterLibFunc(fn, gtkLib, name) }
	gtk(&gtkDropTargetAsyncNew, "gtk_drop_target_async_new")
	gtk(&gdkDropGetFormats, "gdk_drop_get_formats")
	gtk(&gdkDropGetActions, "gdk_drop_get_actions")
	gtk(&gdkDropGetDrag, "gdk_drop_get_drag")
	gtk(&gdkDropFinish, "gdk_drop_finish")
	gtk(&gdkDropReadAsync, "gdk_drop_read_async")
	gtk(&gdkDropReadFinish, "gdk_drop_read_finish")
	gtk(&gdkContentFormatsGetMimeTypes, "gdk_content_formats_get_mime_types")
	cbValueDropAccept = newCallback(valueDropAcceptCallback)
	cbValueDropEnter = newCallback(valueDropMotionCallback)
	cbValueDropMotion = newCallback(valueDropMotionCallback)
	cbValueDropLeave = newCallback(valueDropLeaveCallback)
	cbValueDrop = newCallback(valueDropCallback)
}
