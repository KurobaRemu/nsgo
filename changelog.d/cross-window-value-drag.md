### Added

- Support cross-window desktop value drag and drop (`Desktop.DragValue`, `DropValueTypes`, `OnValueDragEnter`/`Move`/`Leave`/`Drop`, `OnDragValueEnd`) via GTK4 `GtkDragSource` and `GtkDropTargetAsync` on Linux (X11 and Wayland) and AppKit `NSDraggingSession` on macOS, with headless `nsgotest` helpers `StartValueDrag`, `DragValueTo`, `DropValue` and `DragValueOut` (#4554 by @oneo-me).
