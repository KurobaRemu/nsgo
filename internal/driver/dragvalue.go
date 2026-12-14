package driver

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"strings"
)

// DragValue is an application-defined payload dragged between views across
// desktop windows (core.DesktopViewProps.DragValue). Type identifies the
// payload kind (for example "myapp.tab" or "application/x-myapp-tab"); an
// empty Type disables dragging. Data carries the payload bytes.
type DragValue struct {
	Type string
	Data []byte
}

// Equal reports whether v and other carry the same Type and Data bytes.
func (v DragValue) Equal(other DragValue) bool {
	return v.Type == other.Type && bytes.Equal(v.Data, other.Data)
}

// DropValueTypeList returns the DragValue.Type names the view accepts, or nil
// when any type is accepted (or the view does not accept value drops).
func (p *ViewProps) DropValueTypeList() []string {
	if p == nil || p.DropValueTypes == nil {
		return nil
	}
	return *p.DropValueTypes
}

// DragsValue reports whether a drag on a view with props p starts a desktop
// value drag now: it offers a payload with a non-empty Type and is enabled.
func DragsValue(p *ViewProps) bool {
	return p != nil && p.DragValue != nil && p.DragValue.Type != "" && !p.Disabled
}

// AcceptsValueDrop reports whether a view with props p accepts a desktop value
// drag of valueType: it listens for value drops, is enabled, and either accepts
// any type (empty DropValueTypes) or lists valueType.
func AcceptsValueDrop(p *ViewProps, valueType string) bool {
	if p == nil || !p.AcceptsValueDrop || p.Disabled || valueType == "" {
		return false
	}
	types := p.DropValueTypeList()
	if len(types) == 0 {
		return true
	}
	return slices.Contains(types, valueType)
}

// MatchesValueDropType reports whether a view with props p would accept
// valueType regardless of its Disabled state. Backends use it during hit
// testing so a disabled drop target blocks an ancestor only when the disabled
// target itself matches the dragged type.
func MatchesValueDropType(p *ViewProps, valueType string) bool {
	if p == nil || !p.AcceptsValueDrop || valueType == "" {
		return false
	}
	types := p.DropValueTypeList()
	if len(types) == 0 {
		return true
	}
	return slices.Contains(types, valueType)
}

// DragValueMIMEPrefix namespaces application-defined DragValue MIME types on
// X11/Wayland (GTK4 GdkContentProvider / GtkDropTargetAsync). Hex-encoding the
// app's Type yields a valid RFC 6838 MIME type for any UTF-8 Type string and
// avoids colliding with external apps' standard MIME types.
const DragValueMIMEPrefix = "application/x-nsgo-value."

// EncodeDragValueMIME encodes a non-empty DragValue.Type as a valid MIME type
// under DragValueMIMEPrefix, or returns "" when valueType is empty.
func EncodeDragValueMIME(valueType string) string {
	if valueType == "" {
		return ""
	}
	return DragValueMIMEPrefix + hex.EncodeToString([]byte(valueType))
}

// DecodeDragValueMIME decodes a MIME type produced by EncodeDragValueMIME back
// to the original DragValue.Type.
func DecodeDragValueMIME(mime string) (string, bool) {
	rest, ok := strings.CutPrefix(mime, DragValueMIMEPrefix)
	if !ok || rest == "" {
		return "", false
	}
	raw, err := hex.DecodeString(rest)
	if err != nil || len(raw) == 0 {
		return "", false
	}
	return string(raw), true
}

// DragValuePasteboardType is the custom pasteboard / clipboard format name
// carrying a framed DragValue payload on macOS (NSPasteboard) and Windows.
const DragValuePasteboardType = "dev.nsgo.drag-value"

// EncodeDragValuePayload frames v as [4-byte big-endian len(Type)][Type][Data].
// Returns nil when v.Type is empty.
func EncodeDragValuePayload(v DragValue) []byte {
	if v.Type == "" {
		return nil
	}
	out := make([]byte, 4+len(v.Type)+len(v.Data))
	binary.BigEndian.PutUint32(out[:4], uint32(len(v.Type)))
	copy(out[4:], v.Type)
	copy(out[4+len(v.Type):], v.Data)
	return out
}

// DecodeDragValuePayload decodes a byte slice framed by EncodeDragValuePayload,
// returning a freshly owned DragValue copy.
func DecodeDragValuePayload(raw []byte) (DragValue, bool) {
	if len(raw) < 4 {
		return DragValue{}, false
	}
	typeLen := int(binary.BigEndian.Uint32(raw[:4]))
	if typeLen <= 0 || len(raw)-4 < typeLen {
		return DragValue{}, false
	}
	vType := string(raw[4 : 4+typeLen])
	rest := raw[4+typeLen:]
	var data []byte
	if len(rest) > 0 {
		data = bytes.Clone(rest)
	}
	return DragValue{Type: vType, Data: data}, true
}
