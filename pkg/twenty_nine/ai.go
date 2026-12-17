package twenty_nine

import (
	"math/rand"
)

type BotAI struct{}

func EvaluateHandStrength(hand []Card) (int, CardSuit) {
	suitCounts := make(map[CardSuit]int)
	suitPoints := make(map[CardSuit]int)
	totalPoints := 0

	for _, c := range hand {
		suitCounts[c.Suit]++
		pts := c.Points()
		suitPoints[c.Suit] += pts
		totalPoints += pts

		if c.Rank == RankJack {
			suitPoints[c.Suit] += 2 // Jack bonus
		}
		if c.Rank == RankNine {
			suitPoints[c.Suit] += 1 // Nine bonus
		}
	}

	bestSuit := SuitSpades
	maxSuitScore := -1
	for s := SuitSpades; s <= SuitClubs; s++ {
		score := suitCounts[s]*2 + suitPoints[s]
		if score > maxSuitScore {
			maxSuitScore = score
			bestSuit = s
		}
	}

	bid := 0
	if totalPoints >= 6 || maxSuitScore >= 8 {
		bid = 16
		if totalPoints >= 8 && maxSuitScore >= 10 {
			bid = 17
		}
		if totalPoints >= 9 && maxSuitScore >= 12 {
			bid = 18
		}
	}

	return bid, bestSuit
}

func PickTrumpSuit(hand []Card) CardSuit {
	_, bestSuit := EvaluateHandStrength(hand)
	return bestSuit
}

func PickCardToPlay(
	hand []Card,
	legalCards []Card,
	currentTrick []TrickPlay,
	trumpSuit *CardSuit,
	trumpRevealed bool,
	myPos PlayerPosition,
) Card {
	if len(legalCards) == 0 {
		return hand[0]
	}
	if len(legalCards) == 1 {
		return legalCards[0]
	}

	myTeam := myPos.Team()

	// 1. If leading
	if len(currentTrick) == 0 {
		// Prefer playing high cards of strong suits or small safe lead
		for _, c := range legalCards {
			if c.Rank == RankAce {
				return c
			}
		}
		// If trump is revealed and bot holds trump Jack, leading Jack is a classic move
		if trumpRevealed && trumpSuit != nil {
			for _, c := range legalCards {
				if c.Suit == *trumpSuit && c.Rank == RankJack {
					return c
				}
			}
		}
		// Otherwise lead smallest non-trump card
		for _, c := range legalCards {
			if trumpSuit == nil || c.Suit != *trumpSuit {
				if c.Rank == RankSeven || c.Rank == RankEight {
					return c
				}
			}
		}
		return legalCards[rand.Intn(len(legalCards))]
	}

	// 2. Following or discarding
	ledSuit := currentTrick[0].Card.Suit
	currentWinnerPos := DetermineTrickWinner(currentTrick, ledSuit, trumpSuit, trumpRevealed)
	partnerWinning := currentWinnerPos.Team() == myTeam
	ptsInTrick := TrickPoints(currentTrick)

	// If partner is currently winning
	if partnerWinning {
		// Feed points to partner if safe, or dump low non-point card
		// If points in trick are already high or partner winning with Jack/trump, feed high points!
		if ptsInTrick > 0 {
			for _, c := range legalCards {
				if c.Rank == RankTen || c.Rank == RankAce {
					return c
				}
			}
		}
		// Otherwise play lowest card
		lowest := legalCards[0]
		for _, c := range legalCards {
			if c.Rank.RankValue() < lowest.Rank.RankValue() {
				lowest = c
			}
		}
		return lowest
	}

	// Partner is NOT winning: try to win the trick with smallest winning card
	winningCards := make([]Card, 0)
	for _, c := range legalCards {
		simulated := append([]TrickPlay{}, currentTrick...)
		simulated = append(simulated, TrickPlay{Player: myPos, Card: c})
		winner := DetermineTrickWinner(simulated, ledSuit, trumpSuit, trumpRevealed)
		if winner == myPos {
			winningCards = append(winningCards, c)
		}
	}

	if len(winningCards) > 0 {
		// Pick smallest winning card to save high cards
		bestWin := winningCards[0]
		for _, c := range winningCards {
			if c.Rank.RankValue() < bestWin.Rank.RankValue() {
				bestWin = c
			}
		}
		return bestWin
	}

	// Cannot win: dump lowest point card
	lowest := legalCards[0]
	for _, c := range legalCards {
		if c.Points() < lowest.Points() {
			lowest = c
		} else if c.Points() == lowest.Points() && c.Rank.RankValue() < lowest.Rank.RankValue() {
			lowest = c
		}
	}
	return lowest
}
