// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package documents

import (
	"encoding/binary"
	"maps"
	"math/bits"
	"slices"
	"sync"
	"testing"
)

// The service reads every font, catalog and stamp when it is made, which
// takes a moment, so the tests share one.
var shared = sync.OnceValues(New)

func service(t *testing.T) *Service {
	t.Helper()
	s, err := shared()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// be is big-endian bytes, as a font's tables are written, built a value at a
// time: what the tests make the tables of a font with.
type be []byte

func (b be) u16(vs ...int) be {
	for _, v := range vs {
		b = binary.BigEndian.AppendUint16(b, uint16(v)) //nolint:gosec // test tables hold sixteen-bit values
	}
	return b
}

func (b be) u32(v int) be { return binary.BigEndian.AppendUint32(b, uint32(v)) } //nolint:gosec // as above

func (b be) tag(s string) be { return append(b, s...) }

func (b be) raw(p []byte) be { return append(b, p...) }

// woffOf packs tables as a WOFF 1.0 file, each stored as it is.
func woffOf(tables map[string][]byte) []byte {
	tags := slices.Sorted(maps.Keys(tables))
	head := be{}.tag("wOFF").u32(0x00010000).u32(0).u16(len(tags), 0).u32(0).u16(1, 0).u32(0).u32(0).u32(0).u32(0).u32(0)
	at := len(head) + 20*len(tags)
	var dir, data be
	for _, tag := range tags {
		t := tables[tag]
		dir = dir.tag(tag).u32(at + len(data)).u32(len(t)).u32(len(t)).u32(0)
		data = data.raw(t)
		data = append(data, make([]byte, -len(t)&3)...)
	}
	return append(append(head, dir...), data...)
}

// A layout table (GSUB or GPOS) for a test: lookups, each of a kind and its
// subtables as bytes, and features, each the lookups it uses.
type testLookup struct {
	kind int
	subs [][]byte
}

type testFeature struct {
	tag     string
	lookups []int
}

// layoutTable is a GSUB or GPOS table with one script, whose default
// language system uses every feature (the one at index required, when it is
// not -1, as its required feature and not among the rest), the features,
// and the lookups.
func layoutTable(script string, required int, features []testFeature, lookups []testLookup) []byte {
	var listed []int
	for i := range features {
		if i != required {
			listed = append(listed, i)
		}
	}
	langSys := be{}.u16(0, required&0xFFFF, len(listed)).u16(listed...)
	scripts := be{}.u16(1).tag(script).u16(8).u16(4, 0).raw(langSys)

	featureList := be{}.u16(len(features))
	var tables be
	at := 2 + 6*len(features)
	for _, f := range features {
		featureList = featureList.tag(f.tag).u16(at + len(tables))
		tables = tables.u16(0, len(f.lookups)).u16(f.lookups...)
	}
	featureList = featureList.raw(tables)

	lookupList := be{}.u16(len(lookups))
	var bodies be
	at = 2 + 2*len(lookups)
	for _, l := range lookups {
		lookupList = lookupList.u16(at + len(bodies))
		lookup := be{}.u16(l.kind, 0, len(l.subs))
		var subs be
		subAt := 6 + 2*len(l.subs)
		for _, s := range l.subs {
			lookup = lookup.u16(subAt + len(subs))
			subs = subs.raw(s)
		}
		bodies = bodies.raw(lookup.raw(subs))
	}
	lookupList = lookupList.raw(bodies)

	head := be{}.u16(1, 0)
	head = head.u16(10, 10+len(scripts), 10+len(scripts)+len(featureList))
	return head.raw(scripts).raw(featureList).raw(lookupList)
}

// cov1 is a coverage table listing glyphs (format 1), and cov2 one of
// ranges, each its first glyph, its last and the index of the first
// (format 2).
func cov1(glyphs ...int) []byte { return be{}.u16(1, len(glyphs)).u16(glyphs...) }

func cov2(ranges ...[3]int) []byte {
	b := be{}.u16(2, len(ranges))
	for _, r := range ranges {
		b = b.u16(r[0], r[1], r[2])
	}
	return b
}

// classDef1 is a class definition giving glyphs from start on their classes
// in turn (format 1), and classDef2 one of ranges, each its first glyph, its
// last and their class (format 2).
func classDef1(start int, classes ...int) []byte {
	return be{}.u16(1, start, len(classes)).u16(classes...)
}

func classDef2(ranges ...[3]int) []byte {
	b := be{}.u16(2, len(ranges))
	for _, r := range ranges {
		b = b.u16(r[0], r[1], r[2])
	}
	return b
}

// ext is an extension subtable holding sub, a subtable of kind.
func ext(kind int, sub []byte) []byte { return be{}.u16(1, kind).u32(8).raw(sub) }

// single1 is a single substitution adding delta to each glyph of cov
// (format 1); single2 one putting each of to in place of the glyph of cov
// at the same index (format 2).
func single1(cov []byte, delta int) []byte { return be{}.u16(1, 6, delta&0xFFFF).raw(cov) }

func single2(cov []byte, to ...int) []byte {
	return be{}.u16(2, 6+2*len(to), len(to)).u16(to...).raw(cov)
}

// pair1 is a pair adjustment of pairs (format 1) whose first glyphs are
// firsts, in coverage order, each with its pair set: records of the second
// glyph and then the first glyph's values in valueFormat (the second's has
// none).
func pair1(valueFormat int, firsts []int, sets [][][]int) []byte {
	head := be{}.u16(1, 0, valueFormat, 0, len(sets))
	at := len(head) + 2*len(sets)
	var body be
	for _, set := range sets {
		head = head.u16(at + len(body))
		body = body.u16(len(set))
		for _, rec := range set {
			body = body.u16(rec...)
		}
	}
	covAt := at + len(body)
	head[2], head[3] = byte(covAt>>8), byte(covAt)
	return head.raw(body).raw(cov1(firsts...))
}

// pair2 is a pair adjustment of classes (format 2): the first glyphs it
// covers, the two class definitions, and the first glyph's values in
// valueFormat for each pair of classes, the first class's row by row.
func pair2(valueFormat int, cov, first, second []byte, class1, class2 int, values []int) []byte {
	if len(values) != class1*class2*bits.OnesCount(uint(valueFormat)) {
		panic("pair2: the values do not fill the classes")
	}
	headLen := 16 + 2*len(values)
	head := be{}.u16(2, headLen, valueFormat, 0, headLen+len(cov), headLen+len(cov)+len(first), class1, class2)
	for _, v := range values {
		head = head.u16(v & 0xFFFF)
	}
	return head.raw(cov).raw(first).raw(second)
}

// chain3 is a chaining context rule in coverage format (3): the coverage of
// each glyph looked back over (the nearest first), of the input and of each
// looked ahead over, then the substitutions, each the input's index and the
// lookup called.
func chain3(back, input, ahead [][]byte, calls ...[2]int) []byte {
	head := be{}.u16(3)
	headLen := 2 + 2 + 2*len(back) + 2 + 2*len(input) + 2 + 2*len(ahead) + 2 + 4*len(calls)
	var covs be
	for _, list := range [][][]byte{back, input, ahead} {
		head = head.u16(len(list))
		for _, c := range list {
			head = head.u16(headLen + len(covs))
			covs = covs.raw(c)
		}
	}
	head = head.u16(len(calls))
	for _, c := range calls {
		head = head.u16(c[0], c[1])
	}
	return head.raw(covs)
}
