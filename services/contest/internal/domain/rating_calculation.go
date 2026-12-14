package domain

import (
	"errors"
	"math"
	"slices"
	"strings"
)

const RatingAlgorithm = "cf-classic-v1"

var ErrRatingEvidence = errors.New("invalid rating evidence")

type RatingContestant struct {
	Standing Standing
	Old      UserRating
}

// CalculateRatings implements the exact Orchestrator-approved cf-classic-v1.
// Input is already filtered using complete authoritative eligibility. Canonical
// UUID iteration makes float64 sums independent of transport/database row order.
func CalculateRatings(input []RatingContestant) ([]RatingChange, error) {
	pool := slices.Clone(input)
	slices.SortFunc(pool, func(a, b RatingContestant) int { return strings.Compare(a.Standing.UserID, b.Standing.UserID) })
	for i, p := range pool {
		if !IsCanonicalUUID(p.Standing.UserID) || p.Old.UserID != p.Standing.UserID || p.Old.Revision < 0 || p.Old.Revision == math.MaxInt64 || p.Standing.Solved < 0 || p.Standing.PenaltyMinutes < 0 || i > 0 && pool[i-1].Standing.UserID == p.Standing.UserID {
			return nil, ErrRatingEvidence
		}
		if p.Old.Revision == 0 && p.Old.Rating != InitialRating {
			return nil, ErrRatingEvidence
		}
	}
	order := make([]int, len(pool))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if pool[a].Standing.Solved != pool[b].Standing.Solved {
			if pool[a].Standing.Solved > pool[b].Standing.Solved {
				return -1
			}
			return 1
		}
		if pool[a].Standing.PenaltyMinutes != pool[b].Standing.PenaltyMinutes {
			if pool[a].Standing.PenaltyMinutes < pool[b].Standing.PenaltyMinutes {
				return -1
			}
			return 1
		}
		return strings.Compare(pool[a].Standing.UserID, pool[b].Standing.UserID)
	})
	ranks := make([]int, len(pool))
	for position, i := range order {
		rank := position + 1
		if position > 0 {
			prior := order[position-1]
			if pool[i].Standing.Solved == pool[prior].Standing.Solved && pool[i].Standing.PenaltyMinutes == pool[prior].Standing.PenaltyMinutes {
				rank = ranks[prior]
			}
		}
		ranks[i] = rank
	}
	changes := make([]RatingChange, 0, len(pool))
	for i, p := range pool {
		delta := 0
		if len(pool) > 1 {
			seed := func(x int) float64 {
				value := 1.0
				for j, opponent := range pool {
					if j != i {
						value += 1 / (1 + math.Pow(10, (float64(x)-float64(opponent.Old.Rating))/400))
					}
				}
				return value
			}
			target := math.Sqrt(seed(p.Old.Rating) * float64(ranks[i]))
			left, right := 1, 8000
			for right-left > 1 {
				mid := (left + right) / 2
				if seed(mid) < target {
					right = mid
				} else {
					left = mid
				}
			}
			delta = (left - p.Old.Rating) / 2
		}
		changes = append(changes, RatingChange{UserID: p.Standing.UserID, Rank: ranks[i], OldRating: p.Old.Rating, NewRating: p.Old.Rating, Delta: delta, UserRevision: p.Old.Revision + 1})
	}
	if len(pool) > 1 {
		sum := 0
		for _, v := range changes {
			sum += v.Delta
		}
		first := -sum/len(pool) - 1
		for i := range changes {
			changes[i].Delta += first
		}
		slices.SortFunc(order, func(a, b int) int {
			if pool[a].Old.Rating != pool[b].Old.Rating {
				if pool[a].Old.Rating > pool[b].Old.Rating {
					return -1
				}
				return 1
			}
			return strings.Compare(pool[a].Standing.UserID, pool[b].Standing.UserID)
		})
		k := min(len(pool), 4*int(math.Round(math.Sqrt(float64(len(pool))))))
		sum = 0
		for _, i := range order[:k] {
			sum += changes[i].Delta
		}
		second := min(0, max(-10, -sum/k))
		for i := range changes {
			changes[i].Delta += second
			changes[i].NewRating += changes[i].Delta
		}
	}
	return changes, nil
}
