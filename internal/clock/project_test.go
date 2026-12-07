package clock

import (
	"testing"

	"relayclock/internal/domain"
)

func TestProjectionRoundsOutward(t *testing.T) {
	t.Run("fraction and interval", func(t *testing.T) {
		model := New(domain.Trial{
			Sources: []domain.Source{{ID: "v", Kind: domain.Video}},
			Marks: []domain.Mark{
				{ID: "end", Source: "v", Raw: 3, Ref: domain.Bounds{Lo: 10, Hi: 12}},
				{ID: "begin", Source: "v", Ref: domain.Bounds{Lo: 1, Hi: 2}},
			},
		})
		o := model.Project(domain.Signal{Source: "v", Raw: 2})
		if o.Time == nil || *o.Time != (domain.Bounds{Lo: 7, Hi: 9}) || len(o.Marks) != 2 || o.Marks[0] != "begin" {
			t.Fatalf("unexpected projection: %#v", o)
		}
	})
	t.Run("wide multiplication", func(t *testing.T) {
		max := domain.MaxCoordinate
		model := New(domain.Trial{
			Sources: []domain.Source{{ID: "v", Kind: domain.Video, RawRadius: 1}},
			Marks: []domain.Mark{
				{ID: "begin", Source: "v", Ref: domain.Bounds{}},
				{ID: "end", Source: "v", Raw: max, Ref: domain.Bounds{Lo: max, Hi: max}},
			},
		})
		o := model.Project(domain.Signal{Source: "v", Raw: max / 2})
		if o.Time == nil || *o.Time != (domain.Bounds{Lo: max/2 - 1, Hi: max/2 + 1}) {
			t.Fatalf("unexpected projection: %#v", o)
		}
		if o := model.Project(domain.Signal{Source: "v", Raw: max}); o.Time != nil || o.Status != "outside_calibration" {
			t.Fatalf("raw uncertainty must be supported by both marks: %#v", o)
		}
	})
}

func TestProjectionIncludesSharedOffset(t *testing.T) {
	model := New(domain.Trial{
		Sources: []domain.Source{
			{ID: "deck", Kind: domain.Timer, Offset: "field-clock"},
			{ID: "v", Kind: domain.Video, Offset: "field-clock"},
			{ID: "raw", Kind: domain.Video},
		},
		Offsets: []domain.Offset{{ID: "field-clock", Delta: domain.Bounds{Lo: -20, Hi: 40}}},
		Marks: []domain.Mark{
			{ID: "begin", Source: "v", Ref: domain.Bounds{}},
			{ID: "end", Source: "v", Raw: 100, Ref: domain.Bounds{Lo: 100, Hi: 100}},
		},
	})
	o := model.Project(domain.Signal{Source: "v", Raw: 50})
	if o.Time == nil || *o.Time != (domain.Bounds{Lo: 30, Hi: 90}) || o.Status != "mapped" {
		t.Fatalf("absolute range must include the shared offset: %#v", o)
	}
	if o.Offset == nil || o.Offset.ID != "field-clock" || o.Offset.Delta != (domain.Bounds{Lo: -20, Hi: 40}) {
		t.Fatalf("observation must echo the offset it includes: %#v", o)
	}
	s := model.Project(domain.Signal{Source: "deck", Raw: 10})
	if s.Time == nil || *s.Time != (domain.Bounds{Lo: -10, Hi: 50}) || s.Offset == nil {
		t.Fatalf("the timer can share the same offset: %#v", s)
	}
	if u := model.Project(domain.Signal{Source: "raw", Raw: 50}); u.Offset != nil || u.Time != nil {
		t.Fatalf("unmapped observations carry no offset: %#v", u)
	}
}
