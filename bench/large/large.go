package large

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const (
	Rows  = 20000
	Batch = 100
)

var sharedStrings = []string{"Report {{title}}", "Id", "Name", "Qty", "Price", "Note", "{{#rows}}{{id}}", "{{name}}", "{{qty}}", "{{price}}", "{{note}}{{/rows}}", "End"}

func StreamTemplate() []byte {
	si := func(i int) string { return `<c r="%s" t="s"%s><v>` + strconv.Itoa(i) + `</v></c>` }
	row := func(r int, style string, idx ...int) string {
		s := fmt.Sprintf(`<row r="%d">`, r)
		for c, i := range idx {
			s += fmt.Sprintf(si(i), string(rune('A'+c))+strconv.Itoa(r), style)
		}
		return s + `</row>`
	}
	sheet := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:E4"/><sheetData>` +
		row(1, "", 0) + row(2, ` s="1"`, 1, 2, 3, 4, 5) + row(3, "", 6, 7, 8, 9, 10) + row(4, "", 11) + `</sheetData></worksheet>`
	sst := fmt.Sprintf(`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(sharedStrings), len(sharedStrings))
	for _, s := range sharedStrings {
		sst += "<si><t>" + s + "</t></si>"
	}
	sst += "</sst>"
	const ct = "application/vnd.openxmlformats-officedocument.spreadsheetml."
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	return zipped([][2]string{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="` + ct + `sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="` + ct + `worksheet+xml"/>` +
			`<Override PartName="/xl/sharedStrings.xml" ContentType="` + ct + `sharedStrings+xml"/><Override PartName="/xl/styles.xml" ContentType="` + ct + `styles+xml"/></Types>`},
		{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + rel + `officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + rel[:len(rel)-1] + `"><sheets><sheet name="Big" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + rel + `worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="` + rel + `sharedStrings" Target="sharedStrings.xml"/><Relationship Id="rId3" Type="` + rel + `styles" Target="styles.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", sheet},
		{"xl/sharedStrings.xml", sst},
		{"xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs>` +
			`<cellXfs count="2"><xf fontId="0"/><xf fontId="1" applyFont="1"/></cellXfs></styleSheet>`},
	})
}

func zipped(parts [][2]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, p := range parts {
		w, err := z.Create(p[0])
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(p[1])); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func Stream() []map[string]any {
	rows := make([]any, Rows)
	cells := map[string]any{"A1": "s:Report Big", "B2": "s:Name", "A2": "s:Id", "C2": "s:Qty", "D2": "s:Price", "E2": "s:Note"}
	for i := range Rows {
		r := strconv.Itoa(i + 3)
		price := float64(i%400) / 4
		note := "row " + strconv.Itoa(i) + " & <ok>"
		rows[i] = map[string]any{"id": i + 1, "name": "Item " + strconv.Itoa(i+1), "qty": i % 7, "price": price, "note": note}
		cells["A"+r] = "n:" + strconv.Itoa(i+1)
		cells["B"+r] = "s:Item " + strconv.Itoa(i+1)
		cells["C"+r] = "n:" + strconv.Itoa(i%7)
		cells["D"+r] = "n:" + strconv.FormatFloat(price, 'f', -1, 64)
		cells["E"+r] = "s:" + note
	}
	cells["A"+strconv.Itoa(Rows+3)] = "s:End"
	return []map[string]any{{
		"note":   strconv.Itoa(Rows) + " rows through one row section",
		"params": map[string]any{"template": base64.StdEncoding.EncodeToString(StreamTemplate())},
		"data":   map[string]any{"title": "Big", "rows": rows},
		"cells":  cells,
	}}
}

// Batches turns every case of the three fill case files that makes a file into one request of Batch copies of its
// data set; each result must be the case's own. Numbers stay json.Number, as the Gear reads them (1.10 stays 1.10).
func Batches() []map[string]any {
	root, err := Root()
	if err != nil {
		panic(err)
	}
	var out []map[string]any
	for _, f := range []struct{ file, op string }{{"fill-docx.json", "fillDocx"}, {"fill-xlsx.json", "fillXlsx"}, {"fill-pptx.json", "fillPptx"}} {
		b, err := os.ReadFile(filepath.Join(root, "tests", "cases", f.file))
		if err != nil {
			panic(err)
		}
		var cf struct {
			Cases []map[string]any `json:"cases"`
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if err := d.Decode(&cf); err != nil {
			panic(err)
		}
		for _, c := range cf.Cases {
			if c["file"] == nil {
				continue
			}
			p, _ := c["params"].(map[string]any)
			data, results := make([]any, Batch), make([]any, Batch)
			for i := range Batch {
				data[i] = c["data"]
				results[i] = map[string]any{"problems": c["problems"], "file": c["file"]}
			}
			out = append(out, map[string]any{
				"note":      fmt.Sprintf("%s ×%d: %v", f.file, Batch, c["note"]),
				"operation": f.op,
				"request":   map[string]any{"template": p["template"], "data": data},
				"results":   results,
			})
		}
	}
	return out
}

func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "gear.yaml")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", fmt.Errorf("no gear.yaml above the working directory")
		}
		dir = up
	}
}
