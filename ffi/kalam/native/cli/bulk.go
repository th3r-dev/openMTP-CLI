package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"time"
	"unicode/utf16"

	"github.com/ganeshrvel/go-mtpfs/mtp"
)

const (
	allObjects   = 0xFFFFFFFF
	bulkTimeout  = 180000
	maxDepth     = 256
	mtpTime      = "20060102T150405"
	objectHeader = 8
)

type object struct {
	name, modified  string
	parent, storage uint32
	size            int64
	folder          bool
}

var errBadReply = errors.New("the phone sent a reply omtp cannot read")

var properties = []struct {
	label string
	code  uint32
	set   func(o *object, number uint64, text string)
}{
	{"names", mtp.OPC_ObjectFileName, func(o *object, _ uint64, text string) { o.name = text }},
	{"folders", mtp.OPC_ParentObject, func(o *object, number uint64, _ string) { o.parent = uint32(number) }},
	{"types", mtp.OPC_ObjectFormat, func(o *object, number uint64, _ string) { o.folder = number == mtp.OFC_Association }},
	{"dates", mtp.OPC_DateModified, func(o *object, _ uint64, text string) { o.modified = text }},
	{"sizes", mtp.OPC_ObjectSize, func(o *object, number uint64, _ string) { o.size = int64(number) }},
	{"storages", mtp.OPC_StorageID, func(o *object, number uint64, _ string) { o.storage = uint32(number) }},
}

func decodeProperties(data []byte, apply func(handle uint32, number uint64, text string)) error {
	take := func(n int) []byte {
		if len(data) < n {
			return nil
		}

		head := data[:n]
		data = data[n:]

		return head
	}

	count := take(4)
	if count == nil {
		return errBadReply
	}

	widths := map[uint16]int{mtp.DTC_UINT16: 2, mtp.DTC_UINT32: 4, mtp.DTC_UINT64: 8}

	for left := binary.LittleEndian.Uint32(count); left > 0; left-- {
		head := take(objectHeader)
		if head == nil {
			return errBadReply
		}

		handle, kind := binary.LittleEndian.Uint32(head), binary.LittleEndian.Uint16(head[6:])

		if kind == mtp.DTC_STR {
			length := take(1)
			if length == nil {
				return errBadReply
			}

			raw := take(2 * int(length[0]))
			if raw == nil {
				return errBadReply
			}

			var units []uint16
			for i := 0; i < len(raw); i += 2 {
				if unit := binary.LittleEndian.Uint16(raw[i:]); unit != 0 {
					units = append(units, unit)
				}
			}

			apply(handle, 0, string(utf16.Decode(units)))

			continue
		}

		raw := take(widths[kind])
		if widths[kind] == 0 || raw == nil {
			return errBadReply
		}

		var wide [8]byte

		copy(wide[:], raw)
		apply(handle, binary.LittleEndian.Uint64(wide[:]), "")
	}

	return nil
}

func tree(objects map[uint32]*object, sid uint32) []entry {
	paths := map[uint32]string{}

	var pathOf func(handle uint32, depth int) (string, bool)

	pathOf = func(handle uint32, depth int) (string, bool) {
		if handle == 0 || handle == allObjects {
			return "", true
		}

		if path, known := paths[handle]; known {
			return path, true
		}

		o := objects[handle]
		if o == nil || depth > maxDepth {
			return "", false
		}

		parent, ok := pathOf(o.parent, depth+1)
		if !ok {
			return "", false
		}

		paths[handle] = parent + "/" + o.name

		return paths[handle], true
	}

	var entries []entry

	for handle, o := range objects {
		if sid != 0 && o.storage != sid {
			continue
		}

		path, ok := pathOf(handle, 0)
		if !ok || handle == 0 {
			continue
		}

		var modified time.Time
		if len(o.modified) >= len(mtpTime) {
			modified, _ = time.Parse(mtpTime, o.modified[:len(mtpTime)])
		}

		entries = append(entries, entry{handle, o.name, path, o.size, o.folder, modified})
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })

	return entries
}

func (p mtpPhone) bulk(sid uint32, step func(string)) ([]entry, error) {
	storages, err := p.Storages()
	if err != nil {
		return nil, err
	}

	wanted := properties
	if len(storages) < 2 {
		wanted, sid = properties[:len(properties)-1], 0
	}

	previous := p.dev.Timeout
	p.dev.Timeout = bulkTimeout

	defer func() { p.dev.Timeout = previous }()

	objects := map[uint32]*object{}

	for i, property := range wanted {
		step(fmt.Sprintf("%s (%d of %d)", property.label, i+1, len(wanted)))

		var request, reply mtp.Container

		var data bytes.Buffer

		request.Code = mtp.OC_MTP_GetObjPropList
		request.Param = []uint32{allObjects, 0, property.code, 0, 0}

		if err := p.dev.RunTransaction(&request, &reply, &data, nil, 0, mtp.EmptyProgressFunc); err != nil {
			return nil, err
		}

		err := decodeProperties(data.Bytes(), func(handle uint32, number uint64, text string) {
			if objects[handle] == nil {
				objects[handle] = &object{}
			}

			property.set(objects[handle], number, text)
		})
		if err != nil {
			return nil, err
		}
	}

	if len(objects) == 0 {
		return nil, errBadReply
	}

	return tree(objects, sid), nil
}

func (p mtpPhone) Snapshot(sid uint32, step func(string)) ([]entry, error) {
	if entries, err := p.bulk(sid, step); err == nil {
		return entries, nil
	}

	step("one item at a time, which takes several minutes")

	return p.List(sid, root, true)
}
