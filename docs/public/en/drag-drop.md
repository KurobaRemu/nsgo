---
title: Drag and drop
description: Drag values between views, and drag files out of the app.
group: Core concepts
order: 29
---

## Within the app

`base/dragdrop` connects a `Source` and a `Target` inside one `Area`:

```go
import "github.com/nsgo-dev/nsgo/base/dragdrop"

dragdrop.Area{Children: []core.Node{
	dragdrop.Source{
		View: core.View{
			Label: "Film", TestID: "poster",
			Style: core.Style{Width: core.Pt(80), Height: core.Pt(80)},
			Children: []core.Node{core.Text{Content: "Poster"}},
		},
		Data: func() any { return filmID },
		Preview: func(any) core.Node { return core.Text{Content: "Film"} },
	},
	dragdrop.Target{
		View: core.View{
			TestID: "playlist",
			Style: core.Style{Width: core.Pt(160), Height: core.Pt(80)},
			Children: []core.Node{core.Text{Content: "Playlist"}},
		},
		Accept: func(value any) bool { _, ok := value.(string); return ok },
		OnDrop: func(e dragdrop.Event) { addToPlaylist(e.Data.(string)) },
	},
}}
```

- `Data` runs when the drag starts. Return a slice to drag several items; return nil to disable dragging.
- `Preview` follows the pointer; without one, the source's label shows.
- `Accept` decides what a target takes, and `OnDrop` handles it. `OnEnter` and `OnLeave` can highlight the target.
- `Activation: dragdrop.AfterLongPress` waits for a long press, so a swipe still scrolls.
- `OnEnd` reports whether the item was dropped.

Dragging is a shortcut: offer a menu item or button for the same action. Test it with `app.DragTo("id:poster", "id:playlist")` ([testing](testing.md)).

Files dropped from other apps arrive through `OnFileDrop`.

## Files out of the app

On desktops, `Desktop.DragFiles` lets a view drag files to Finder, Explorer, mail or any app that takes files:

```go
core.View{
	Label: "Recording", OnPress: func(core.PressEvent) { open(rec) },
	Desktop: core.DesktopViewProps{
		DragFiles:      func() []string { return []string{rec.Path} },
		OnDragFilesEnd: func(op core.DragOperation) { status.Set(op.String()) },
	},
	Children: []core.Node{thumbnail(rec)},
}
```

- The other app copies the files; `DragFilesMove` lets it move them.
- `OnDragFilesEnd` reports `core.DragCopied`, `DragMoved`, `DragLinked` or `DragCancelled`.
- Phones and the web ignore it.

Test it with `app.DragFilesOut("id:recording", core.DragCopied)`.

## Values across windows

On desktop platforms that support native cross-window drags (Linux over X11/Wayland and macOS), `Desktop.DragValue` and `Desktop.OnValueDrop` transfer an application-defined type and byte slice between views in different windows:

```go
// Source view in window 1
core.View{
	TestID: "tab-1",
	Desktop: core.DesktopViewProps{
		DragValue: func() core.DragValue {
			return core.DragValue{Type: "myapp.tab", Data: []byte(tab.ID)}
		},
		DragValueMove: true,
		OnDragValueEnd: func(op core.DragOperation) {
			if op == core.DragCancelled {
				tearOffWindow(tab)
			}
		},
	},
	Children: []core.Node{core.Text{Content: tab.Title}},
}

// Target view in window 2
core.View{
	TestID: "tabbar",
	Desktop: core.DesktopViewProps{
		DropValueTypes:   []string{"myapp.tab"},
		OnValueDragEnter: func(e core.ValueDropEvent) { showSlot(e.Position) },
		OnValueDragMove:  func(e core.ValueDropEvent) { showSlot(e.Position) },
		OnValueDragLeave: func(core.ValueDropEvent) { clearSlot() },
		OnValueDrop:      func(e core.ValueDropEvent) { moveTabHere(string(e.Data), e.Position) },
	},
}
```

- Return a zero `core.DragValue{}` (empty `Type`) or set `Disabled` to turn dragging off.
- `DropValueTypes` filters which types a target accepts; leave it empty to accept any type.
- `OnValueDragEnter`, `OnValueDragMove` and `OnValueDragLeave` report `Type`, `Position` and `PagePosition`; `OnValueDrop` also carries `Data`.
- `OnDragValueEnd` reports `core.DragMoved` (when `DragValueMove` is set), `core.DragCopied`, or `core.DragCancelled` when cancelled or dropped where nothing accepted it.
- Test cross-window drags headlessly with `app.StartValueDrag("id:tab-1")` (`MoveTo`, `MoveToPoint`, `Leave`, `DropOn`, `DropAt`, `Cancel`), `app.DragValueTo("id:tab-1", win2, "id:tabbar")`, `app.DropValue` or `app.DragValueOut`.
