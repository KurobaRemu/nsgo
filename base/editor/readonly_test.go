package editor_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestEditorReadOnlySinkAndKeyBindings(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		name := "editable"
		if readOnly {
			name = "read-only"
		}
		t.Run(name, func(t *testing.T) {
			var ref editor.Ref
			var changes []string
			app := nsgotest.Start(t, func(*core.Scope) core.Node {
				return editor.Editor{
					Ref:          &ref,
					Label:        "Code",
					DefaultValue: "one two\nthree",
					ReadOnly:     readOnly,
					Search:       func() editor.Search { return editor.Search{Query: "three"} },
					OnChange:     func(text string) { changes = append(changes, text) },
					Style:        core.Style{Width: core.Pt(400), Height: core.Pt(300)},
				}
			})
			sink := app.Find("label:Code")
			if sink.Kind != nsgotest.KindInput {
				t.Fatalf("label:Code is %v, want the hidden input sink", sink.Kind)
			}
			if sink.Input.Readonly != readOnly {
				t.Fatalf("sink Readonly = %v, want %v", sink.Input.Readonly, readOnly)
			}

			ref.SetSelections([]editor.Selection{{Anchor: editor.Position{Line: 0}, Head: editor.Position{Line: 0}}})
			ref.Focus()
			app.Settle()
			if !sink.Focused {
				t.Fatal("the editor's sink did not take focus")
			}

			// Arrow keys move the caret.
			app.Key("right")
			if got := ref.Selections()[0].Head; got != (editor.Position{Line: 0, Column: 1}) {
				t.Fatalf("right moved the caret to %+v, want 0:1", got)
			}
			app.Key("down")
			if got := ref.Selections()[0].Head; got != (editor.Position{Line: 1, Column: 1}) {
				t.Fatalf("down moved the caret to %+v, want 1:1", got)
			}

			// Shift with an arrow key extends the selection.
			ref.SetSelections([]editor.Selection{{Anchor: editor.Position{Line: 0}, Head: editor.Position{Line: 0}}})
			app.Settle()
			app.Key("shift+right")
			app.Key("shift+right")
			app.Key("shift+right")
			if got := ref.SelectedText(); got != "one" {
				t.Fatalf("shift+right selected %q, want %q", got, "one")
			}
			if got := ref.Selections()[0]; got != (editor.Selection{
				Anchor: editor.Position{Line: 0},
				Head:   editor.Position{Line: 0, Column: 3},
			}) {
				t.Fatalf("shift+right left %+v, want 0:0 to 0:3", got)
			}

			// Copy reads the selection through the editor's key binding.
			app.Clipboard = ""
			app.Key("mod+c")
			if got := app.Clipboard; got != "one" {
				t.Fatalf("mod+c copied %q, want %q", got, "one")
			}

			// Select all selects the whole document through the editor's key binding.
			ref.SetSelections([]editor.Selection{{Anchor: editor.Position{Line: 0}, Head: editor.Position{Line: 0}}})
			app.Settle()
			app.Key("mod+a")
			if got := ref.SelectedText(); got != "one two\nthree" {
				t.Fatalf("mod+a selected %q, want %q", got, "one two\nthree")
			}

			// Find selects the next match through the editor's key binding.
			ref.SetSelections([]editor.Selection{{Anchor: editor.Position{Line: 0}, Head: editor.Position{Line: 0}}})
			app.Settle()
			app.Key("f3")
			if got := ref.SelectedText(); got != "three" {
				t.Fatalf("f3 selected %q, want %q", got, "three")
			}
			if got := ref.Selections()[0].Head; got != (editor.Position{Line: 1, Column: 5}) {
				t.Fatalf("f3 moved the caret to %+v, want 1:5", got)
			}

			// Typing and deletion change only the editable editor.
			ref.SetSelections([]editor.Selection{{Anchor: editor.Position{Line: 0, Column: 3}, Head: editor.Position{Line: 0, Column: 3}}})
			app.Settle()
			before := len(changes)
			app.Key("x")
			app.Key("backspace")
			app.Key("delete")
			app.Settle()
			want, wantChanges := "onetwo\nthree", 3
			if readOnly {
				want, wantChanges = "one two\nthree", 0
			}
			if got := ref.Value(); got != want {
				t.Fatalf("after typing and deletion the text is %q, want %q", got, want)
			}
			if got := len(changes) - before; got != wantChanges {
				t.Fatalf("after typing and deletion OnChange ran %d times, want %d", got, wantChanges)
			}
		})
	}
}
