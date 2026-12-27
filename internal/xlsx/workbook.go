// Package xlsx encodes native Excel workbooks using Samuel's existing styles.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/hrthas-king/Samuel/internal/localfile"
)

const (
	StyleGeneral    = 0
	StyleHeader     = 1
	StyleTitle      = 2
	StyleText       = 3
	StyleAmount     = 4
	StyleAmountSign = 5
	StylePrice3     = 6
	StylePrice2     = 7
	StyleShares     = 8
	StylePercent    = 9
	StylePctSign    = 10
	StyleFX         = 11
	StyleTotalAmt   = 12
	StyleTotalSign  = 13
	StyleTotalPct   = 14
	StyleTotalText  = 15
)

type xlsxCellKind int

const (
	cellEmpty xlsxCellKind = iota
	cellText
	cellNumber
)

type Cell struct {
	kind  xlsxCellKind
	text  string
	num   float64
	style int
}

func Text(s string, style int) Cell {
	if s == "" {
		return Cell{kind: cellEmpty, style: style}
	}
	return Cell{kind: cellText, text: sanitizeXMLString(s), style: style}
}

func Number(v float64, style int) Cell {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return Cell{kind: cellEmpty, style: style}
	}
	return Cell{kind: cellNumber, num: v, style: style}
}

func OptionalNumber(v *float64, style int) Cell {
	if v == nil {
		return Cell{kind: cellEmpty, style: style}
	}
	return Number(*v, style)
}

func OptionalPercent(pct *float64, style int) Cell {
	if pct == nil {
		return Cell{kind: cellEmpty, style: style}
	}
	return Number(*pct/100.0, style)
}

func Empty(style int) Cell {
	return Cell{kind: cellEmpty, style: style}
}

func sanitizeXMLString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' || r == '\n' || r == '\r' || r >= 0x20 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(sanitizeXMLString(s)))
	return buf.String()
}

func colRef(col int) string {
	// 1-based column index -> A, B, ..., Z, AA, AB...
	var out []byte
	for col > 0 {
		col--
		out = append([]byte{byte('A' + col%26)}, out...)
		col /= 26
	}
	return string(out)
}

func cellRef(col, row int) string {
	return colRef(col) + strconv.Itoa(row)
}

type sharedStringPool struct {
	index map[string]int
	items []string
}

func newSharedStringPool() *sharedStringPool {
	return &sharedStringPool{index: make(map[string]int)}
}

func (p *sharedStringPool) intern(s string) int {
	if idx, ok := p.index[s]; ok {
		return idx
	}
	idx := len(p.items)
	p.index[s] = idx
	p.items = append(p.items, s)
	return idx
}

type Sheet struct {
	Name   string
	Rows   [][]Cell
	Widths []float64
}

// Save writes a complete Excel workbook using an atomic replacement.
func Save(sheets []Sheet, destPath string) error {
	if strings.TrimSpace(destPath) == "" {
		return fmt.Errorf("导出路径不能为空")
	}
	var buf bytes.Buffer
	if err := Write(sheets, &buf); err != nil {
		return err
	}
	return localfile.Write(destPath, ".samuel-export-*.xlsx.tmp", buf.Bytes(), 0755, 0644)
}

func Write(sheets []Sheet, w io.Writer) error {
	pool := newSharedStringPool()
	for i := range sheets {
		for r := range sheets[i].Rows {
			for c := range sheets[i].Rows[r] {
				cell := &sheets[i].Rows[r][c]
				if cell.kind == cellText {
					pool.intern(cell.text)
				}
			}
		}
	}

	zw := zip.NewWriter(w)
	writeFile := func(name string, data []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}

	if err := writeFile("[Content_Types].xml", contentTypesXML(len(sheets))); err != nil {
		return err
	}
	if err := writeFile("_rels/.rels", rootRelsXML()); err != nil {
		return err
	}
	if err := writeFile("xl/workbook.xml", workbookXML(sheets)); err != nil {
		return err
	}
	if err := writeFile("xl/_rels/workbook.xml.rels", workbookRelsXML(len(sheets))); err != nil {
		return err
	}
	if err := writeFile("xl/styles.xml", stylesXML()); err != nil {
		return err
	}
	if err := writeFile("xl/sharedStrings.xml", sharedStringsXML(pool)); err != nil {
		return err
	}
	for i, s := range sheets {
		path := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		if err := writeFile(path, worksheetXML(s, pool)); err != nil {
			return err
		}
	}
	return zw.Close()
}

func contentTypesXML(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	b.WriteString(`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return []byte(b.String())
}

func rootRelsXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`)
}

func workbookXML(sheets []Sheet) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	b.WriteString(`<sheets>`)
	for i, s := range sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(s.Name), i+1, i+1)
	}
	b.WriteString(`</sheets></workbook>`)
	return []byte(b.String())
}

func workbookRelsXML(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, sheetCount+1)
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`, sheetCount+2)
	b.WriteString(`</Relationships>`)
	return []byte(b.String())
}

func stylesXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="8">` +
		`<numFmt numFmtId="164" formatCode="#,##0.00"/>` +
		`<numFmt numFmtId="165" formatCode="+#,##0.00;-#,##0.00;0.00"/>` +
		`<numFmt numFmtId="166" formatCode="#,##0.000"/>` +
		`<numFmt numFmtId="167" formatCode="#,##0.####"/>` +
		`<numFmt numFmtId="168" formatCode="0.00%"/>` +
		`<numFmt numFmtId="169" formatCode="+0.00%;-0.00%;0.00%"/>` +
		`<numFmt numFmtId="170" formatCode="0.0000"/>` +
		`<numFmt numFmtId="171" formatCode="0"/>` +
		`</numFmts>` +
		`<fonts count="3">` +
		`<font><sz val="11"/><name val="PingFang SC"/></font>` +
		`<font><b/><sz val="11"/><name val="PingFang SC"/></font>` +
		`<font><b/><sz val="13"/><name val="PingFang SC"/></font>` +
		`</fonts>` +
		`<fills count="3">` +
		`<fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FFEAF2F1"/></patternFill></fill>` +
		`</fills>` +
		`<borders count="3">` +
		`<border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left/><right/><top/><bottom style="thin"><color rgb="FFB8C9C7"/></bottom><diagonal/></border>` +
		`<border><left/><right/><top style="thin"><color rgb="FF7D9492"/></top><bottom/><diagonal/></border>` +
		`</borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="16">` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` + // 0: General
		`<xf numFmtId="49" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyNumberFormat="1"/>` + // 1: Header
		`<xf numFmtId="49" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1" applyNumberFormat="1"/>` + // 2: Title
		`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 3: Text (@)
		`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 4: Amount
		`<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 5: Signed Amount
		`<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 6: Price3
		`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 7: Price2
		`<xf numFmtId="167" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 8: Shares
		`<xf numFmtId="168" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 9: Percent
		`<xf numFmtId="169" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 10: Signed Percent
		`<xf numFmtId="170" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 11: FX 4dp
		`<xf numFmtId="164" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 12: Total Amount
		`<xf numFmtId="165" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 13: Total Signed Amount
		`<xf numFmtId="168" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 14: Total Percent
		`<xf numFmtId="49" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 15: Total Text
		`</cellXfs>` +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
		`</styleSheet>`)
}

func sharedStringsXML(pool *sharedStringPool) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&b, `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(pool.items), len(pool.items))
	for _, s := range pool.items {
		b.WriteString(`<si><t xml:space="preserve">`)
		b.WriteString(xmlEscape(s))
		b.WriteString(`</t></si>`)
	}
	b.WriteString(`</sst>`)
	return []byte(b.String())
}

func worksheetXML(s Sheet, pool *sharedStringPool) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if len(s.Widths) > 0 {
		b.WriteString(`<cols>`)
		for i, w := range s.Widths {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%.1f" customWidth="1"/>`, i+1, i+1, w)
		}
		b.WriteString(`</cols>`)
	}
	b.WriteString(`<sheetData>`)
	for rIdx, row := range s.Rows {
		rowNum := rIdx + 1
		if len(row) == 0 {
			fmt.Fprintf(&b, `<row r="%d"/>`, rowNum)
			continue
		}
		fmt.Fprintf(&b, `<row r="%d">`, rowNum)
		for cIdx, c := range row {
			ref := cellRef(cIdx+1, rowNum)
			switch c.kind {
			case cellEmpty:
				if c.style != 0 {
					fmt.Fprintf(&b, `<c r="%s" s="%d"/>`, ref, c.style)
				}
			case cellText:
				id := pool.intern(c.text)
				fmt.Fprintf(&b, `<c r="%s" t="s" s="%d"><v>%d</v></c>`, ref, c.style, id)
			case cellNumber:
				fmt.Fprintf(&b, `<c r="%s" t="n" s="%d"><v>%s</v></c>`, ref, c.style, strconv.FormatFloat(c.num, 'f', -1, 64))
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return []byte(b.String())
}
