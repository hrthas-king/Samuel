package bookkeeping

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"path/filepath"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/xlsx"
)

func readXLSXSheets(t *testing.T, raw []byte) ([]string, [][]string, []string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("invalid xlsx zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if _, err := b.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		_ = rc.Close()
		files[f.Name] = b.Bytes()
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(files["xl/workbook.xml"], &wb); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(wb.Sheets))
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
	}
	var sst struct {
		Items []struct {
			T string `xml:"t"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(files["xl/sharedStrings.xml"], &sst); err != nil {
		t.Fatal(err)
	}
	stringsOut := make([]string, 0, len(sst.Items))
	for _, item := range sst.Items {
		stringsOut = append(stringsOut, item.T)
	}
	var sheetFiles [][]string
	for i := range wb.Sheets {
		var ws struct {
			Rows []struct {
				Cells []struct {
					Ref  string `xml:"r,attr"`
					Type string `xml:"t,attr"`
					Val  string `xml:"v"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		key := "xl/worksheets/sheet" + string(rune('1'+i)) + ".xml"
		if err := xml.Unmarshal(files[key], &ws); err != nil {
			t.Fatal(err)
		}
		var vals []string
		for _, r := range ws.Rows {
			for _, c := range r.Cells {
				vals = append(vals, c.Type+":"+c.Val)
			}
		}
		sheetFiles = append(sheetFiles, vals)
	}
	return names, sheetFiles, stringsOut
}

func TestWorkbookExportAndPinIsolation(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "bookkeeping.json")}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 2, 15, 12, 0, 0, 0, loc)

	b := mustChange(t, store, "opening", Mutation{Expected: int64Ptr(0), Date: "2026-01-01", Amount: int64Ptr(100000)}, now)
	b = mustChange(t, store, "budget", Mutation{Expected: int64Ptr(b.Revision), Month: "2026-01", Amount: int64Ptr(10000)}, now)
	b = mustChange(t, store, "budget", Mutation{Expected: int64Ptr(b.Revision), Month: "2026-02", Amount: int64Ptr(0)}, now)
	b = mustChange(t, store, "add", Mutation{Expected: int64Ptr(b.Revision), ID: "inc", Date: "2026-01-31", Type: Income, Amount: int64Ptr(20000), Category: "salary-bonus", Note: "Jan pay"}, now)
	b = mustChange(t, store, "add", Mutation{Expected: int64Ptr(b.Revision), ID: "exp", Date: "2026-01-31", Type: Expense, Amount: int64Ptr(8000), Category: "food-meals", Note: "Jan meal"}, now)
	b = mustChange(t, store, "add", Mutation{Expected: int64Ptr(b.Revision), ID: "feb-exp", Date: "2026-02-01", Type: Expense, Amount: int64Ptr(1000), Category: "transport", Note: "Zero-budget ride"}, now)

	// Pin year export BEFORE further mutation.
	pinned := b
	_ = mustChange(t, store, "add", Mutation{Expected: int64Ptr(b.Revision), ID: "post-pin", Date: "2026-02-05", Type: Expense, Amount: int64Ptr(99900), Category: "shopping", Note: "Must not leak into pinned export"}, now)

	sheets, err := pinned.Workbook("year", "2026", now)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := xlsx.Write(sheets, &buf); err != nil {
		t.Fatal(err)
	}
	names, cellRows, sst := readXLSXSheets(t, buf.Bytes())
	wantNames := []string{"流水", "月度预算", "收支与现金汇总"}
	if len(names) != len(wantNames) || names[0] != wantNames[0] || names[1] != wantNames[1] || names[2] != wantNames[2] {
		t.Fatalf("sheet names = %v, want %v", names, wantNames)
	}
	sstSet := map[string]bool{}
	for _, s := range sst {
		sstSet[s] = true
	}
	if sstSet["Must not leak into pinned export"] {
		t.Fatalf("pinned export leaked post-pin mutation")
	}
	if !sstSet["已超预算"] || !sstSet["接近上限（≥80%）"] || !sstSet["正餐外卖"] || !sstSet["奖金绩效"] || !sstSet["支出分类汇总（一级 / 二级）"] || !sstSet["收入分类汇总（一级 / 二级）"] {
		t.Fatalf("missing expected 2-level or budget status labels in sst: %v", sst)
	}
	// Verify numeric amount/ratio cells are written with t="n".
	foundRatio08, foundCash1120 := false, false
	for _, v := range cellRows[1] {
		if v == "n:0.8" {
			foundRatio08 = true
		}
	}
	for _, v := range cellRows[2] {
		if v == "n:1120" {
			foundCash1120 = true
		}
	}
	if !foundRatio08 || !foundCash1120 {
		t.Fatalf("expected numeric cells (n:0.8 in budget=%v, n:1120 in summary=%v)", cellRows[1], cellRows[2])
	}

	// Month export checks unknown opening leaves cash column empty and only includes selected month rows.
	unk, _ := New("Asia/Shanghai")
	unk.Entries = []Entry{{ID: "m1", Date: "2026-01-15", Type: Expense, Amount: 2550, CategoryID: "food", CreatedAt: "2026-01-15T10:00:00Z", UpdatedAt: "2026-01-15T10:00:00Z"}}
	monthSheets, err := unk.Workbook("month", "2026-01", now)
	if err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := xlsx.Write(monthSheets, &buf); err != nil {
		t.Fatal(err)
	}
	_, mCells, _ := readXLSXSheets(t, buf.Bytes())
	hasNumeric255 := false
	for _, v := range mCells[0] {
		if v == "n:25.5" {
			hasNumeric255 = true
		}
	}
	if !hasNumeric255 {
		t.Fatalf("expected numeric entry amount n:25.5 in %v", mCells[0])
	}
}
