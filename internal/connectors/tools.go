package connectors

import (
	"bytes"
	"slices"
)

// merged is what a reading of a server's tools makes of the kept ones: the tools to keep, in order, and the names of
// the tools it added, changed and removed.
type merged struct {
	kept                 []Tool
	added, changed, gone []string
}

// merge returns the tools read, in their order, merged with the tools kept before. A tool whose description and
// schema are unchanged keeps its state, a changed tool that is off stays off, and a new or other changed one takes
// the state it was read with. A tool that is off and not read stays, after the others, in its order: a tool turned
// off is never removed, and never named gone.
func merge(before, read []Tool) merged {
	var m merged
	for _, t := range read {
		j := slices.IndexFunc(before, func(b Tool) bool { return b.Name == t.Name })
		switch {
		case j < 0:
			m.added = append(m.added, t.Name)
		case before[j].Description != t.Description || !bytes.Equal(before[j].InputSchema, t.InputSchema):
			m.changed = append(m.changed, t.Name)
			if before[j].State == Off {
				t.State = Off
			}
		default:
			t.State = before[j].State
		}
		m.kept = append(m.kept, t)
	}
	for _, b := range before {
		if slices.ContainsFunc(read, func(t Tool) bool { return t.Name == b.Name }) {
			continue
		}
		if b.State == Off {
			b.Position = len(m.kept)
			m.kept = append(m.kept, b)
			continue
		}
		m.gone = append(m.gone, b.Name)
	}
	return m
}
