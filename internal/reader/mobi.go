package reader

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// MOBI and AZW3 (KF8) are both Palm Database (PDB) files: a header, a table
// of record offsets, then the records. Record 0 holds the PalmDOC header,
// the MOBI header and — when flagged — an EXTH block of tagged metadata
// (author, publisher, cover). That's all the Shelf needs: the text itself
// is rendered by foliate-js in the browser (ADR-0005).
//
// Offsets below are from the MobileRead wiki's MOBI format description.
// Everything is read through bounds-checked slices: these are files the
// user downloaded, but a truncated or odd one must fail cleanly, not panic.
const (
	pdbHeaderLen      = 78
	pdbNumRecordsAt   = 76
	pdbRecordEntryLen = 8

	// Within record 0.
	mobiMagicAt          = 16
	mobiHeaderLenAt      = 20
	mobiTextEncodingAt   = 28
	mobiFullNameOffsetAt = 84
	mobiFullNameLenAt    = 88
	mobiFirstImageAt     = 108
	mobiEXTHFlagsAt      = 128
	mobiEXTHFlagPresent  = 0x40
	mobiEncodingUTF8     = 65001

	exthAuthor      = 100
	exthPublisher   = 101
	exthCoverOffset = 201
	exthTitle       = 503

	// No sane book needs more than this for record 0 or a cover image.
	maxMOBIRecordBytes = 20 << 20
)

var errNotMOBI = errors.New("not a MOBI/AZW3 file")

// mobiInfo is what info extracts from record 0.
type mobiInfo struct {
	Metadata
	// coverRecord is the PDB record index of the cover image, or -1.
	coverRecord int
}

// mobiFile gives bounds-checked access to a PDB's records.
type mobiFile struct {
	r       io.ReaderAt
	size    int64
	offsets []uint32
}

func openMOBI(r io.ReaderAt, size int64) (*mobiFile, error) {
	if size < pdbHeaderLen {
		return nil, errNotMOBI
	}
	header := make([]byte, pdbHeaderLen)
	if _, err := r.ReadAt(header, 0); err != nil {
		return nil, errNotMOBI
	}
	if string(header[60:68]) != "BOOKMOBI" {
		return nil, errNotMOBI
	}
	n := int(binary.BigEndian.Uint16(header[pdbNumRecordsAt:]))
	if n == 0 {
		return nil, errNotMOBI
	}
	table := make([]byte, n*pdbRecordEntryLen)
	if _, err := r.ReadAt(table, pdbHeaderLen); err != nil {
		return nil, errNotMOBI
	}
	offsets := make([]uint32, n)
	for i := range offsets {
		offsets[i] = binary.BigEndian.Uint32(table[i*pdbRecordEntryLen:])
	}
	return &mobiFile{r: r, size: size, offsets: offsets}, nil
}

// record returns record i's bytes: from its offset to the next record's
// (or the end of the file, for the last one).
func (m *mobiFile) record(i int) ([]byte, error) {
	if i < 0 || i >= len(m.offsets) {
		return nil, fmt.Errorf("record %d out of range", i)
	}
	start := int64(m.offsets[i])
	end := m.size
	if i+1 < len(m.offsets) {
		end = int64(m.offsets[i+1])
	}
	if start > end || end > m.size || end-start > maxMOBIRecordBytes {
		return nil, fmt.Errorf("record %d has invalid bounds", i)
	}
	buf := make([]byte, end-start)
	if _, err := m.r.ReadAt(buf, start); err != nil {
		return nil, fmt.Errorf("reading record %d: %w", i, err)
	}
	return buf, nil
}

func be32(b []byte, at int) (uint32, bool) {
	if at < 0 || at+4 > len(b) {
		return 0, false
	}
	return binary.BigEndian.Uint32(b[at:]), true
}

// info parses record 0's MOBI header and EXTH block.
func (m *mobiFile) info() (mobiInfo, error) {
	info := mobiInfo{coverRecord: -1}
	rec0, err := m.record(0)
	if err != nil {
		return info, err
	}
	if len(rec0) < mobiMagicAt+4 || string(rec0[mobiMagicAt:mobiMagicAt+4]) != "MOBI" {
		return info, errNotMOBI
	}
	encoding, _ := be32(rec0, mobiTextEncodingAt)
	decode := func(b []byte) string { return decodeMOBIText(b, encoding) }

	if off, ok := be32(rec0, mobiFullNameOffsetAt); ok {
		if n, ok := be32(rec0, mobiFullNameLenAt); ok && int64(off)+int64(n) <= int64(len(rec0)) {
			info.Title = cleanText(decode(rec0[off : off+n]))
		}
	}

	headerLen, _ := be32(rec0, mobiHeaderLenAt)
	flags, _ := be32(rec0, mobiEXTHFlagsAt)
	firstImage, hasFirstImage := be32(rec0, mobiFirstImageAt)
	if flags&mobiEXTHFlagPresent == 0 {
		return info, nil
	}

	exth := mobiMagicAt + int(headerLen)
	if exth < 0 || exth+12 > len(rec0) || string(rec0[exth:exth+4]) != "EXTH" {
		return info, nil // flagged but missing: keep what the MOBI header gave
	}
	count, _ := be32(rec0, exth+8)
	pos := exth + 12
	for i := uint32(0); i < count; i++ {
		typ, ok1 := be32(rec0, pos)
		length, ok2 := be32(rec0, pos+4)
		if !ok1 || !ok2 || length < 8 || int64(pos)+int64(length) > int64(len(rec0)) {
			break
		}
		data := rec0[pos+8 : pos+int(length)]
		switch typ {
		case exthAuthor:
			if a := cleanText(decode(data)); a != "" {
				info.Authors = append(info.Authors, a)
			}
		case exthPublisher:
			info.Publisher = cleanText(decode(data))
		case exthTitle:
			if t := cleanText(decode(data)); t != "" {
				info.Title = t
			}
		case exthCoverOffset:
			if off, ok := be32(data, 0); ok && hasFirstImage && off != 0xFFFFFFFF {
				info.coverRecord = int(firstImage) + int(off)
			}
		}
		pos += int(length)
	}
	return info, nil
}

// decodeMOBIText turns header text into UTF-8. MOBI declares either UTF-8
// (65001) or Windows-1252 (1252); anything else is treated as 1252, the
// format's original default.
func decodeMOBIText(b []byte, encoding uint32) string {
	b = bytes.TrimRight(b, "\x00")
	if encoding == mobiEncodingUTF8 && utf8.Valid(b) {
		return string(b)
	}
	s, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		return ""
	}
	return string(s)
}

// ReadMOBIMetadata returns a MOBI/AZW3 file's title, authors and publisher.
func ReadMOBIMetadata(bookPath string) (Metadata, error) {
	f, _, info, err := openMOBIPath(bookPath)
	if err != nil {
		return Metadata{}, err
	}
	defer f.Close()
	return info.Metadata, nil
}

// ExtractMOBICover returns the cover image an EXTH 201 record points at.
func ExtractMOBICover(bookPath string) (data []byte, contentType string, err error) {
	f, m, info, err := openMOBIPath(bookPath)
	if err != nil {
		return nil, "", errNoCover
	}
	defer f.Close()
	if info.coverRecord < 0 {
		return nil, "", errNoCover
	}
	raw, err := m.record(info.coverRecord)
	if err != nil || len(raw) == 0 {
		return nil, "", errNoCover
	}
	contentType = http.DetectContentType(raw)
	if !strings.HasPrefix(contentType, "image/") {
		return nil, "", errNoCover
	}
	return raw, contentType, nil
}

// openMOBIPath opens bookPath and parses its record 0. On success the
// caller owns (and must close) the returned file.
func openMOBIPath(bookPath string) (*os.File, *mobiFile, mobiInfo, error) {
	f, err := os.Open(bookPath)
	if err != nil {
		return nil, nil, mobiInfo{}, err
	}
	st, err := f.Stat()
	if err == nil {
		var m *mobiFile
		if m, err = openMOBI(f, st.Size()); err == nil {
			var info mobiInfo
			if info, err = m.info(); err == nil {
				return f, m, info, nil
			}
		}
	}
	f.Close()
	return nil, nil, mobiInfo{}, err
}
