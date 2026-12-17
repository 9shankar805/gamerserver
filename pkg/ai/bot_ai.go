package ai

import (
	"math"
	"sort"
	"callbreak_server_go/pkg/engine"
	"callbreak_server_go/pkg/models"
)

type BotAI struct{}

func EstimateWins(hand []models.PlayingCard) int {
	estimate := 0
	var spades []models.PlayingCard
	for _, c := range hand {
		if c.Suit == models.Spades {
			spades = append(spades, c)
		}
	}

	for _, c := range spades {
		if c.Rank == models.Ace || c.Rank == models.King || c.Rank == models.Queen || c.Rank.Value() >= models.Ten.Value() {
			estimate++
		}
	}
	if len(spades) >= 4 {
		estimate++
	}

	for _, suit := range []models.Suit{models.Clubs, models.Hearts, models.Diamonds} {
		var suitCards []models.PlayingCard
		hasAce := false
		hasKing := false
		for _, c := range hand {
			if c.Suit == suit {
				suitCards = append(suitCards, c)
				if c.Rank == models.Ace {
					hasAce = true
				}
				if c.Rank == models.King {
					hasKing = true
				}
			}
		}
		if len(suitCards) > 0 {
			if hasAce {
				estimate++
			}
			if hasKing && !hasAce {
				estimate++
			}
		}
	}

	if estimate < 1 {
		estimate = 1
	}
	if estimate > engine.MaxBid {
		estimate = engine.MaxBid
	}
	return estimate
}

func ChooseBid(hand []models.PlayingCard, bidsSoFar []int) int {
	estimate := EstimateWins(hand)
	legal := engine.LegalBids()
	best := legal[0]
	bestDiff := int(math.Abs(float64(estimate - best)))

	for _, v := range legal {
		diff := int(math.Abs(float64(estimate - v)))
		if diff < bestDiff {
			bestDiff = diff
			best = v
		}
	}
	return best
}

func ChooseCard(hand []models.PlayingCard, currentTrick []models.TrickPlay, bid int, tricksWon int) models.PlayingCard {
	legal := engine.GetLegalMoves(hand, currentTrick)
	if len(legal) == 1 {
		return legal[0]
	}

	needMore := tricksWon < bid
	if len(currentTrick) == 0 {
		return leadCard(legal, needMore)
	}
	return followCard(legal, currentTrick, needMore)
}

func leadCard(legal []models.PlayingCard, needMore bool) models.PlayingCard {
	if needMore {
		var trumps []models.PlayingCard
		for _, c := range legal {
			if c.IsTrump() {
				trumps = append(trumps, c)
			}
		}
		sort.Slice(trumps, func(i, j int) bool {
			return trumps[i].Rank.Value() > trumps[j].Rank.Value()
		})
		if len(trumps) > 0 && trumps[0].Rank.Value() >= models.Queen.Value() {
			return trumps[0]
		}

		var highNonTrump []models.PlayingCard
		for _, c := range legal {
			if !c.IsTrump() && c.Rank.Value() >= models.King.Value() {
				highNonTrump = append(highNonTrump, c)
			}
		}
		sort.Slice(highNonTrump, func(i, j int) bool {
			return highNonTrump[i].Rank.Value() > highNonTrump[j].Rank.Value()
		})
		if len(highNonTrump) > 0 {
			return highNonTrump[0]
		}

		sorted := make([]models.PlayingCard, len(legal))
		copy(sorted, legal)
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i].Rank.Value() > sorted[j].Rank.Value()
		})
		return sorted[0]
	}

	// Dump low
	sorted := make([]models.PlayingCard, len(legal))
	copy(sorted, legal)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Rank.Value() < sorted[j].Rank.Value()
	})
	return sorted[0]
}

func followCard(legal []models.PlayingCard, trick []models.TrickPlay, needMore bool) models.PlayingCard {
	var canWin []models.PlayingCard
	for _, card := range legal {
		hypo := append([]models.TrickPlay{}, trick...)
		hypo = append(hypo, models.TrickPlay{Seat: 999, Card: card})
		if engine.DetermineTrickWinner(hypo) == 999 {
			canWin = append(canWin, card)
		}
	}

	if needMore && len(canWin) > 0 {
		// Win with cheapest winning card
		sort.Slice(canWin, func(i, j int) bool {
			return canWin[i].Rank.Value() < canWin[j].Rank.Value()
		})
		return canWin[0]
	}

	// Discard lowest, prefer non-trump
	sorted := make([]models.PlayingCard, len(legal))
	copy(sorted, legal)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Rank.Value() < sorted[j].Rank.Value()
	})

	var nonTrump []models.PlayingCard
	for _, c := range sorted {
		if !c.IsTrump() {
			nonTrump = append(nonTrump, c)
		}
	}
	if len(nonTrump) > 0 {
		return nonTrump[0]
	}
	return sorted[0]
}
