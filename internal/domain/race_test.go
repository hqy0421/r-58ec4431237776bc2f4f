package domain_test

import (
	"testing"

	"relayclock/internal/domain"
)

func offsetTrial() domain.Trial {
	return domain.Trial{
		ID: "offsets",
		Sources: []domain.Source{
			{ID: "deck", Kind: domain.Timer},
			{ID: "pad", Kind: domain.Pad, Offset: "field-clock"},
		},
		Lanes: []domain.Lane{{ID: "lane", Windows: []domain.Window{{From: 10, To: 20}}}},
		Offsets: []domain.Offset{
			{ID: "field-clock", Delta: domain.Bounds{Lo: -20, Hi: 40}},
		},
		Signals: []domain.Signal{
			{ID: "horn", Source: "deck", Kind: domain.Start},
		},
	}
}

func TestOffsetValidation(t *testing.T) {
	if err := offsetTrial().Validate(); err != nil {
		t.Fatalf("baseline trial with a shared offset must validate: %v", err)
	}
	cases := []struct {
		name string
		edit func(*domain.Trial)
	}{
		{"duplicate offset", func(t *domain.Trial) { t.Offsets = append(t.Offsets, t.Offsets[0]) }},
		{"bad offset id", func(t *domain.Trial) { t.Offsets[0].ID = "bad id" }},
		{"reversed delta", func(t *domain.Trial) { t.Offsets[0].Delta = domain.Bounds{Lo: 5, Hi: -5} }},
		{"delta below range", func(t *domain.Trial) { t.Offsets[0].Delta.Lo = -domain.MaxCoordinate - 1 }},
		{"delta above range", func(t *domain.Trial) { t.Offsets[0].Delta.Hi = domain.MaxCoordinate + 1 }},
		{"unknown reference", func(t *domain.Trial) { t.Sources[1].Offset = "other-clock" }},
		{"offset count", func(t *domain.Trial) { t.Offsets = make([]domain.Offset, 33) }},
	}
	for _, tc := range cases {
		trial := offsetTrial()
		tc.edit(&trial)
		if err := trial.Validate(); err == nil {
			t.Fatalf("%s: expected an invalid trial", tc.name)
		}
	}
}
