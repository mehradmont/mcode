package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"sort"
)

// The manifest asks Windows for modern controls and long file names.
const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><assemblyIdentity version="1.0.0.0" processorArchitecture="amd64" name="Mcode.Program" type="win32"/><dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="amd64" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/><supportedOS Id="{35138b9a-5d96-4fbd-8e2d-a2440225f93a}"/></application></compatibility><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware></windowsSettings></application></assembly>`

type resource struct {
	kind, id int
	data     []byte
}

// iconResources splits an .ico file into its pictures and their directory.
func iconResources(b []byte) ([]resource, error) {
	le := binary.LittleEndian
	if len(b) < 6 || le.Uint16(b[2:]) != 1 {
		return nil, errors.New("this is not an .ico file")
	}
	n := int(le.Uint16(b[4:]))
	if n == 0 || len(b) < 6+16*n {
		return nil, errors.New("the .ico file is damaged")
	}
	var out []resource
	grp := new(bytes.Buffer)
	grp.Write(b[:6])
	for i := 0; i < n; i++ {
		e := b[6+16*i : 22+16*i]
		sz, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		if uint64(off)+uint64(sz) > uint64(len(b)) {
			return nil, errors.New("the .ico file is damaged")
		}
		out = append(out, resource{3, i + 1, b[off : off+sz]})
		grp.Write(e[:12])
		binary.Write(grp, le, uint16(i+1))
	}
	return append(out, resource{14, 1, grp.Bytes()}), nil
}

// writeResources makes a COFF object with a resource section for the linker.
func writeResources(ico, out string) error {
	list := []resource{{24, 1, []byte(manifest)}}
	if ico != "" {
		b, err := os.ReadFile(ico)
		if err != nil {
			return err
		}
		r, err := iconResources(b)
		if err != nil {
			return err
		}
		list = append(list, r...)
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].kind < list[j].kind || list[i].kind == list[j].kind && list[i].id < list[j].id
	})
	le := binary.LittleEndian
	const hdr, ent = 16, 8
	var kinds []int
	count := map[int]int{}
	for _, r := range list {
		if count[r.kind] == 0 {
			kinds = append(kinds, r.kind)
		}
		count[r.kind]++
	}
	// tree: kind -> id -> language -> data
	var w bytes.Buffer
	dir := func(n int) {
		w.Write(make([]byte, 14))
		binary.Write(&w, le, uint16(n))
	}
	put := func(id, at uint32) { binary.Write(&w, le, []uint32{id, at}) }
	ids := hdr + ent*len(kinds)
	langs := ids + hdr*len(kinds) + ent*len(list)
	datas := langs + len(list)*(hdr+ent)
	blob := (datas + 16*len(list) + 7) &^ 7
	dir(len(kinds))
	at := ids
	for _, k := range kinds {
		put(uint32(k), 0x80000000|uint32(at))
		at += hdr + ent*count[k]
	}
	i := 0
	for _, k := range kinds {
		dir(count[k])
		for n := 0; n < count[k]; n++ {
			put(uint32(list[i].id), 0x80000000|uint32(langs+i*(hdr+ent)))
			i++
		}
	}
	for i := range list {
		dir(1)
		put(1033, uint32(datas+i*16))
	}
	var relocs []uint32
	off := blob
	for _, r := range list {
		relocs = append(relocs, uint32(w.Len()))
		binary.Write(&w, le, []uint32{uint32(off), uint32(len(r.data)), 0, 0})
		off += (len(r.data) + 7) &^ 7
	}
	for w.Len() < blob {
		w.WriteByte(0)
	}
	for _, r := range list {
		w.Write(r.data)
		for w.Len()%8 != 0 {
			w.WriteByte(0)
		}
	}
	// COFF file
	var o bytes.Buffer
	raw := 20 + 40
	rel := raw + w.Len()
	sym := rel + 10*len(relocs)
	for _, v := range []any{uint16(0x8664), uint16(1), uint32(0), uint32(sym), uint32(1), uint16(0), uint16(4)} {
		binary.Write(&o, le, v)
	}
	o.WriteString(".rsrc\x00\x00\x00")
	for _, v := range []any{uint32(0), uint32(0), uint32(w.Len()), uint32(raw), uint32(rel), uint32(0), uint16(len(relocs)), uint16(0), uint32(0x40300040)} {
		binary.Write(&o, le, v)
	}
	o.Write(w.Bytes())
	for _, r := range relocs { // IMAGE_REL_AMD64_ADDR32NB against .rsrc
		binary.Write(&o, le, r)
		binary.Write(&o, le, uint32(0))
		binary.Write(&o, le, uint16(3))
	}
	o.WriteString(".rsrc\x00\x00\x00")
	for _, v := range []any{uint32(0), uint16(1), uint16(0), uint8(3), uint8(0)} {
		binary.Write(&o, le, v)
	}
	binary.Write(&o, le, uint32(4))
	return os.WriteFile(out, o.Bytes(), 0o644)
}
