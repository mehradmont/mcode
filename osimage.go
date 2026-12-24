package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// A disk that a computer can start from: a GPT partition table and one FAT32
// partition with the kernel in \EFI\BOOT\BOOTX64.EFI and the files of the user.

type fatNode struct {
	name string
	data []byte
	dir  bool
	kids []*fatNode
	at   uint32 // first cluster
}

const sector = 512

// diskFiles reads a folder that becomes the start content of the disk.
func diskFiles(dir string) ([]*fatNode, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*fatNode
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			k, err := diskFiles(p)
			if err != nil {
				return nil, err
			}
			out = append(out, &fatNode{name: e.Name(), dir: true, kids: k})
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, &fatNode{name: e.Name(), data: b})
	}
	return out, nil
}

type fatDisk struct {
	img     []byte // the partition
	spc     int
	fatAt   int
	fatSize int
	dataAt  int
	count   uint32
	next    uint32
	serial  uint32
	when    time.Time
}

func (d *fatDisk) fat(c, v uint32) {
	binary.LittleEndian.PutUint32(d.img[d.fatAt*sector+int(c)*4:], v)
	binary.LittleEndian.PutUint32(d.img[(d.fatAt+d.fatSize)*sector+int(c)*4:], v)
}

func (d *fatDisk) store(b []byte) (uint32, error) {
	size := d.spc * sector
	n := uint32((len(b) + size - 1) / size)
	if n == 0 {
		return 0, nil
	}
	if d.next+n > d.count+2 {
		return 0, fmt.Errorf("the files do not fit on the disk; choose a larger one with --size")
	}
	first := d.next
	copy(d.img[d.dataAt*sector+int(first-2)*size:], b)
	for i := uint32(0); i < n; i++ {
		v := first + i + 1
		if i == n-1 {
			v = 0x0FFFFFFF
		}
		d.fat(first+i, v)
	}
	d.next += n
	return first, nil
}

// shortName83 makes an old style name that is unique in its folder.
func shortName83(name string, used map[string]bool) (string, bool) {
	up := strings.ToUpper(name)
	base, ext := up, ""
	if i := strings.LastIndexByte(up, '.'); i > 0 {
		base, ext = up[:i], up[i+1:]
	}
	clean := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_-$~!#%&{}()@'`^", r) {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	b, e := clean(base), clean(ext)
	exact := b == base && e == ext && len(b) <= 8 && len(e) <= 3 && b != ""
	if len(e) > 3 {
		e = e[:3]
	}
	if exact && !used[b+"."+e] {
		used[b+"."+e] = true
		return fmt.Sprintf("%-8s%-3s", b, e), up == name
	}
	if b == "" {
		b = "FILE"
	}
	for i := 1; ; i++ {
		t := fmt.Sprintf("~%d", i)
		s := b
		if len(s) > 8-len(t) {
			s = s[:8-len(t)]
		}
		if k := s + t + "." + e; !used[k] {
			used[k] = true
			return fmt.Sprintf("%-8s%-3s", s+t, e), false
		}
	}
}

func (d *fatDisk) entry(short string, attr byte, first uint32, size int) []byte {
	e := make([]byte, 32)
	copy(e, short)
	e[11] = attr
	t := uint16(d.when.Hour()<<11 | d.when.Minute()<<5 | d.when.Second()/2)
	day := uint16((d.when.Year()-1980)<<9 | int(d.when.Month())<<5 | d.when.Day())
	le := binary.LittleEndian
	le.PutUint16(e[14:], t)
	le.PutUint16(e[16:], day)
	le.PutUint16(e[18:], day)
	le.PutUint16(e[20:], uint16(first>>16))
	le.PutUint16(e[22:], t)
	le.PutUint16(e[24:], day)
	le.PutUint16(e[26:], uint16(first))
	le.PutUint32(e[28:], uint32(size))
	return e
}

func longEntries(name, short string) []byte {
	var sum byte
	for i := 0; i < 11; i++ {
		sum = (sum>>1 | sum<<7) + short[i]
	}
	u := utf16.Encode([]rune(name))
	n := (len(u) + 12) / 13
	if len(u)%13 != 0 {
		u = append(u, 0)
	}
	for len(u)%13 != 0 {
		u = append(u, 0xFFFF)
	}
	var out []byte
	for i := n; i >= 1; i-- {
		e := make([]byte, 32)
		e[0] = byte(i)
		if i == n {
			e[0] |= 0x40
		}
		e[11], e[13] = 0x0F, sum
		p := u[(i-1)*13:]
		for k, at := range []int{1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30} {
			binary.LittleEndian.PutUint16(e[at:], p[k])
		}
		out = append(out, e...)
	}
	return out
}

// folder writes a folder with everything in it. The folder's own clusters come
// first, because its sub folders point back to it.
func (d *fatDisk) folder(kids []*fatNode, parent uint32, root bool) (uint32, error) {
	sort.Slice(kids, func(i, j int) bool { return strings.ToLower(kids[i].name) < strings.ToLower(kids[j].name) })
	n := 2 + 1
	for _, k := range kids {
		n += 2 + len(utf16.Encode([]rune(k.name)))/13
	}
	at, err := d.store(make([]byte, max(n*32, 1)))
	if err != nil {
		return 0, err
	}
	var b []byte
	if root {
		b = append(b, d.entry("MCODEOS    ", 0x08, 0, 0)...)
	} else {
		b = append(b, d.entry(".          ", 0x10, at, 0)...)
		b = append(b, d.entry("..         ", 0x10, parent, 0)...)
	}
	used := map[string]bool{}
	for _, k := range kids {
		short, exact := shortName83(k.name, used)
		attr := byte(0x20)
		var first uint32
		if k.dir {
			attr = 0x10
			p := at
			if root {
				p = 0
			}
			first, err = d.folder(k.kids, p, false)
		} else {
			first, err = d.store(k.data)
		}
		if err != nil {
			return 0, err
		}
		if root && k.name == "EFI" {
			attr |= 2 // hidden
		}
		if !exact {
			b = append(b, longEntries(k.name, short)...)
		}
		b = append(b, d.entry(short, attr, first, len(k.data))...)
	}
	copy(d.img[d.dataAt*sector+int(at-2)*d.spc*sector:], b)
	return at, nil
}

func buildDisk(files []*fatNode, mb int, seed []byte) ([]byte, error) {
	le := binary.LittleEndian
	sum := sha256.Sum256(append(seed, []byte(time.Now().String())...))
	total := mb * 2048
	start, end := 2048, total-34 // the partition, in sectors
	size := end - start
	spc := 1
	for size/spc > 262144 {
		spc *= 2
	}
	img := make([]byte, total*sector)
	d := &fatDisk{img: img[start*sector : end*sector], spc: spc, fatAt: 32, next: 2, serial: le.Uint32(sum[:]) | 1, when: time.Now()}
	d.fatSize = (size/spc + 2 + 127) / 128
	d.dataAt = d.fatAt + 2*d.fatSize
	d.count = uint32((size - d.dataAt) / spc)
	if d.count < 65525 {
		return nil, fmt.Errorf("the disk must have at least 40 MB")
	}
	b := d.img
	copy(b, "\xEB\x58\x90MCODEOS ")
	le.PutUint16(b[11:], sector)
	b[13] = byte(spc)
	le.PutUint16(b[14:], 32)
	b[16], b[21] = 2, 0xF8
	le.PutUint16(b[24:], 63)
	le.PutUint16(b[26:], 255)
	le.PutUint32(b[28:], uint32(start))
	le.PutUint32(b[32:], uint32(size))
	le.PutUint32(b[36:], uint32(d.fatSize))
	le.PutUint32(b[44:], 2)
	le.PutUint16(b[48:], 1)
	le.PutUint16(b[50:], 6)
	b[64], b[66] = 0x80, 0x29
	le.PutUint32(b[67:], d.serial)
	copy(b[71:], "MCODEOS    FAT32   ")
	b[510], b[511] = 0x55, 0xAA
	copy(b[sector:], "RRaA")
	copy(b[sector+484:], "rrAa")
	b[sector+510], b[sector+511] = 0x55, 0xAA
	d.fat(0, 0x0FFFFFF8)
	d.fat(1, 0x0FFFFFFF)
	if at, err := d.folder(files, 0, true); err != nil || at != 2 {
		return nil, err
	}
	le.PutUint32(b[sector+488:], d.count-(d.next-2))
	le.PutUint32(b[sector+492:], d.next)
	copy(b[6*sector:], b[:2*sector])
	gpt(img, start, end, sum[:])
	return img, nil
}

// gpt writes the partition table, its copy at the end, and the old style table
// that keeps other systems from overwriting the disk.
func gpt(img []byte, start, end int, seed []byte) {
	le := binary.LittleEndian
	total := len(img) / sector
	img[446+4] = 0xEE
	copy(img[446+1:], []byte{0, 2, 0})
	copy(img[446+5:], []byte{0xFF, 0xFF, 0xFF})
	le.PutUint32(img[446+8:], 1)
	le.PutUint32(img[446+12:], uint32(total-1))
	img[510], img[511] = 0x55, 0xAA
	parts := make([]byte, 128*128)
	copy(parts, []byte{0x28, 0x73, 0x2A, 0xC1, 0x1F, 0xF8, 0xD2, 0x11, 0xBA, 0x4B, 0x00, 0xA0, 0xC9, 0x3E, 0xC9, 0x3B}) // EFI system partition
	copy(parts[16:], seed[:16])
	le.PutUint64(parts[32:], uint64(start))
	le.PutUint64(parts[40:], uint64(end-1))
	for i, r := range "Mcode OS" {
		le.PutUint16(parts[56+i*2:], uint16(r))
	}
	head := func(at, other, table int) {
		h := make([]byte, 92)
		copy(h, "EFI PART")
		le.PutUint32(h[8:], 0x10000)
		le.PutUint32(h[12:], 92)
		le.PutUint64(h[24:], uint64(at))
		le.PutUint64(h[32:], uint64(other))
		le.PutUint64(h[40:], 34)
		le.PutUint64(h[48:], uint64(total-34))
		copy(h[56:], seed[16:32])
		le.PutUint64(h[72:], uint64(table))
		le.PutUint32(h[80:], 128)
		le.PutUint32(h[84:], 128)
		le.PutUint32(h[88:], crc32.ChecksumIEEE(parts))
		le.PutUint32(h[16:], crc32.ChecksumIEEE(h))
		copy(img[at*sector:], h)
		copy(img[table*sector:], parts)
	}
	head(1, total-1, 2)
	head(total-1, 1, total-33)
}

// vdi packs a disk for VirtualBox; empty parts take no space.
func vdi(img, seed []byte) []byte {
	le := binary.LittleEndian
	const block = 1 << 20
	n := (len(img) + block - 1) / block
	h := make([]byte, block)
	copy(h, "<<< Oracle VM VirtualBox Disk Image >>>\n")
	le.PutUint32(h[0x40:], 0xBEDA107F)
	le.PutUint32(h[0x44:], 0x00010001)
	le.PutUint32(h[0x48:], 0x190)
	le.PutUint32(h[0x4C:], 1)
	le.PutUint32(h[0x154:], block/2)
	le.PutUint32(h[0x158:], block)
	le.PutUint32(h[0x168:], sector)
	le.PutUint64(h[0x170:], uint64(len(img)))
	le.PutUint32(h[0x178:], block)
	le.PutUint32(h[0x180:], uint32(n))
	s := sha256.Sum256(append([]byte("vdi"), seed...))
	for i, at := range []int{0x188, 0x198} { // version 4 UUIDs
		copy(h[at:at+16], s[i*16:])
		h[at+7] = h[at+7]&0x0F | 0x40
		h[at+8] = h[at+8]&0x3F | 0x80
	}
	out := bytes.NewBuffer(nil)
	zero := make([]byte, block)
	used := 0
	var data [][]byte
	for i := 0; i < n; i++ {
		b := img[i*block : min((i+1)*block, len(img))]
		v := uint32(0xFFFFFFFF)
		if !bytes.Equal(b, zero[:len(b)]) {
			v = uint32(used)
			used++
			data = append(data, b)
		}
		le.PutUint32(h[block/2+i*4:], v)
	}
	le.PutUint32(h[0x184:], uint32(used))
	out.Write(h)
	for _, b := range data {
		out.Write(b)
		out.Write(zero[:block-len(b)])
	}
	return out.Bytes()
}
