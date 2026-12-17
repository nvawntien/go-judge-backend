package domain

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestClassicRatingFixtures(t *testing.T) {
	cases := []struct {
		name                  string
		ratings, scores, want []int
	}{
		{"empty", []int{}, []int{}, []int{}},
		{"singleton", []int{1500}, []int{1}, []int{0}},
		{"equal ratings different ranks", []int{1500, 1500}, []int{1, 2}, []int{96, -98}},
		{"shared ranks", []int{1500, 1500}, []int{1, 1}, []int{-1, -1}},
		{"unequal ratings", []int{1500, 2000, 1200}, []int{1, 2, 3}, []int{269, -203, -67}},
		{"truncation and last tie", []int{1600, 1200, 2200, 1500}, []int{3, 1, 2, 3}, []int{-87, 366, -231, -50}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := make([]RatingContestant, len(tc.ratings))
			for i, rating := range tc.ratings {
				user := fmt.Sprintf("a0000000-0000-4000-8000-%012d", i+1)
				pool[i] = RatingContestant{Standing: Standing{UserID: user, Rank: 99, Solved: 0, PenaltyMinutes: int64(tc.scores[i])}, Old: UserRating{UserID: user, Rating: rating, Revision: 1}}
			}
			before := slices.Clone(pool)
			result, err := CalculateRatings(pool)
			if err != nil {
				t.Fatal(err)
			}
			got := []int{}
			for _, v := range result {
				got = append(got, v.Delta)
				if v.NewRating != v.OldRating+v.Delta {
					t.Fatal("inconsistent new rating")
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("deltas %v want%v", got, tc.want)
			}
			if !reflect.DeepEqual(pool, before) {
				t.Fatal("mutated public input")
			}
			slices.Reverse(pool)
			replay, err := CalculateRatings(pool)
			if err != nil || !reflect.DeepEqual(result, replay) {
				t.Fatalf("input order affected result: %+v %v", replay, err)
			}
		})
	}
}

func TestClassicRatingTopKAndReranking(t *testing.T) {
	pool := make([]RatingContestant, 25)
	for i := range pool {
		user := fmt.Sprintf("a0000000-0000-4000-8000-%012d", i+1)
		pool[i] = RatingContestant{Standing: Standing{UserID: user, Rank: i + 20, PenaltyMinutes: int64(i)}, Old: UserRating{UserID: user, Rating: 1500, Revision: 1}}
	}
	want := []int{159, 114, 87, 68, 52, 39, 28, 18, 8, 0, -8, -16, -23, -30, -37, -44, -50, -57, -63, -69, -76, -82, -88, -94, -101}
	got, err := CalculateRatings(pool)
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range got {
		if v.Rank != i+1 || v.Delta != want[i] {
			t.Fatalf("row%d %+v want delta%d", i, v, want[i])
		}
	}
	// Exclusion is applied by the application before this function. Only this
	// already filtered pool contributes ranks/probabilities/corrections.
	filtered := []RatingContestant{pool[1], pool[24]}
	got, err = CalculateRatings(filtered)
	if err != nil || got[0].Rank != 1 || got[1].Rank != 2 || got[0].Delta != 96 || got[1].Delta != -98 {
		t.Fatalf("filtered ranks %+v %v", got, err)
	}
}

func TestClassicRatingRejectsInvalidEvidence(t *testing.T) {
	user := "a0000000-0000-4000-8000-000000000001"
	valid := RatingContestant{Standing: Standing{UserID: user}, Old: UserRating{UserID: user, Rating: 1500}}
	if _, err := CalculateRatings([]RatingContestant{valid, valid}); err == nil {
		t.Fatal("duplicate user accepted")
	}
	invalid := valid
	invalid.Old.Rating = 1501
	if _, err := CalculateRatings([]RatingContestant{invalid}); err == nil {
		t.Fatal("invented initial rating accepted")
	}
	invalid = valid
	invalid.Standing.Solved = -1
	if _, err := CalculateRatings([]RatingContestant{invalid}); err == nil {
		t.Fatal("invalid standing accepted")
	}
}
