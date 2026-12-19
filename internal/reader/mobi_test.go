package reader

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"
)

// testPNG is enough of a PNG for http.DetectContentType.
var testPNG = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)

type exthRecord struct {
	typ  uint32
	data []byte
}

type testMOBI struct {
	fullName   string
	encoding   uint32 // 65001 (UTF-8) or 1252
	exth       []exthRecord
	noEXTHFlag bool
	// images are appended as records after record 0; firstImage points at
	// the first of them.
	images [][]byte
}

// build lays out a minimal PDB: header, record table, record 0 (PalmDOC
// header + MOBI header + EXTH + full name), then the image records.
func (m testMOBI) build() []byte {
	be := binary.BigEndian
	const mobiHeaderLen = 232 // a real KF8-era header length

	var exth bytes.Buffer
	exth.WriteString("EXTH")
	body := new(bytes.Buffer)
	for _, r := range m.exth {
		_ = binary.Write(body, be, r.typ)
		_ = binary.Write(body, be, uint32(8+len(r.data)))
		body.Write(r.data)
	}
	_ = binary.Write(&exth, be, uint32(12+body.Len()))
	_ = binary.Write(&exth, be, uint32(len(m.exth)))
	exth.Write(body.Bytes())

	rec0 := make([]byte, 16+mobiHeaderLen, 16+mobiHeaderLen+exth.Len()+len(m.fullName)+2)
	copy(rec0[16:], "MOBI")
	be.PutUint32(rec0[20:], mobiHeaderLen)
	be.PutUint32(rec0[28:], m.encoding)
	be.PutUint32(rec0[108:], 1) // first image record
	if !m.noEXTHFlag {
		be.PutUint32(rec0[128:], 0x40)
	}
	rec0 = append(rec0, exth.Bytes()...)

	be.PutUint32(rec0[84:], uint32(len(rec0)))
	be.PutUint32(rec0[88:], uint32(len(m.fullName)))
	rec0 = append(rec0, m.fullName...)
	rec0 = append(rec0, 0, 0)

	records := append([][]byte{rec0}, m.images...)
	header := make([]byte, pdbHeaderLen)
	copy(header, "Test Book")
	copy(header[60:], "BOOKMOBI")
	be.PutUint16(header[76:], uint16(len(records)))

	out := bytes.NewBuffer(header)
	offset := pdbHeaderLen + len(records)*pdbRecordEntryLen
	for i, r := range records {
		_ = binary.Write(out, be, uint32(offset))
		_ = binary.Write(out, be, uint32(i))
		offset += len(r)
	}
	for _, r := range records {
		out.Write(r)
	}
	return out.Bytes()
}

func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func TestReadMOBIMetadataFromEXTH(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.azw3")
	mustWriteFile(t, path, string(testMOBI{
		fullName: "Short Name",
		encoding: 65001,
		exth: []exthRecord{
			{exthAuthor, []byte("Ana  Souza")},
			{exthAuthor, []byte("Bo Li")},
			{exthPublisher, []byte("Casa do Código")},
			{exthTitle, []byte("The  Full\nTitle")},
		},
	}.build()))

	md, err := ReadMOBIMetadata(path)
	if err != nil {
		t.Fatalf("ReadMOBIMetadata: %v", err)
	}
	if md.Title != "The Full Title" {
		t.Errorf("Title = %q, want the EXTH 503 title, whitespace collapsed", md.Title)
	}
	if len(md.Authors) != 2 || md.Authors[0] != "Ana Souza" || md.Authors[1] != "Bo Li" {
		t.Errorf("Authors = %q, want both EXTH 100 records", md.Authors)
	}
	if md.Publisher != "Casa do Código" {
		t.Errorf("Publisher = %q", md.Publisher)
	}
}

func TestReadMOBIMetadataFallsBackToFullName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.mobi")
	mustWriteFile(t, path, string(testMOBI{fullName: "Only The Full Name", encoding: 65001, noEXTHFlag: true}.build()))

	md, err := ReadMOBIMetadata(path)
	if err != nil {
		t.Fatalf("ReadMOBIMetadata: %v", err)
	}
	if md.Title != "Only The Full Name" || len(md.Authors) != 0 {
		t.Errorf("got %+v, want the MOBI header's full name and no authors", md)
	}
}

func TestReadMOBIMetadataDecodesWindows1252(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.mobi")
	mustWriteFile(t, path, string(testMOBI{
		fullName: "Caf\xe9",
		encoding: 1252,
		exth:     []exthRecord{{exthAuthor, []byte("Jos\xe9 \x93Z\x94")}},
	}.build()))

	md, err := ReadMOBIMetadata(path)
	if err != nil {
		t.Fatalf("ReadMOBIMetadata: %v", err)
	}
	if md.Title != "Café" || len(md.Authors) != 1 || md.Authors[0] != "José “Z”" {
		t.Errorf("got %+v, want Windows-1252 decoded to UTF-8", md)
	}
}

func TestReadMOBIMetadataRejectsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	truncated := testMOBI{fullName: "x", encoding: 65001}.build()
	cases := map[string][]byte{
		"empty":     {},
		"zip":       []byte("PK\x03\x04 not a mobi at all, but long enough to have a header ................................"),
		"truncated": truncated[:pdbHeaderLen+4],
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".mobi")
			mustWriteFile(t, path, string(data))
			if _, err := ReadMOBIMetadata(path); err == nil {
				t.Error("want an error, got nil")
			}
		})
	}
}

func TestReadMOBIMetadataIgnoresOverlongEXTHRecord(t *testing.T) {
	data := testMOBI{
		fullName: "Kept",
		encoding: 65001,
		exth:     []exthRecord{{exthAuthor, []byte("Someone")}},
	}.build()
	// Corrupt the author record's length so it runs past record 0.
	i := bytes.Index(data, []byte("EXTH")) + 12 + 4
	binary.BigEndian.PutUint32(data[i:], 1<<30)
	path := filepath.Join(t.TempDir(), "book.mobi")
	mustWriteFile(t, path, string(data))

	md, err := ReadMOBIMetadata(path)
	if err != nil {
		t.Fatalf("ReadMOBIMetadata: %v", err)
	}
	if md.Title != "Kept" || len(md.Authors) != 0 {
		t.Errorf("got %+v, want the full name kept and the bad record skipped", md)
	}
}

func TestExtractMOBICover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.mobi")
	mustWriteFile(t, path, string(testMOBI{
		fullName: "Covered",
		encoding: 65001,
		// The cover is the second image (offset 1 from the first).
		exth:   []exthRecord{{exthCoverOffset, u32(1)}},
		images: [][]byte{[]byte("not the cover"), testPNG},
	}.build()))

	data, contentType, err := ExtractMOBICover(path)
	if err != nil {
		t.Fatalf("ExtractMOBICover: %v", err)
	}
	if !bytes.Equal(data, testPNG) || contentType != "image/png" {
		t.Errorf("got %d bytes of %q, want the PNG record", len(data), contentType)
	}
}

func TestExtractMOBICoverMissing(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]testMOBI{
		"no EXTH 201":       {fullName: "x", encoding: 65001, images: [][]byte{testPNG}},
		"points past end":   {fullName: "x", encoding: 65001, exth: []exthRecord{{exthCoverOffset, u32(5)}}, images: [][]byte{testPNG}},
		"not an image":      {fullName: "x", encoding: 65001, exth: []exthRecord{{exthCoverOffset, u32(0)}}, images: [][]byte{[]byte("plain text")}},
		"no-cover sentinel": {fullName: "x", encoding: 65001, exth: []exthRecord{{exthCoverOffset, u32(0xFFFFFFFF)}}, images: [][]byte{testPNG}},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".mobi")
			mustWriteFile(t, path, string(m.build()))
			if _, _, err := ExtractMOBICover(path); err == nil {
				t.Error("want errNoCover, got nil")
			}
		})
	}
}
