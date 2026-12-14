package driver

import (
	"bytes"
	"testing"
)

func TestDragValueHelpers(t *testing.T) {
	val := DragValue{Type: "myapp.tab", Data: []byte("tab-42")}
	if DragsValue(nil) || DragsValue(&ViewProps{}) {
		t.Fatal("empty props should not drag a value")
	}
	p := &ViewProps{DragValue: &val}
	if !DragsValue(p) {
		t.Fatal("expected DragsValue true")
	}
	p.Disabled = true
	if DragsValue(p) {
		t.Fatal("disabled view should not drag a value")
	}
	p.Disabled = false
	p.DragValue = &DragValue{Data: []byte("no-type")}
	if DragsValue(p) {
		t.Fatal("empty Type should not drag a value")
	}

	types := []string{"myapp.tab", "myapp.pane"}
	target := &ViewProps{AcceptsValueDrop: true, DropValueTypes: &types}
	if !AcceptsValueDrop(target, "myapp.tab") || !AcceptsValueDrop(target, "myapp.pane") {
		t.Fatal("expected listed types accepted")
	}
	if AcceptsValueDrop(target, "other") || AcceptsValueDrop(target, "") {
		t.Fatal("unexpected type accepted")
	}
	target.Disabled = true
	if AcceptsValueDrop(target, "myapp.tab") {
		t.Fatal("disabled target should not accept drop")
	}
	if !MatchesValueDropType(target, "myapp.tab") || MatchesValueDropType(target, "other") {
		t.Fatal("MatchesValueDropType mismatch")
	}

	anyTarget := &ViewProps{AcceptsValueDrop: true}
	if !AcceptsValueDrop(anyTarget, "anything") || AcceptsValueDrop(anyTarget, "") {
		t.Fatal("wildcard target mismatch")
	}
}

func TestDragValueMIMEEncoding(t *testing.T) {
	if got := EncodeDragValueMIME(""); got != "" {
		t.Fatalf("empty type encoded as %q", got)
	}
	for _, want := range []string{"tab", "myapp.tab", "application/x-myterm-tab", "utf8/标签"} {
		mime := EncodeDragValueMIME(want)
		got, ok := DecodeDragValueMIME(mime)
		if !ok || got != want {
			t.Fatalf("roundtrip %q -> %q -> (%q, %v)", want, mime, got, ok)
		}
	}
	for _, bad := range []string{"", "text/plain", "text/uri-list", DragValueMIMEPrefix, DragValueMIMEPrefix + "zz"} {
		if _, ok := DecodeDragValueMIME(bad); ok {
			t.Fatalf("expected %q to fail decoding", bad)
		}
	}
}

func TestDragValuePayloadEncoding(t *testing.T) {
	if got := EncodeDragValuePayload(DragValue{}); got != nil {
		t.Fatalf("empty payload encoded as %x", got)
	}
	for _, tc := range []DragValue{
		{Type: "myapp.tab", Data: []byte{0, 1, 2, 255}},
		{Type: "myapp.empty", Data: nil},
	} {
		raw := EncodeDragValuePayload(tc)
		got, ok := DecodeDragValuePayload(raw)
		if !ok || !got.Equal(tc) {
			t.Fatalf("roundtrip %+v -> (%+v, %v)", tc, got, ok)
		}
		if len(raw) > 4+len(tc.Type) {
			raw[len(raw)-1] ^= 0xff
			if !bytes.Equal(got.Data, tc.Data) {
				t.Fatal("decoded payload aliased input slice")
			}
		}
	}
	for _, bad := range [][]byte{nil, {0, 0}, {0, 0, 0, 0}, {0, 0, 0, 5, 'a', 'b'}} {
		if _, ok := DecodeDragValuePayload(bad); ok {
			t.Fatalf("expected %x to fail decoding", bad)
		}
	}
}

func TestValueDragEventMetadata(t *testing.T) {
	if !(Event{Kind: EventValueDragMove}).Mergeable() {
		t.Fatal("EventValueDragMove should be mergeable")
	}
	for _, k := range []EventKind{EventValueDragEnter, EventValueDragLeave, EventValueDrop, EventDragValueEnd} {
		if (Event{Kind: k}).Mergeable() {
			t.Fatalf("%s should not be mergeable", k)
		}
	}
	for k, want := range map[EventKind]string{
		EventValueDragEnter: "EventValueDragEnter",
		EventValueDragMove:  "EventValueDragMove",
		EventValueDragLeave: "EventValueDragLeave",
		EventValueDrop:      "EventValueDrop",
		EventDragValueEnd:   "EventDragValueEnd",
	} {
		if got := k.String(); got != want {
			t.Fatalf("%d.String() = %q, want %q", k, got, want)
		}
	}
}
