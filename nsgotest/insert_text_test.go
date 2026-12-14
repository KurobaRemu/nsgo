package nsgotest

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

type insertTextEvents struct {
	changes      []string
	pastes       []core.PasteEvent
	keys         []string
	compositions []core.Composition
	selections   []core.TextRange
}

func (e *insertTextEvents) reset() {
	e.changes = nil
	e.pastes = nil
	e.keys = nil
	e.compositions = nil
	e.selections = nil
}

func (e *insertTextEvents) observe(in *core.Input) {
	in.OnChange = func(s string) { e.changes = append(e.changes, s) }
	in.OnPaste = func(p core.PasteEvent) { e.pastes = append(e.pastes, p) }
	in.OnKeyPress = func(k string) { e.keys = append(e.keys, k) }
	in.OnCompositionChange = func(c core.Composition) { e.compositions = append(e.compositions, c) }
	in.OnSelectionChange = func(r core.TextRange) { e.selections = append(e.selections, r) }
}

func TestInsertTextAfterRejectedPaste(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	var ref core.Ref
	var events insertTextEvents
	field := core.Input{
		Ref:           &ref,
		TestID:        "field",
		DefaultValue:  "Hello world",
		PasteBehavior: core.PasteReport,
	}
	events.observe(&field)
	app := Start(t, func(*core.Scope) core.Node { return field })

	app.Focus("id:field")
	app.Select("id:field", 6, 11)
	app.Paste("id:field", core.PasteEvent{HTML: "<b>  Ada  </b>", Text: "  Ada  "})
	if got := app.Find("id:field"); got.Text != "Hello world" || got.Selection != (driver.TextRange{Start: 6, End: 11}) {
		t.Fatalf("report-only paste left text %q and selection %+v, want Hello world and 6..11", got.Text, got.Selection)
	}
	if len(events.pastes) != 1 || events.pastes[0].Text != "  Ada  " {
		t.Fatalf("pastes = %+v, want the padded text once", events.pastes)
	}
	if len(events.changes) != 0 || len(events.keys) != 0 || len(events.compositions) != 0 {
		t.Fatalf("rejected paste emitted changes %q, keys %q, compositions %+v", events.changes, events.keys, events.compositions)
	}

	events.reset()
	app.Post(func() { ref.InsertText("Ada") })
	app.Settle()
	got := app.Find("id:field")
	if got.Text != "Hello Ada" || got.Selection != (driver.TextRange{Start: 9, End: 9}) {
		t.Fatalf("InsertText left text %q and selection %+v, want Hello Ada and caret 9", got.Text, got.Selection)
	}
	if !slices.Equal(events.changes, []string{"Hello Ada"}) {
		t.Fatalf("changes = %q, want one change to Hello Ada", events.changes)
	}
	if len(events.pastes) != 0 || len(events.keys) != 0 || len(events.compositions) != 0 {
		t.Fatalf("InsertText emitted pastes %+v, keys %q, compositions %+v", events.pastes, events.keys, events.compositions)
	}
}

func TestInsertTextAtCollapsedCaret(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	var ref core.Ref
	var changes []string
	app := Start(t, func(*core.Scope) core.Node {
		return core.Input{Ref: &ref, TestID: "field", DefaultValue: "a😀b😁c",
			OnChange: func(s string) { changes = append(changes, s) }}
	})
	app.Focus("id:field")
	app.Select("id:field", 4, 4)
	changes = nil
	app.Post(func() { ref.InsertText("X😎Y") })
	app.Settle()
	const want = "a😀bX😎Y😁c"
	got := app.Find("id:field")
	if got.Text != want || got.Selection != (driver.TextRange{Start: 8, End: 8}) {
		t.Fatalf("InsertText left text %q and selection %+v, want %q and caret 8", got.Text, got.Selection, want)
	}
	if !slices.Equal(changes, []string{want}) {
		t.Fatalf("changes = %q, want one change to %q", changes, want)
	}
}

func TestInsertTextEmptyDeletesSelectionAndIgnoresCollapsedCaret(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	var ref core.Ref
	var changes []string
	app := Start(t, func(*core.Scope) core.Node {
		return core.Input{Ref: &ref, TestID: "field", DefaultValue: "Hello world",
			OnChange: func(s string) { changes = append(changes, s) }}
	})
	app.Focus("id:field")
	app.Select("id:field", 6, 11)
	changes = nil
	app.Post(func() { ref.InsertText("") })
	app.Settle()
	got := app.Find("id:field")
	if got.Text != "Hello " || got.Selection != (driver.TextRange{Start: 6, End: 6}) || !slices.Equal(changes, []string{"Hello "}) {
		t.Fatalf("empty insert over selection left text %q, selection %+v, changes %q", got.Text, got.Selection, changes)
	}
	changes = nil
	app.Post(func() { ref.InsertText("") })
	app.Settle()
	got = app.Find("id:field")
	if got.Text != "Hello " || got.Selection != (driver.TextRange{Start: 6, End: 6}) || len(changes) != 0 {
		t.Fatalf("empty insert at collapsed caret left text %q, selection %+v, changes %q", got.Text, got.Selection, changes)
	}
}

func TestInsertTextNoOpWhenBlockedOrUnfocused(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	for _, tc := range []struct {
		name      string
		configure func(*core.Input)
		setup     func(*testing.T, *App, *core.Ref)
	}{
		{
			name:      "readonly",
			configure: func(in *core.Input) { in.Readonly = true },
			setup: func(t *testing.T, app *App, ref *core.Ref) {
				app.Post(func() { ref.Focus(); ref.SetSelection(0, 2) })
				app.Settle()
				if !app.Find("id:field").Focused {
					t.Fatal("readonly field did not take focus")
				}
			},
		},
		{
			name:      "disabled",
			configure: func(in *core.Input) { in.Disabled = func() bool { return true } },
			setup: func(t *testing.T, app *App, _ *core.Ref) {
				view := app.Find("id:field")
				view.Focused = true
				view.Selection = driver.TextRange{Start: 0, End: 2}
			},
		},
		{
			name: "composing",
			setup: func(t *testing.T, app *App, ref *core.Ref) {
				app.Post(func() { ref.Focus(); ref.SetSelection(0, 2) })
				app.Settle()
				app.Compose("id:field", "ni")
				if app.Find("id:field").Composing != "ni" {
					t.Fatal("field did not start composing")
				}
			},
		},
		{
			name: "unfocused",
			setup: func(t *testing.T, app *App, ref *core.Ref) {
				app.Post(func() { ref.SetSelection(0, 2) })
				app.Settle()
				if app.Find("id:field").Focused {
					t.Fatal("field unexpectedly took focus")
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ref core.Ref
			var events insertTextEvents
			field := core.Input{Ref: &ref, TestID: "field", DefaultValue: "abc"}
			if tc.configure != nil {
				tc.configure(&field)
			}
			events.observe(&field)
			app := Start(t, func(*core.Scope) core.Node { return field })
			tc.setup(t, app, &ref)
			if got := app.Find("id:field").Selection; got != (driver.TextRange{Start: 0, End: 2}) {
				t.Fatalf("setup selection = %+v, want 0..2", got)
			}
			events.reset()
			app.Post(func() { ref.InsertText("X") })
			app.Settle()
			got := app.Find("id:field")
			if got.Text != "abc" || got.Selection != (driver.TextRange{Start: 0, End: 2}) {
				t.Fatalf("InsertText left text %q and selection %+v, want abc and 0..2", got.Text, got.Selection)
			}
			if len(events.changes) != 0 || len(events.pastes) != 0 || len(events.keys) != 0 || len(events.compositions) != 0 || len(events.selections) != 0 {
				t.Fatalf("blocked InsertText emitted changes %q, pastes %+v, keys %q, compositions %+v, selections %+v",
					events.changes, events.pastes, events.keys, events.compositions, events.selections)
			}
		})
	}
}

func TestInsertTextLineBreaks(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	for _, tc := range []struct {
		name      string
		multiline bool
		insert    string
		want      string
		caret     int
	}{
		{"single line", false, "x\ny\r\nz\rw", "ax y z wb", 8},
		{"multiline", true, "x\ny", "ax\nyb", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ref core.Ref
			var changes []string
			app := Start(t, func(*core.Scope) core.Node {
				return core.Input{Ref: &ref, TestID: "field", DefaultValue: "ab", Multiline: tc.multiline,
					OnChange: func(s string) { changes = append(changes, s) }}
			})
			app.Focus("id:field")
			app.Select("id:field", 1, 1)
			changes = nil
			app.Post(func() { ref.InsertText(tc.insert) })
			app.Settle()
			got := app.Find("id:field")
			if got.Text != tc.want || got.Selection != (driver.TextRange{Start: tc.caret, End: tc.caret}) {
				t.Fatalf("InsertText(%q) left text %q and selection %+v, want %q and caret %d", tc.insert, got.Text, got.Selection, tc.want, tc.caret)
			}
			if !slices.Equal(changes, []string{tc.want}) {
				t.Fatalf("changes = %q, want one change to %q", changes, tc.want)
			}
		})
	}
}

func TestInsertTextMaxLength(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	for _, tc := range []struct {
		name      string
		initial   string
		start     int
		end       int
		insert    string
		maxLength int
		want      string
		caret     int
		changes   []string
	}{
		{"truncates without splitting a surrogate pair", "", 0, 0, "a😀bc", 4, "a😀b", 4, []string{"a😀b"}},
		{"drops a surrogate pair that does not fit", "", 0, 0, "a😀b", 2, "a", 1, []string{"a"}},
		{"accepts an exact surrogate pair", "", 0, 0, "😀", 2, "😀", 2, []string{"😀"}},
		{"refuses a surrogate pair over the limit", "", 0, 0, "😀", 1, "", 0, nil},
		{"replacement frees room", "abcd", 1, 3, "WXYZ", 4, "aWXd", 3, []string{"aWXd"}},
		{"refuses insert into a full field at the caret", "abc", 1, 1, "x", 3, "abc", 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ref core.Ref
			var changes []string
			app := Start(t, func(*core.Scope) core.Node {
				return core.Input{Ref: &ref, TestID: "field", DefaultValue: tc.initial, MaxLength: tc.maxLength,
					OnChange: func(s string) { changes = append(changes, s) }}
			})
			app.Focus("id:field")
			app.Select("id:field", tc.start, tc.end)
			changes = nil
			app.Post(func() { ref.InsertText(tc.insert) })
			app.Settle()
			got := app.Find("id:field")
			if got.Text != tc.want || got.Selection != (driver.TextRange{Start: tc.caret, End: tc.caret}) {
				t.Fatalf("InsertText(%q) with MaxLength %d left text %q and selection %+v, want %q and caret %d",
					tc.insert, tc.maxLength, got.Text, got.Selection, tc.want, tc.caret)
			}
			if !slices.Equal(changes, tc.changes) {
				t.Fatalf("changes = %q, want %q", changes, tc.changes)
			}
		})
	}
}

func TestInsertTextControlledAcceptAndReject(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	t.Run("accept", func(t *testing.T) {
		var ref core.Ref
		var value *core.Signal[string]
		var changes []string
		app := Start(t, func(cx *core.Scope) core.Node {
			value = core.NewSignal(cx, "Hello world")
			return core.Input{Ref: &ref, TestID: "field", Value: value.Get, OnChange: func(s string) {
				changes = append(changes, s)
				value.Set(s)
			}}
		})
		app.Focus("id:field")
		app.Select("id:field", 6, 11)
		changes = nil
		app.Post(func() { ref.InsertText("Ada") })
		app.Settle()
		app.Post(func() {})
		app.Settle()
		got := app.Find("id:field")
		if got.Text != "Hello Ada" || got.Selection != (driver.TextRange{Start: 9, End: 9}) {
			t.Fatalf("controlled accept left text %q and selection %+v, want Hello Ada and caret 9", got.Text, got.Selection)
		}
		if value.Get() != "Hello Ada" || !slices.Equal(changes, []string{"Hello Ada"}) {
			t.Fatalf("controlled accept value = %q, changes = %q", value.Get(), changes)
		}
	})

	t.Run("reject", func(t *testing.T) {
		var ref core.Ref
		var value *core.Signal[string]
		var changes []string
		reject := true
		app := Start(t, func(cx *core.Scope) core.Node {
			value = core.NewSignal(cx, "Hello world")
			return core.Input{Ref: &ref, TestID: "field", Value: value.Get, OnChange: func(s string) {
				changes = append(changes, s)
				if !reject {
					value.Set(s)
				}
			}}
		})
		app.Focus("id:field")
		app.Select("id:field", 6, 11)
		changes = nil
		app.Post(func() { ref.InsertText("Ada") })
		app.Settle()
		got := app.Find("id:field")
		if got.Text != "Hello world" || value.Get() != "Hello world" {
			t.Fatalf("controlled reject left text %q and value %q, want Hello world", got.Text, value.Get())
		}
		if !slices.Equal(changes, []string{"Hello Ada"}) {
			t.Fatalf("changes = %q, want one rejected edit without a feedback loop", changes)
		}
		app.Post(func() {})
		app.Settle()
		if got := app.Find("id:field"); got.Text != "Hello world" || value.Get() != "Hello world" || !slices.Equal(changes, []string{"Hello Ada"}) {
			t.Fatalf("reject did not settle: text %q, value %q, changes %q", got.Text, value.Get(), changes)
		}

		reject = false
		app.Select("id:field", 6, 11)
		changes = nil
		app.Post(func() { ref.InsertText("Ada") })
		app.Settle()
		got = app.Find("id:field")
		if got.Text != "Hello Ada" || got.Selection != (driver.TextRange{Start: 9, End: 9}) || value.Get() != "Hello Ada" || !slices.Equal(changes, []string{"Hello Ada"}) {
			t.Fatalf("following accepted edit left text %q, selection %+v, value %q, changes %q",
				got.Text, got.Selection, value.Get(), changes)
		}
	})
}
