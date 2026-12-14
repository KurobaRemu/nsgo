package core

import (
	"bytes"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestDragValueReachesPropsAndDispatches(t *testing.T) {
	var ended []DragOperation
	var events []string
	var dropped ValueDropEvent
	var valType *Signal[string]
	var valData *Signal[string]
	var disabled *Signal[bool]
	h := newHost(t, Size{Width: 400, Height: 300}, func(cx *Scope) Node {
		valType = NewSignal(cx, "app.tab")
		valData = NewSignal(cx, "tab-1")
		disabled = NewSignal(cx, false)
		return View{Children: []Node{
			View{
				TestID: "src",
				Desktop: DesktopViewProps{
					DragValue: func() DragValue {
						return DragValue{Type: valType.Get(), Data: []byte(valData.Get())}
					},
					DragValueMove:  true,
					OnDragValueEnd: func(op DragOperation) { ended = append(ended, op) },
				},
			},
			View{
				TestID:   "dst",
				Disabled: disabled.Get,
				Desktop: DesktopViewProps{
					DropValueTypes:   []string{"app.tab"},
					OnValueDragEnter: func(e ValueDropEvent) { events = append(events, "enter:"+e.Type) },
					OnValueDragMove:  func(e ValueDropEvent) { events = append(events, "move:"+e.Type) },
					OnValueDragLeave: func(e ValueDropEvent) { events = append(events, "leave:"+e.Type) },
					OnValueDrop:      func(e ValueDropEvent) { events = append(events, "drop:"+e.Type); dropped = e },
				},
			},
		}}
	})
	h.commit()

	src := h.find("src")
	if src.props.DragValue == nil || src.props.DragValue.Type != "app.tab" || !bytes.Equal(src.props.DragValue.Data, []byte("tab-1")) || !src.props.DragValueMove {
		t.Fatalf("unexpected source props: %+v", src.props.DragValue)
	}
	if !driver.DragsValue(src.props) {
		t.Fatal("expected DragsValue true")
	}

	dst := h.find("dst")
	if !dst.props.AcceptsValueDrop || !slices.Equal(dst.props.DropValueTypeList(), []string{"app.tab"}) {
		t.Fatalf("unexpected target props: accepts=%v types=%v", dst.props.AcceptsValueDrop, dst.props.DropValueTypeList())
	}

	// Reactive DragValue updates replace the snapshot; empty Type clears it.
	first := src.props.DragValue
	valData.Set("tab-2")
	h.commit()
	if src.props.DragValue == first || !bytes.Equal(src.props.DragValue.Data, []byte("tab-2")) {
		t.Fatalf("expected updated DragValue snapshot, got %+v", src.props.DragValue)
	}
	valType.Set("")
	h.commit()
	if src.props.DragValue != nil || driver.DragsValue(src.props) {
		t.Fatalf("expected nil DragValue after clearing Type, got %+v", src.props.DragValue)
	}

	// Dispatch target lifecycle and source end events.
	payload := []byte("tab-2")
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDragEnter, ID: dst.id, Text: "app.tab", Point: Point{X: 10, Y: 5}, Page: Point{X: 30, Y: 15}})
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDragMove, ID: dst.id, Text: "app.tab", Point: Point{X: 12, Y: 6}, Page: Point{X: 32, Y: 16}})
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDrop, ID: dst.id, Text: "app.tab", Data: payload, Point: Point{X: 14, Y: 7}, Page: Point{X: 34, Y: 17}})
	payload[0] = 'X'
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDragLeave, ID: dst.id, Text: "app.tab", Point: Point{X: 14, Y: 7}, Page: Point{X: 34, Y: 17}})
	h.tree.Dispatch(driver.Event{Kind: driver.EventDragValueEnd, ID: src.id, Index: driver.DragOperationMove})
	h.tree.Dispatch(driver.Event{Kind: driver.EventDragValueEnd, ID: src.id, Index: driver.DragOperationNone})

	wantEvents := []string{"enter:app.tab", "move:app.tab", "drop:app.tab", "leave:app.tab"}
	if !slices.Equal(events, wantEvents) {
		t.Fatalf("events = %v, want %v", events, wantEvents)
	}
	if dropped.Type != "app.tab" || !bytes.Equal(dropped.Data, []byte("tab-2")) || dropped.Position != (Point{X: 14, Y: 7}) || dropped.PagePosition != (Point{X: 34, Y: 17}) {
		t.Fatalf("dropped = %+v", dropped)
	}
	if !slices.Equal(ended, []DragOperation{DragMoved, DragCancelled}) {
		t.Fatalf("ended = %v, want [moved cancelled]", ended)
	}

	// Disabled target ignores enter/move/drop but still delivers leave.
	disabled.Set(true)
	h.commit()
	events = nil
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDragEnter, ID: dst.id, Text: "app.tab"})
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDragMove, ID: dst.id, Text: "app.tab"})
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDrop, ID: dst.id, Text: "app.tab", Data: []byte("tab-2")})
	h.tree.Dispatch(driver.Event{Kind: driver.EventValueDragLeave, ID: dst.id, Text: "app.tab"})
	if !slices.Equal(events, []string{"leave:app.tab"}) {
		t.Fatalf("disabled events = %v, want [leave:app.tab]", events)
	}
}
