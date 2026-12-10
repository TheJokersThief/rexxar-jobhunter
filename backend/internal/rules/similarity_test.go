package rules_test

import (
	"math"
	"testing"
	"time"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
)

func similar(least float64) *rulesv1.Rule {
	return &rulesv1.Rule{Criterion: &rulesv1.Rule_SimilarToStarred{
		SimilarToStarred: &rulesv1.SimilarityCriterion{MinSimilarity: least},
	}}
}

func TestSimilarToStarred(t *testing.T) {
	at, under := 0.8, 0.79
	jobs := []rules.Job{{ID: 3, Similarity: &at}, {ID: 2, Similarity: &under}, {ID: 1}}

	got, err := rules.Evaluate(set(weight(5, similar(0.8))), jobs, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]rules.Outcome{3: rules.Matched, 2: rules.NotMatched, 1: rules.Unknown}
	for _, r := range got {
		if r.Matches[0].Outcome != want[r.Job.ID] {
			t.Errorf("Job %d: outcome %v, want %v", r.Job.ID, r.Matches[0].Outcome, want[r.Job.ID])
		}
		if (r.Score == 5) != (r.Job.ID == 3) {
			t.Errorf("Job %d: score %d", r.Job.ID, r.Score)
		}
	}
}

func TestSimilarityThresholdIsValidated(t *testing.T) {
	for _, least := range []float64{0, -0.1, 1.01, math.NaN()} {
		if rules.Validate(set(require(similar(least)))) == nil {
			t.Errorf("minimum %v is accepted", least)
		}
	}
	if err := rules.Validate(set(require(similar(1)))); err != nil {
		t.Error(err)
	}
}
