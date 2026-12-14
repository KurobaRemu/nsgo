package nsgotest_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCrossWindowValueDragLifecycle(t *testing.T) {
	var log []string
	var dropped core.ValueDropEvent
	var ended []core.DragOperation

	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		desktop.OpenWindow(cx, desktop.WindowOptions{Title: "Secondary", Width: 300, Height: 200}, func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Width: core.Pt(300), Height: core.Pt(200), Padding: core.All(10)},
				Children: []core.Node{
					core.View{
						TestID: "tabbar",
						Style:  core.Style{Width: core.Pt(200), Height: core.Pt(40)},
						Desktop: core.DesktopViewProps{
							DropValueTypes: []string{"term.tab"},
							OnValueDragEnter: func(e core.ValueDropEvent) {
								log = append(log, "enter:"+e.Type)
							},
							OnValueDragMove: func(e core.ValueDropEvent) {
								log = append(log, "move:"+e.Type)
							},
							OnValueDragLeave: func(e core.ValueDropEvent) {
								log = append(log, "leave:"+e.Type)
							},
							OnValueDrop: func(e core.ValueDropEvent) {
								log = append(log, "drop:"+e.Type)
								dropped = e
							},
						},
					},
					core.View{
						TestID: "wrong-type",
						Style:  core.Style{Width: core.Pt(200), Height: core.Pt(40)},
						Desktop: core.DesktopViewProps{
							DropValueTypes: []string{"term.pane"},
							OnValueDrop: func(core.ValueDropEvent) {
								t.Error("incompatible target should not receive drop")
							},
						},
					},
				},
			}
		})
		cx.SetMainView(func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Width: core.Pt(300), Height: core.Pt(200)},
				Children: []core.Node{
					core.View{
						TestID: "tab-source",
						Style:  core.Style{Width: core.Pt(100), Height: core.Pt(40)},
						Desktop: core.DesktopViewProps{
							DragValue:     func() core.DragValue { return core.DragValue{Type: "term.tab", Data: []byte("tab-7")} },
							DragValueMove: true,
							OnDragValueEnd: func(op core.DragOperation) {
								ended = append(ended, op)
							},
						},
						Children: []core.Node{core.Text{TestID: "tab-label", Content: "Tab 7"}},
					},
				},
			}
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}), nsgotest.Size(300, 200))

	win2 := app.Surface("title:Secondary")

	// Multi-step drag across windows: enter -> move -> leave -> enter -> drop -> leave + source DragMoved.
	drag := app.StartValueDrag("id:tab-label")
	if got := drag.Value(); got.Type != "term.tab" || !bytes.Equal(got.Data, []byte("tab-7")) {
		t.Fatalf("drag value = %+v", got)
	}
	drag.MoveToPoint(win2, "id:tabbar", core.Point{X: 25, Y: 15})
	drag.MoveToPoint(win2, "id:tabbar", core.Point{X: 80, Y: 15})
	drag.MoveTo(win2, "id:wrong-type") // incompatible target leaves tabbar
	op := drag.DropAt(win2, "id:tabbar", core.Point{X: 120, Y: 20})

	if op != core.DragMoved {
		t.Fatalf("DropAt op = %v, want moved", op)
	}
	wantLog := []string{"enter:term.tab", "move:term.tab", "leave:term.tab", "enter:term.tab", "drop:term.tab", "leave:term.tab"}
	if !slices.Equal(log, wantLog) {
		t.Fatalf("log = %v, want %v", log, wantLog)
	}
	if dropped.Type != "term.tab" || !bytes.Equal(dropped.Data, []byte("tab-7")) {
		t.Fatalf("dropped = %+v", dropped)
	}
	if dropped.Position != (core.Point{X: 120, Y: 20}) || dropped.PagePosition != (core.Point{X: 130, Y: 30}) {
		t.Fatalf("dropped coords: local=%v page=%v", dropped.Position, dropped.PagePosition)
	}

	// Cancel path: enter win2, then cancel -> win2 receives leave and win1 receives DragCancelled.
	log = nil
	drag2 := app.StartValueDrag("id:tab-source")
	drag2.MoveTo(win2, "id:tabbar")
	drag2.Cancel()
	if !slices.Equal(log, []string{"enter:term.tab", "leave:term.tab"}) {
		t.Fatalf("cancel log = %v", log)
	}

	// Dropping on incompatible target reports DragCancelled.
	op2 := app.DragValueTo("id:tab-source", win2, "id:wrong-type")
	if op2 != core.DragCancelled {
		t.Fatalf("wrong-type drop op = %v, want cancelled", op2)
	}
	if !slices.Equal(ended, []core.DragOperation{core.DragMoved, core.DragCancelled, core.DragCancelled}) {
		t.Fatalf("ended = %v", ended)
	}
}

func TestValueDragAncestorFallbackDisabledAndModal(t *testing.T) {
	var parentDrops int
	var ended []core.DragOperation
	var openModal *core.Signal[bool]
	var disabledTarget *core.Signal[bool]

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		openModal = core.NewSignal(cx, false)
		disabledTarget = core.NewSignal(cx, false)
		return core.View{
			Style: core.Style{Width: core.Pt(300), Height: core.Pt(200)},
			Children: []core.Node{
				core.View{
					TestID: "src",
					Style:  core.Style{Width: core.Pt(60), Height: core.Pt(30)},
					Desktop: core.DesktopViewProps{
						DragValue:      func() core.DragValue { return core.DragValue{Type: "app.item", Data: []byte("x")} },
						OnDragValueEnd: func(op core.DragOperation) { ended = append(ended, op) },
					},
				},
				core.View{
					TestID:   "parent-target",
					Disabled: disabledTarget.Get,
					Style:    core.Style{Width: core.Pt(200), Height: core.Pt(80)},
					Desktop: core.DesktopViewProps{
						DropValueTypes: []string{"app.item"},
						OnValueDrop:    func(core.ValueDropEvent) { parentDrops++ },
					},
					Children: []core.Node{
						core.View{
							TestID: "inner-other-type",
							Style:  core.Style{Width: core.Pt(100), Height: core.Pt(40)},
							Desktop: core.DesktopViewProps{
								DropValueTypes: []string{"app.other"},
								OnValueDrop:    func(core.ValueDropEvent) { t.Error("inner other type took drop") },
							},
						},
					},
				},
				core.Show{When: openModal.Get, Then: func(*core.Scope) core.Node {
					return core.Modal{
						Children: []core.Node{core.View{TestID: "modal-body", Style: core.Style{Width: core.Pt(100), Height: core.Pt(50)}}},
					}
				}},
			},
		}
	})

	// Inner target with non-matching type bubbles to parent target accepting app.item.
	if op := app.DragValueTo("id:src", nil, "id:inner-other-type"); op != core.DragCopied || parentDrops != 1 {
		t.Fatalf("ancestor fallback: op=%v parentDrops=%d", op, parentDrops)
	}

	// Disabled target rejects drops.
	disabledTarget.Set(true)
	app.Settle()
	if op := app.DragValueTo("id:src", nil, "id:inner-other-type"); op != core.DragCancelled || parentDrops != 1 {
		t.Fatalf("disabled target: op=%v parentDrops=%d", op, parentDrops)
	}

	// Direct DropValue and DragValueOut helpers.
	disabledTarget.Set(false)
	app.Settle()
	app.DropValue("id:inner-other-type", core.DragValue{Type: "app.item", Data: []byte("direct")})
	if parentDrops != 2 {
		t.Fatalf("DropValue parentDrops=%d, want 2", parentDrops)
	}
	got := app.DragValueOut("id:src", core.DragCopied)
	if got.Type != "app.item" || !bytes.Equal(got.Data, []byte("x")) {
		t.Fatalf("DragValueOut = %+v", got)
	}

	// Open modal blocks targets outside the modal.
	openModal.Set(true)
	app.Settle()
	if op := app.DragValueTo("id:src", nil, "id:parent-target"); op != core.DragCancelled || parentDrops != 2 {
		t.Fatalf("modal-blocked drop: op=%v parentDrops=%d", op, parentDrops)
	}
	if len(ended) != 4 {
		t.Fatalf("ended = %v", ended)
	}
}
