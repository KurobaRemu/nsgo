//go:build darwin && !ios

package macos

import (
	"bytes"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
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
