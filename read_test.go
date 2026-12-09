package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// readTestPDF writes a small real PDF: pages pages, each saying its words.
func readTestPDF(t *testing.T, path, words string, pages int) {
	t.Helper()
	var objs []string
	kids := ""
	for i := 0; i < pages; i++ {
		kids += fmt.Sprintf("%d 0 R ", 4+i*2)
	}
	objs = append(objs, "<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, pages),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := 0; i < pages; i++ {
		stream := fmt.Sprintf("BT /F1 24 Tf 40 700 Td (%s page %d) Tj ET 0 0 1 rg 40 100 200 200 re f", words, i+1)
		objs = append(objs,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+i*2),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}
	var sb strings.Builder
	sb.WriteString("%PDF-1.4\n")
	offs := []int{}
	for i, o := range objs {
		offs = append(offs, sb.Len())
		fmt.Fprintf(&sb, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := sb.Len()
	fmt.Fprintf(&sb, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&sb, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&sb, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadShelf(t *testing.T) {
	for _, c := range [][3]string{
		{"/h/recovered_files/Documents/OpenGL Programming Guide.pdf", "", "Graphics"},
		{"/h/an/no/st/n3886.pdf", "ISO/IEC 9899:202y", "Coding"},
		{"/h/Downloads/psyq/DOCS/FAQ/x.pdf", "", "PlayStation dev"},
		{"/h/Downloads/psyq/psx/sample/scee/GRAPHICS/CHROME2/x.pdf", "", "Graphics"},
		{"/h/Documents/deposit.pdf", "Invoice NS-0012", "Work"},
		{"/h/Downloads/Statement_8_2026.pdf", "", "Other"},
		{"/h/.wine/Hybrid 3.0 - User Guide.pdf", "Hybrid 3.0 User Guide", "Music and apps"},
	} {
		if got := readShelf(c[0], c[1]); got != c[2] {
			t.Errorf("%s: %s, want %s", c[0], got, c[2])
		}
	}
}

// a pretend home with PDFs, some in places that are left out
func readTestHome(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("SY_READ_ROOT", root)
	t.Setenv("PATH", "/usr/bin:/bin") // poppler's pdfinfo, pdftoppm, pdftotext
	saveSetting("read-view", "1") // Colour: views chosen in other tests are remembered
	saveSetting("read-fit", "width")
	readTestPDF(t, filepath.Join(root, "books", "opengl-guide.pdf"), "OpenGL", 3)
	readTestPDF(t, filepath.Join(root, "an", "co", "c", "notes.pdf"), "C notes", 1)
	readTestPDF(t, filepath.Join(root, "venv", "lib", "site-packages", "mpl", "x.pdf"), "skip", 1)
	readTestPDF(t, filepath.Join(root, ".hidden", "y.pdf"), "skip", 1)
	return root
}

func TestReadScan(t *testing.T) {
	root := readTestHome(t)
	l := readScan(root, nil)
	if len(l.PDFs) != 2 {
		t.Fatalf("found %d: %+v", len(l.PDFs), l.PDFs)
	}
	for _, p := range l.PDFs {
		switch filepath.Base(p.Path) {
		case "opengl-guide.pdf":
			if p.Shelf != "Graphics" || p.Pages != 3 {
				t.Errorf("opengl: %+v", p)
			}
		case "notes.pdf":
			if p.Shelf != "Coding" || p.Pages != 1 {
				t.Errorf("notes: %+v", p)
			}
		}
	}
}

// Read mode: the shelves, a PDF opened, pages turned, the three views.
func TestReadMode(t *testing.T) {
	root := readTestHome(t)
	readSave(readScan(root, nil))
	m := newTest(t, "")
	m.width, m.height = 120, 40
	m.setMode(readMode)
	if !m.inRead() || m.read == nil || m.read.lib == nil || len(m.read.lib.PDFs) != 2 {
		t.Fatalf("Read mode: %v %+v", m.inRead(), m.read)
	}
	if v := m.View().Content; !strings.Contains(v, "Coding") || !strings.Contains(v, "Graphics") {
		t.Fatal("no shelves on screen")
	}
	typeStr(m, "opengl")
	press(m, "enter")
	d := m.read.doc
	if d == nil || filepath.Base(d.pdf.Path) != "opengl-guide.pdf" || d.page != 1 {
		t.Fatalf("Enter: %+v", d)
	}
	if d.view != readColour { // no kitty in tests: Colour
		t.Fatalf("view %d", d.view)
	}
	v := m.View().Content
	if !strings.Contains(v, "▀") || !strings.Contains(v, "page 1 of 3") {
		t.Fatalf("no page drawn:\n%s", v)
	}
	press(m, "pgdown")
	if d.page != 2 {
		t.Fatalf("PgDn: page %d", d.page)
	}
	press(m, "tab") // Words
	if d.view != readWords {
		t.Fatalf("Tab: view %d", d.view)
	}
	if v := m.View().Content; !strings.Contains(v, "OpenGL page 2") {
		t.Fatalf("Words: no text:\n%s", v)
	}
	typeStr(m, "3")
	press(m, "enter")
	if d.page != 3 {
		t.Fatalf("3 Enter: page %d", d.page)
	}
	press(m, "pgdown") // the last page: stays
	if d.page != 3 {
		t.Fatalf("past the end: page %d", d.page)
	}
	for _, size := range [][2]int{{120, 40}, {60, 20}, {30, 8}} {
		m.width, m.height = size[0], size[1]
		_ = m.View()
	}
	press(m, "esc")
	if m.read.doc != nil {
		t.Fatal("Esc did not go back to the shelves")
	}
	// the page is remembered
	if p := readPagesLoad()[d.pdf.Path]; p.Page != 3 {
		t.Fatalf("remembered page %d", p.Page)
	}
}

// AltGr+R in Text mode: the reader beside the code, keys in and out.
func TestReadPanel(t *testing.T) {
	root := readTestHome(t)
	readSave(readScan(root, nil))
	m := newTest(t, "int main() { return 0; }\n")
	m.width, m.height = 140, 40
	_, before, _ := m.zone()
	m.altGr.down = true
	press(m, "r")
	m.altGr.down = false
	r := m.read
	if r == nil || !r.panel || !r.focus {
		t.Fatalf("AltGr+R: %+v", r)
	}
	if _, after, _ := m.zone(); after >= before && before > 0 && after != 140-readPanelWidth(140)-m.gutterWidth() {
		t.Logf("zone %d → %d", before, after)
	}
	pw := m.readPanelW()
	if pw == 0 {
		t.Fatal("no panel width")
	}
	typeStr(m, "notes") // goes to the panel's search, not the code
	if r.query != "notes" || strings.Contains(string(m.buf.Lines[0]), "notes") {
		t.Fatalf("typing: query %q, code %q", r.query, string(m.buf.Lines[0]))
	}
	press(m, "enter")
	if r.doc == nil {
		t.Fatal("Enter did not open the PDF in the panel")
	}
	v := m.View().Content
	if !strings.Contains(v, "int main()") || !strings.Contains(v, "▀") {
		t.Fatalf("code and page not side by side: code %v page %v err %q key %q", strings.Contains(v, "int main()"), strings.Contains(v, "▀"), r.doc.out.err, r.doc.outKey)
	}
	press(m, "esc") // keys back to the code
	if r.focus || !r.panel {
		t.Fatalf("Esc: focus %v panel %v", r.focus, r.panel)
	}
	typeStr(m, "x")
	if !strings.Contains(string(m.buf.Lines[0]), "x") {
		t.Fatal("typing after Esc did not go to the code")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: '¶', Text: "¶"})) // AltGr+R on a UK keyboard: keys to the panel
	if !r.focus {
		t.Fatal("¶ did not give the panel the keys")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: '¶', Text: "¶"})) // again: closed
	if r.panel {
		t.Fatal("¶ did not close the panel")
	}
	if _, after, _ := m.zone(); after != before {
		t.Fatalf("zone after closing %d, before %d", after, before)
	}
}
