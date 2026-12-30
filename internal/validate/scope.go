package validate

import (
	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/model"
)

// scope is a rule's expr.Scope: slot i is one stream the rule reads. A plain or window rule reads one
// stream, slot 0. A pattern rule has a slot per step and per absence, in element order; inside an element's filter
// a bare name is that element's stream, and capture.attr names a capture's. In a pattern select only capture.attr
// resolves (bare is -1).
type scope struct {
	c        *checker
	slots    []*model.Stream
	captures map[string]int
	order    []string // capture names in declaration order: the first step's comes first
	steps    []string // slot i's step name; "" for an absence
	bare     int
	// ambiguous: two steps share a name (E-PAT-006), so the name does not say which step it means.
	ambiguous bool
}

func (c *checker) scopeOf(r *model.Rule) *scope {
	s := &scope{c: c, captures: map[string]int{}, bare: 0}
	if r.Body.Kind != model.BodyPattern {
		s.slots = []*model.Stream{c.streams[sources(r)[0].Stream]}
		return s
	}
	for _, el := range r.Body.Pattern.Elements {
		for _, st := range el.Steps {
			if _, dup := s.captures[st.Name]; dup {
				s.ambiguous = true
			} else {
				s.captures[st.Name] = len(s.slots)
				s.order = append(s.order, st.Name)
			}
			s.slots = append(s.slots, c.streams[st.Source.Stream])
			s.steps = append(s.steps, st.Name)
		}
		if el.Kind == model.ElemAbsence {
			s.slots = append(s.slots, c.streams[el.Absence.Stream])
			s.steps = append(s.steps, "")
		}
	}
	return s
}

// at gives the same scope with bare names reading slot i (-1: none).
func (s *scope) at(i int) *scope {
	cp := *s
	cp.bare = i
	return &cp
}

func (s *scope) Attr(qualifier, name string) (int, int, event.Type, bool) {
	slot := s.bare
	if qualifier != "" {
		var ok bool
		if slot, ok = s.captures[qualifier]; !ok {
			return 0, 0, event.TInvalid, false
		}
	}
	if slot < 0 {
		return 0, 0, event.TInvalid, false
	}
	for i, a := range s.slots[slot].Attrs {
		if a.Name == name {
			return slot, i, a.Type, true
		}
	}
	return 0, 0, event.TInvalid, false
}

func (s *scope) Capture(name string) (int, bool) {
	slot, ok := s.captures[name]
	return slot, ok
}

// Bare is the slot a bare name reads; ok is false in a pattern's select, where none resolves.
func (s *scope) Bare() (int, bool) { return s.bare, s.bare >= 0 }

// Schema is slot's stream as the model declares it, for typing only: no event is read or written through it. A time
// attribute the stream does not have, or not as a timestamp, is a finding of its own (E-NAME-001, E-TIME-003); it is
// left out here, so the attributes still type. A declaration event.NewSchema refuses, such as an attribute declared
// twice, gives the zero Schema: the app cannot be built with it.
func (s *scope) Schema(slot int) event.Schema {
	st := s.slots[slot]
	attrs := make([]event.Attr, len(st.Attrs))
	timeAttr := event.ArrivalTime
	for i, a := range st.Attrs {
		attrs[i] = event.Attr{Name: a.Name, Type: a.Type, Optional: a.Optional}
		if a.Name == st.Time.Attr && a.Type == event.TTimestamp {
			timeAttr = i
		}
	}
	sch, err := event.NewSchema(st.Name, attrs, timeAttr)
	if err != nil {
		return event.Schema{}
	}
	return sch
}

// Table resolves a table to its index in the app's declaration order and its single-column key's type; a composite
// key never reaches Build (E-TBL-001 comes first).
func (s *scope) Table(name string) (int, event.Type, bool) {
	t := s.c.tables[name]
	if t == nil || len(t.PrimaryKey) != 1 {
		return 0, event.TInvalid, false
	}
	for id := range s.c.app.Tables {
		if &s.c.app.Tables[id] != t {
			continue
		}
		for _, a := range t.Attrs {
			if a.Name == t.PrimaryKey[0] {
				return id, a.Type, true
			}
		}
	}
	return 0, event.TInvalid, false
}

// attr resolves an attribute reference to its declaration, or nil.
func (s *scope) attr(n *model.Expr) *model.Attr {
	slot, i, _, ok := s.Attr(n.Qualifier, n.Name)
	if !ok {
		return nil
	}
	return &s.slots[slot].Attrs[i]
}

// candidates are the names an unknown attribute could have meant, in declaration order.
func (s *scope) candidates(qualifier string) []string {
	if qualifier != "" {
		if slot, ok := s.captures[qualifier]; ok {
			var out []string
			for _, a := range s.slots[slot].Attrs {
				out = append(out, qualifier+"."+a.Name)
			}
			return out
		}
	} else if s.bare >= 0 {
		return attrNames(s.slots[s.bare].Attrs)
	}
	var out []string // an unknown qualifier, or a pattern select: every capture's qualified names
	for _, cname := range s.order {
		for _, a := range s.slots[s.captures[cname]].Attrs {
			out = append(out, cname+"."+a.Name)
		}
	}
	return out
}
