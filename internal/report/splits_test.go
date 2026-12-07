package report_test

import (
	"strings"
	"testing"

	"relayclock/internal/domain"
	"relayclock/internal/exchange"
	"relayclock/internal/report"
)

func sharedOffsetTrial(camOffset string) domain.Trial {
	return domain.Trial{
		ID:       "offset-practice",
		Revision: 1,
		Sources: []domain.Source{
			{ID: "deck", Kind: domain.Timer, RawRadius: 2},
			{ID: "pad", Kind: domain.Pad, Offset: "field-clock"},
			{ID: "cam", Kind: domain.Video, RawRadius: 1, Offset: camOffset},
		},
		Lanes: []domain.Lane{{ID: "L4", Windows: []domain.Window{{From: 29000, To: 32000}, {From: 59000, To: 63000}}}},
		Offsets: []domain.Offset{
			{ID: "field-clock", Delta: domain.Bounds{Lo: -20, Hi: 40}},
			{ID: "video-clock", Delta: domain.Bounds{Lo: -20, Hi: 40}},
		},
		Marks: []domain.Mark{
			{ID: "pad-near", Source: "pad", Raw: 1000, Ref: domain.Bounds{Lo: 998, Hi: 1002}},
			{ID: "pad-far", Source: "pad", Raw: 71000, Ref: domain.Bounds{Lo: 70998, Hi: 71002}},
			{ID: "cam-near", Source: "cam", Ref: domain.Bounds{}},
			{ID: "cam-far", Source: "cam", Raw: 2000, Ref: domain.Bounds{Lo: 80000, Hi: 80000}},
		},
		Signals: []domain.Signal{
			{ID: "horn", Source: "deck", Kind: domain.Start, Raw: 1000},
			{ID: "l4-touch1", Source: "pad", Lane: "L4", Kind: domain.Touch, Raw: 30000},
			{ID: "l4-leave", Source: "cam", Lane: "L4", Kind: domain.Leave, Raw: 752},
			{ID: "l4-touch2", Source: "pad", Lane: "L4", Kind: domain.Touch, Raw: 60200},
		},
	}
}

func TestSharedOffsetCancelsInIntervals(t *testing.T) {
	trial := sharedOffsetTrial("field-clock")
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	review := report.Assemble(exchange.Build(trial))
	for _, o := range review.Replay.Observations {
		if o.Signal.ID == "l4-touch1" {
			if o.Time == nil || *o.Time != (domain.Bounds{Lo: 29978, Hi: 30042}) ||
				o.Offset == nil || o.Offset.ID != "field-clock" {
				t.Fatalf("replay keeps the offset inside the absolute range: %#v", o)
			}
		}
	}
	if len(review.Splits) != 2 {
		t.Fatalf("unexpected splits: %#v", review.Splits)
	}
	swim := review.Splits[0].Swim
	if swim.Basis != report.BasisAbsolute || swim.Time == nil || *swim.Time != (domain.Bounds{Lo: 28976, Hi: 29044}) {
		t.Fatalf("unshared start keeps absolute boundaries: %#v", swim)
	}
	exchange := review.Splits[0].Exchange
	if exchange == nil || exchange.Basis != report.BasisSharedOffset ||
		exchange.Time == nil || *exchange.Time != (domain.Bounds{Lo: 38, Hi: 122}) {
		t.Fatalf("shared offset must cancel in the exchange: %#v", exchange)
	}
	leg := review.Splits[1].Swim
	if leg.Basis != report.BasisSharedOffset || leg.Time == nil || *leg.Time != (domain.Bounds{Lo: 30078, Hi: 30162}) {
		t.Fatalf("shared offset must cancel in the second leg: %#v", leg)
	}
}

func TestDistinctOffsetsKeepAbsoluteBoundaries(t *testing.T) {
	trial := sharedOffsetTrial("video-clock")
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	review := report.Assemble(exchange.Build(trial))
	exchange := review.Splits[0].Exchange
	if exchange == nil || exchange.Basis != report.BasisAbsolute ||
		exchange.Time == nil || *exchange.Time != (domain.Bounds{Lo: -22, Hi: 182}) {
		t.Fatalf("equal deltas under different identities must not cancel: %#v", exchange)
	}
	leg := review.Splits[1].Swim
	if leg.Basis != report.BasisAbsolute || leg.Time == nil || *leg.Time != (domain.Bounds{Lo: 30018, Hi: 30222}) {
		t.Fatalf("unshared leg keeps absolute boundaries: %#v", leg)
	}
}

func TestSplitsCSVRecordsBasis(t *testing.T) {
	review := report.Assemble(exchange.Build(sharedOffsetTrial("field-clock")))
	var out strings.Builder
	if err := report.WriteCSV(&out, review); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"trial,revision,lane,leg,kind,status,lower_ms,upper_ms,from_status,from_signal,to_status,to_signal,basis",
		"offset-practice,1,L4,1,swim,bounded,28976,29044,observed,horn,observed,l4-touch1,absolute",
		"offset-practice,1,L4,1,exchange,bounded,38,122,observed,l4-touch1,observed,l4-leave,shared_offset",
		"offset-practice,1,L4,2,swim,bounded,30078,30162,observed,l4-leave,observed,l4-touch2,shared_offset",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("CSV missing %q:\n%s", want, out.String())
		}
	}
}
