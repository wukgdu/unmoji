package app

import (
	"testing"

	"unmoji/internal/archive"
	"unmoji/internal/extract"
)

func TestBuildTree(t *testing.T) {
	a := New()
	a.rows = []extract.Row{
		{Output: "项目", Entry: archive.Entry{IsDir: true}},
		{Output: "项目/报告.txt"},
		{Output: "项目/图片/封面.jpg"},
	}
	a.viewRows = []int{0, 1, 2}
	rows := a.buildTree()
	want := []string{"项目", "项目/图片", "项目/图片/封面.jpg", "项目/报告.txt"}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v", rows)
	}
	for i, path := range want {
		if rows[i].path != path {
			t.Errorf("row %d = %q, want %q", i, rows[i].path, path)
		}
	}
	if rows[1].depth != 1 || rows[2].depth != 2 || rows[3].depth != 1 {
		t.Errorf("depths = %d, %d, %d", rows[1].depth, rows[2].depth, rows[3].depth)
	}
	if rows[0].count != 2 || rows[1].count != 1 {
		t.Errorf("counts = %d, %d", rows[0].count, rows[1].count)
	}
	a.treeCollapsed["项目"] = true
	rows = a.buildTree()
	if len(rows) != 1 || rows[0].path != "项目" {
		t.Errorf("collapsed tree = %+v", rows)
	}
}
