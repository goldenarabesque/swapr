// Command mkwinres writes rsrc_windows_amd64.syso: the Windows resources
// (icon, version information and application manifest) that the Go linker
// embeds automatically into Swapr.exe.
//
// Standard library only, so anyone can audit and regenerate it:
//
//	go run ./tools/mkwinres -version 1.0.2
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24

	langEnUS = 0x0409
)

type resource struct {
	typ, id uint32
	data    []byte
}

func main() {
	icoPath := flag.String("ico", "assets/swapr.ico", "icon file")
	out := flag.String("out", "rsrc_windows_amd64.syso", "output object file")
	ver := flag.String("version", "1.0.0", "version, e.g. 1.0.2 or v1.0.2")
	flag.Parse()

	nums, err := parseVersion(*ver)
	if err != nil {
		fail(err)
	}
	ico, err := os.ReadFile(*icoPath)
	if err != nil {
		fail(err)
	}
	res, err := iconResources(ico)
	if err != nil {
		fail(fmt.Errorf("%s: %w", *icoPath, err))
	}
	res = append(res,
		resource{rtVersion, 1, versionInfo(nums)},
		resource{rtManifest, 1, []byte(manifest(nums))},
	)
	if err := os.WriteFile(*out, buildCOFF(res), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("%s: %d resources, version %d.%d.%d.%d\n", *out, len(res), nums[0], nums[1], nums[2], nums[3])
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mkwinres:", err)
	os.Exit(1)
}

// parseVersion accepts "v1.2.3", "1.2.3" or "1.2.3.4"; anything after a "-"
// (such as "-rc1") is ignored.
func parseVersion(s string) ([4]uint16, error) {
	var v [4]uint16
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return v, fmt.Errorf("invalid version %q", s)
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return v, fmt.Errorf("invalid version %q", s)
		}
		v[i] = uint16(n)
	}
	return v, nil
}

// iconResources splits an .ico file into one RT_ICON per image plus the
// RT_GROUP_ICON directory that references them.
func iconResources(ico []byte) ([]resource, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[0:]) != 0 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, errors.New("not an .ico file")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:]))
	if count == 0 || len(ico) < 6+16*count {
		return nil, errors.New("truncated .ico header")
	}
	var group bytes.Buffer
	binary.Write(&group, binary.LittleEndian, [3]uint16{0, 1, uint16(count)})
	var res []resource
	for i := 0; i < count; i++ {
		e := ico[6+16*i : 6+16*(i+1)]
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		if uint64(off)+uint64(size) > uint64(len(ico)) {
			return nil, fmt.Errorf("image %d out of bounds", i)
		}
		id := uint16(i + 1)
		group.Write(e[0:8]) // width, height, colors, reserved, planes, bit count
		binary.Write(&group, binary.LittleEndian, size)
		binary.Write(&group, binary.LittleEndian, id)
		res = append(res, resource{rtIcon, uint32(id), ico[off : off+size]})
	}
	return append(res, resource{rtGroupIcon, 1, group.Bytes()}), nil
}

// ---------------------------------------------------------------- version

type vblock struct {
	buf    *bytes.Buffer
	starts []int
}

func (b *vblock) align() {
	for b.buf.Len()%4 != 0 {
		b.buf.WriteByte(0)
	}
}

func (b *vblock) wstr(s string) {
	for _, r := range utf16.Encode([]rune(s)) {
		binary.Write(b.buf, binary.LittleEndian, r)
	}
	binary.Write(b.buf, binary.LittleEndian, uint16(0))
}

// open starts a block: wLength (patched by close), wValueLength, wType, key.
func (b *vblock) open(key string, valueLen, typ uint16) {
	b.align()
	b.starts = append(b.starts, b.buf.Len())
	binary.Write(b.buf, binary.LittleEndian, [3]uint16{0, valueLen, typ})
	b.wstr(key)
	b.align()
}

func (b *vblock) close() {
	start := b.starts[len(b.starts)-1]
	b.starts = b.starts[:len(b.starts)-1]
	binary.LittleEndian.PutUint16(b.buf.Bytes()[start:], uint16(b.buf.Len()-start))
}

func versionInfo(v [4]uint16) []byte {
	ms := uint32(v[0])<<16 | uint32(v[1])
	ls := uint32(v[2])<<16 | uint32(v[3])
	dotted := fmt.Sprintf("%d.%d.%d.%d", v[0], v[1], v[2], v[3])
	strs := [][2]string{
		{"Comments", "https://github.com/goldenarabesque/swapr"},
		{"CompanyName", "goldenarabesque"},
		{"FileDescription", "Swapr - Account Switcher"},
		{"FileVersion", dotted},
		{"InternalName", "Swapr"},
		{"LegalCopyright", "Copyright (c) 2026 Swapr contributors. MIT License."},
		{"OriginalFilename", "Swapr.exe"},
		{"ProductName", "Swapr"},
		{"ProductVersion", dotted},
	}

	b := &vblock{buf: &bytes.Buffer{}}
	b.open("VS_VERSION_INFO", 52, 0)
	binary.Write(b.buf, binary.LittleEndian, [13]uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version
		ms, ls, ms, ls, // file version, product version
		0x3F, 0, // flags mask, flags
		0x00040004, 1, 0, // VOS_NT_WINDOWS32, VFT_APP, subtype
		0, 0, // date
	})
	b.open("StringFileInfo", 0, 1)
	b.open("040904B0", 0, 1) // en-US, Unicode
	for _, kv := range strs {
		b.open(kv[0], uint16(len(utf16.Encode([]rune(kv[1])))+1), 1)
		b.wstr(kv[1])
		b.close()
	}
	b.close()
	b.close()
	b.open("VarFileInfo", 0, 1)
	b.open("Translation", 4, 0)
	binary.Write(b.buf, binary.LittleEndian, [2]uint16{langEnUS, 1200})
	b.close()
	b.close()
	b.close()
	return b.buf.Bytes()
}

func manifest(v [4]uint16) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="goldenarabesque.Swapr" version="%d.%d.%d.%d" processorArchitecture="amd64"/>
  <description>Swapr</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
      <supportedOS Id="{1f676c76-80e1-4239-95bb-83d0f6d0da78}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
`, v[0], v[1], v[2], v[3])
}

// ------------------------------------------------------------------- COFF

// buildCOFF lays out a COFF object with a single .rsrc section: the
// type/id/language directory tree, the data entries, then the raw data.
// Each data entry's OffsetToData gets an ADDR32NB relocation against the
// section symbol so the linker turns it into an image RVA.
func buildCOFF(res []resource) []byte {
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	type group struct {
		typ   uint32
		items []resource
	}
	var groups []group
	for _, r := range res {
		if len(groups) == 0 || groups[len(groups)-1].typ != r.typ {
			groups = append(groups, group{typ: r.typ})
		}
		g := &groups[len(groups)-1]
		g.items = append(g.items, r)
	}

	// Offsets inside the section.
	const dirHdr, dirEnt, dataEnt = 16, 8, 16
	pos := dirHdr + dirEnt*len(groups)
	typeDir := make([]int, len(groups))
	for i, g := range groups {
		typeDir[i] = pos
		pos += dirHdr + dirEnt*len(g.items)
	}
	var langDir []int
	for _, g := range groups {
		for range g.items {
			langDir = append(langDir, pos)
			pos += dirHdr + dirEnt
		}
	}
	dataEntry := make([]int, len(res))
	for i := range res {
		dataEntry[i] = pos
		pos += dataEnt
	}
	blob := make([]int, len(res))
	for i := range res {
		blob[i] = pos
		pos += (len(res[i].data) + 7) &^ 7
	}
	secSize := pos

	sec := make([]byte, secSize)
	le := binary.LittleEndian
	dirHeader := func(at, ids int) { le.PutUint16(sec[at+14:], uint16(ids)) }
	const subdir = 1 << 31

	dirHeader(0, len(groups))
	leaf := 0
	for i, g := range groups {
		le.PutUint32(sec[dirHdr+dirEnt*i:], g.typ)
		le.PutUint32(sec[dirHdr+dirEnt*i+4:], subdir|uint32(typeDir[i]))
		dirHeader(typeDir[i], len(g.items))
		for j, r := range g.items {
			at := typeDir[i] + dirHdr + dirEnt*j
			le.PutUint32(sec[at:], r.id)
			le.PutUint32(sec[at+4:], subdir|uint32(langDir[leaf]))
			dirHeader(langDir[leaf], 1)
			le.PutUint32(sec[langDir[leaf]+dirHdr:], langEnUS)
			le.PutUint32(sec[langDir[leaf]+dirHdr+4:], uint32(dataEntry[leaf]))
			leaf++
		}
	}
	for i, r := range res {
		le.PutUint32(sec[dataEntry[i]:], uint32(blob[i]))
		le.PutUint32(sec[dataEntry[i]+4:], uint32(len(r.data)))
		copy(sec[blob[i]:], r.data)
	}

	const fileHdr, secHdr = 20, 40
	rawPtr := fileHdr + secHdr
	relPtr := rawPtr + secSize
	symPtr := relPtr + 10*len(res)

	var out bytes.Buffer
	w := func(v any) { binary.Write(&out, le, v) }
	// IMAGE_FILE_HEADER
	w(uint16(0x8664)) // AMD64
	w(uint16(1))      // sections
	w(uint32(0))      // timestamp
	w(uint32(symPtr)) // symbol table
	w(uint32(1))      // symbols
	w(uint16(0))      // optional header size
	w(uint16(0x0004)) // IMAGE_FILE_LINE_NUMS_STRIPPED
	// IMAGE_SECTION_HEADER
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))          // virtual size
	w(uint32(0))          // virtual address
	w(uint32(secSize))    // raw size
	w(uint32(rawPtr))     // raw pointer
	w(uint32(relPtr))     // relocations
	w(uint32(0))          // line numbers
	w(uint16(len(res)))   // relocation count
	w(uint16(0))          // line number count
	w(uint32(0x40000040)) // INITIALIZED_DATA | MEM_READ
	out.Write(sec)
	for i := range res { // IMAGE_RELOCATION
		w(uint32(dataEntry[i]))
		w(uint32(0))      // symbol .rsrc
		w(uint16(0x0003)) // IMAGE_REL_AMD64_ADDR32NB
	}
	// symbol .rsrc (static, section 1)
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))
	w(uint16(1))
	w(uint16(0))
	w(uint8(3))
	w(uint8(0))
	w(uint32(4)) // empty string table
	return out.Bytes()
}
