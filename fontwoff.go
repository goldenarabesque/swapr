package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"sort"
)

// woffToSfnt turns a WOFF 1.0 font (the bundled Inter files) back into the
// plain TrueType/OpenType file Windows' font functions read: each table is
// unpacked (zlib) and laid out again behind a standard table directory.
func woffToSfnt(woff []byte) ([]byte, error) {
	be := binary.BigEndian
	if len(woff) < 44 || string(woff[:4]) != "wOFF" {
		return nil, errors.New("not a WOFF font")
	}
	flavor := be.Uint32(woff[4:])
	n := int(be.Uint16(woff[12:]))
	if n == 0 || n > 200 || 44+n*20 > len(woff) {
		return nil, errors.New("bad WOFF table count")
	}
	type table struct {
		tag, checksum uint32
		data          []byte
	}
	tables := make([]table, 0, n)
	for i := 0; i < n; i++ {
		e := woff[44+i*20:]
		tag, off, comp, orig, sum := be.Uint32(e), be.Uint32(e[4:]), be.Uint32(e[8:]), be.Uint32(e[12:]), be.Uint32(e[16:])
		if orig > 32<<20 || comp > orig || uint64(off)+uint64(comp) > uint64(len(woff)) {
			return nil, errors.New("bad WOFF table")
		}
		raw := woff[off : off+comp]
		data := raw
		if comp < orig {
			r, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				return nil, err
			}
			data, err = io.ReadAll(io.LimitReader(r, int64(orig)+1))
			r.Close()
			if err != nil {
				return nil, err
			}
		}
		if uint32(len(data)) != orig {
			return nil, errors.New("WOFF table size mismatch")
		}
		tables = append(tables, table{tag, sum, data})
	}
	sort.Slice(tables, func(a, b int) bool { return tables[a].tag < tables[b].tag })

	pow, sel := 1, 0
	for pow*2 <= n {
		pow, sel = pow*2, sel+1
	}
	var out bytes.Buffer
	head := make([]byte, 12+16*n)
	be.PutUint32(head, flavor)
	be.PutUint16(head[4:], uint16(n))
	be.PutUint16(head[6:], uint16(pow*16))
	be.PutUint16(head[8:], uint16(sel))
	be.PutUint16(head[10:], uint16(n*16-pow*16))
	offset := uint32(len(head))
	for i, t := range tables {
		rec := head[12+16*i:]
		be.PutUint32(rec, t.tag)
		be.PutUint32(rec[4:], t.checksum)
		be.PutUint32(rec[8:], offset)
		be.PutUint32(rec[12:], uint32(len(t.data)))
		offset += (uint32(len(t.data)) + 3) &^ 3
	}
	out.Write(head)
	for _, t := range tables {
		out.Write(t.data)
		out.Write(make([]byte, (4-len(t.data)%4)%4))
	}
	return out.Bytes(), nil
}
