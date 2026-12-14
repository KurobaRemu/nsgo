package richeditor

import "testing"

const taskTextStart = 3

func taskListSchema(t *testing.T) *Schema {
	t.Helper()
	built, err := Build(StarterKit(StarterOptions{})...)
	if err != nil {
		t.Fatal(err)
	}
	return built.Schema
}

func taskItemNode(s *Schema, checked bool, text string) *Node {
	para := p(s)
	if text != "" {
		para = p(s, s.Text(text))
	}
	return s.Node("taskItem", Attrs{"checked": checked}, para)
}

func taskListDoc(s *Schema, items ...*Node) *Node {
	return s.Node("doc", nil, s.Node("taskList", nil, items...))
}

func taskListState(t *testing.T, s *Schema, text string, from, to int) *State {
	t.Helper()
	doc := taskListDoc(s, taskItemNode(s, true, text))
	return stateAt(t, doc, taskTextStart+from, taskTextStart+to)
}

func runSplitListItem(t *testing.T, st *State, cmd Command) *State {
	t.Helper()
	before := st.Doc
	if !cmd(st, nil) {
		t.Fatal("dry run did not apply")
	}
	if st.Doc != before {
		t.Fatal("dry run changed the document")
	}
	next := st
	if !cmd(st, func(tr *Transaction) {
		n, err := st.Apply(tr)
		if err != nil {
			t.Fatal(err)
		}
		next = n
	}) {
		t.Fatal("applied run did not apply")
	}
	return next
}

func wantTaskItems(t *testing.T, st *State, checks []bool, texts []string) {
	t.Helper()
	items := st.Doc.Child(0)
	if items.ChildCount() != len(checks) {
		t.Fatalf("task items = %d, want %d: %s", items.ChildCount(), len(checks), st.Doc)
	}
	for i := range checks {
		item := items.Child(i)
		checked, _ := item.Attrs["checked"].(bool)
		if checked != checks[i] {
			t.Fatalf("item %d checked = %v, want %v: %s", i, checked, checks[i], st.Doc)
		}
		if text := item.TextContent(); text != texts[i] {
			t.Fatalf("item %d text = %q, want %q: %s", i, text, texts[i], st.Doc)
		}
	}
}

func wantCollapsedSelection(t *testing.T, st *State, pos int) {
	t.Helper()
	if from, to := st.Selection.From(), st.Selection.To(); from != pos || to != pos {
		t.Fatalf("selection = [%d,%d], want collapsed at %d: %s", from, to, pos, st.Doc)
	}
}

func TestSplitListItemTaskAttrsAtMiddle(t *testing.T) {
	s := taskListSchema(t)
	st := taskListState(t, s, "foobar", 3, 3)
	st = runSplitListItem(t, st, SplitListItem(s.Nodes["taskItem"], Attrs{"checked": false}))
	wantTaskItems(t, st, []bool{true, false}, []string{"foo", "bar"})
	wantDoc(t, st, taskListDoc(s,
		taskItemNode(s, true, "foo"),
		taskItemNode(s, false, "bar"),
	))
	wantCollapsedSelection(t, st, 10)
}

func TestSplitListItemTaskAttrsAtEnd(t *testing.T) {
	s := taskListSchema(t)
	st := taskListState(t, s, "foobar", len("foobar"), len("foobar"))
	st = runSplitListItem(t, st, SplitListItem(s.Nodes["taskItem"], Attrs{"checked": false}))
	wantTaskItems(t, st, []bool{true, false}, []string{"foobar", ""})
	wantDoc(t, st, taskListDoc(s,
		taskItemNode(s, true, "foobar"),
		taskItemNode(s, false, ""),
	))
	wantCollapsedSelection(t, st, 13)
}

func TestSplitListItemTaskAttrsAtStart(t *testing.T) {
	cases := []struct {
		name     string
		from, to int
		want     string
	}{
		{name: "collapsed", from: 0, to: 0, want: "foobar"},
		{name: "prefix selection", from: 0, to: 3, want: "bar"},
		{name: "whole selection", from: 0, to: 6, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := taskListSchema(t)
			st := taskListState(t, s, "foobar", tc.from, tc.to)
			st = runSplitListItem(t, st, SplitListItem(s.Nodes["taskItem"], Attrs{"checked": false}))
			wantTaskItems(t, st, []bool{false, true}, []string{"", tc.want})
			wantDoc(t, st, taskListDoc(s,
				taskItemNode(s, false, ""),
				taskItemNode(s, true, tc.want),
			))
			wantCollapsedSelection(t, st, 7)
		})
	}
}

func TestSplitListItemTaskAttrsAtStartOfSecondBlock(t *testing.T) {
	s := taskListSchema(t)
	doc := taskListDoc(s, s.Node("taskItem", Attrs{"checked": true},
		p(s, s.Text("first")),
		p(s, s.Text("second")),
	))
	from := doc.Resolve(10)
	if from.ParentOffset != 0 || from.Index(-1) != 1 {
		t.Fatalf("from = offset %d, index %d; want 0, 1", from.ParentOffset, from.Index(-1))
	}
	st := stateAt(t, doc, 10, 10)
	st = runSplitListItem(t, st, SplitListItem(s.Nodes["taskItem"], Attrs{"checked": false}))
	wantTaskItems(t, st, []bool{true, false}, []string{"first", "second"})
	wantDoc(t, st, taskListDoc(s,
		s.Node("taskItem", Attrs{"checked": true}, p(s, s.Text("first")), p(s)),
		taskItemNode(s, false, "second"),
	))
	wantCollapsedSelection(t, st, 14)
}

func TestSplitListItemTaskAttrsUsesNextType(t *testing.T) {
	s := taskListSchema(t)
	heading := func(text string) *Node {
		return s.Node("heading", Attrs{"level": 1}, s.Text(text))
	}
	doc := taskListDoc(s, s.Node("taskItem", Attrs{"checked": true},
		p(s, s.Text("first")),
		heading("second"),
	))
	st := stateAt(t, doc, 16, 16)
	st = runSplitListItem(t, st, SplitListItem(s.Nodes["taskItem"], Attrs{"checked": false}))
	wantTaskItems(t, st, []bool{true, false}, []string{"firstsecond", ""})
	wantDoc(t, st, taskListDoc(s,
		s.Node("taskItem", Attrs{"checked": true}, p(s, s.Text("first")), heading("second")),
		taskItemNode(s, false, ""),
	))
	wantCollapsedSelection(t, st, 20)
}

func TestSplitListItemAtDepthTwo(t *testing.T) {
	s, err := NewSchema(SchemaSpec{
		Nodes: []NodeSpec{
			{Name: "doc", Content: "listItem+"},
			{Name: "listItem", Content: "paragraph block*", Defining: true},
			{Name: "paragraph", Content: "inline*", Group: "block"},
			{Name: "text", Group: "inline"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := s.Node("doc", nil, s.Node("listItem", nil, p(s)))
	st := stateAt(t, doc, 2, 2)
	cmd := SplitListItem(s.Nodes["listItem"], nil)
	if cmd(st, nil) {
		t.Fatal("dry run split an empty top-level item")
	}
	if cmd(st, func(*Transaction) {
		t.Fatal("unexpected transaction")
	}) {
		t.Fatal("applied run split an empty top-level item")
	}
	wantDoc(t, st, doc)
}
