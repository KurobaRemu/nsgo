//go:build darwin && !ios

package macos

import (
	"bytes"
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/engine"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

func TestValueDragMaskFollowsDragValueMove(t *testing.T) {
	const id = objc.ID(0x7f00_0000_4554)
	v := &view{native: id, draggingValue: true}
	views[id] = v
	defer delete(views, id)

	if got := fileDragMask(id, 0, 0, 0); got != nsDragOperationCopy {
		t.Errorf("mask %b without DragValueMove, want copy only", got)
	}
	v.props = &driver.ViewProps{DragValueMove: true}
	if got := fileDragMask(id, 0, 0, 0); got != nsDragOperationCopy|nsDragOperationMove|nsDragOperationGeneric {
		t.Errorf("mask %b with DragValueMove", got)
	}
}

func TestValueDropOperationPrefersMoveWhenOffered(t *testing.T) {
	if got := valueDropOperation(nsDragOperationCopy); got != nsDragOperationCopy {
		t.Errorf("copy only -> %b", got)
	}
	if got := valueDropOperation(nsDragOperationCopy | nsDragOperationMove); got != nsDragOperationMove {
		t.Errorf("copy|move -> %b, want move", got)
	}
	if got := valueDropOperation(0); got != 0 {
		t.Errorf("none -> %b, want 0", got)
	}
}

func TestValueDragPasteboardRoundTrip(t *testing.T) {
	want := driver.DragValue{Type: "term.tab", Data: []byte("tab-42")}
	raw := driver.EncodeDragValuePayload(want)
	onMain(func() {
		loadAppKit()
		pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
		defer pool.Send(sel("drain"))

		pb := objc.ID(apple.Class("NSPasteboard")).Send(sel("pasteboardWithUniqueName"))
		if pb == 0 {
			t.Fatal("could not open a unique pasteboard")
		}
		defer pb.Send(sel("releaseGlobally"))

		pbType := apple.NSString(driver.DragValuePasteboardType)
		pbItem := objc.ID(apple.Class("NSPasteboardItem")).Send(selAlloc).Send(selInit)
		if !objc.Send[bool](pbItem, sel("setData:forType:"), apple.NSData(raw), pbType) {
			pbItem.Send(selRelease)
			t.Fatal("NSPasteboardItem setData:forType: failed")
		}
		pb.Send(sel("clearContents"))
		objs := objc.ID(apple.Class("NSArray")).Send(sel("arrayWithObject:"), pbItem)
		okWrite := objc.Send[bool](pb, sel("writeObjects:"), objs)
		pbItem.Send(selRelease)
		if !okWrite {
			t.Fatal("NSPasteboard writeObjects: failed")
		}

		gotRaw := apple.Bytes(pb.Send(sel("dataForType:"), pbType))
		got, ok := driver.DecodeDragValuePayload(gotRaw)
		if !ok || got.Type != want.Type || !bytes.Equal(got.Data, want.Data) {
			t.Fatalf("pasteboard roundtrip = (%+v, %v), want %+v", got, ok, want)
		}
	})
}

func TestValueDragDispatchesWithoutEventMask(t *testing.T) {
	var mu sync.Mutex
	var got []driver.Event
	eng := engine.Start(actionEngine{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, e driver.Event) {
			mu.Lock()
			got = append(got, e)
			mu.Unlock()
		},
	})
	s := &surface{
		engine:    eng,
		dragValue: &driver.DragValue{Type: "term.tab", Data: []byte("tab-1")},
	}
	v1 := &view{id: 10, surface: s}
	v2 := &view{id: 20, surface: s}

	// Views accepting value drops have events == 0 (EventValueDrag* are outside EventMask).
	s.setValueDragTarget(v1, "term.tab", driver.Point{X: 4, Y: 5}, driver.Point{X: 14, Y: 15})
	s.setValueDragTarget(v1, "term.tab", driver.Point{X: 6, Y: 7}, driver.Point{X: 16, Y: 17})
	s.setValueDragTarget(v2, "term.tab", driver.Point{X: 8, Y: 9}, driver.Point{X: 28, Y: 29})
	v2.dispatchValueDrag(driver.Event{
		Kind:  driver.EventValueDrop,
		Text:  "term.tab",
		Data:  []byte("tab-1"),
		Point: driver.Point{X: 8, Y: 9},
		Page:  driver.Point{X: 28, Y: 29},
	})
	s.setValueDragTarget(nil, "", driver.Point{}, driver.Point{})
	eng.Close()

	mu.Lock()
	defer mu.Unlock()
	wantKinds := []driver.EventKind{
		driver.EventValueDragEnter,
		driver.EventValueDragMove,
		driver.EventValueDragLeave,
		driver.EventValueDragEnter,
		driver.EventValueDrop,
		driver.EventValueDragLeave,
	}
	wantIDs := []driver.NodeID{10, 10, 10, 20, 20, 20}
	if len(got) != len(wantKinds) {
		t.Fatalf("got %d events %+v, want %d", len(got), got, len(wantKinds))
	}
	for i := range wantKinds {
		if got[i].Kind != wantKinds[i] || got[i].ID != wantIDs[i] || got[i].Text != "term.tab" {
			t.Fatalf("event[%d] = %+v, want kind=%v id=%d type=term.tab", i, got[i], wantKinds[i], wantIDs[i])
		}
	}
	if data, ok := got[4].Data.([]byte); !ok || !bytes.Equal(data, []byte("tab-1")) {
		t.Fatalf("drop Data = %#v, want []byte(\"tab-1\")", got[4].Data)
	}
	if got[2].Point != (driver.Point{X: 6, Y: 7}) || got[2].Page != (driver.Point{X: 16, Y: 17}) {
		t.Fatalf("v1 leave coords = (%v, %v), want last move coords", got[2].Point, got[2].Page)
	}
}

func TestDragValueTakesPointerAndBlocksSelection(t *testing.T) {
	val := driver.DragValue{Type: "term.tab", Data: []byte("tab-1")}
	area := &view{area: true}
	tab := &view{up: area, props: &driver.ViewProps{DragValue: &val}}
	label := &view{up: tab, kind: driver.KindText, selectable: driver.SelectableOn}

	if !tab.takesPointer() {
		t.Fatal("DragValue view should take pointer inside WindowDrag regions")
	}
	if label.selects() {
		t.Fatal("selectable text inside DragValue view should not select on drag")
	}

	tab.props = &driver.ViewProps{DragValue: &val, Disabled: true}
	if tab.takesPointer() {
		t.Fatal("disabled DragValue view should not take pointer")
	}
	if !label.selects() {
		t.Fatal("disabled DragValue ancestor should not block text selection")
	}
}
