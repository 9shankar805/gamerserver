package twenty_nine

type BotAI struct{}

// EvaluateHandStrength evaluates the first 4 cards and returns (suggestedBid, bestSuit).
// Returns 0 if the hand is not strong enough to open/raise bidding.
func EvaluateHandStrength(hand []Card) (int, CardSuit) {
	if len(hand) == 0 {
		return 0, SuitSpades
	}

	suitCounts := make(map[CardSuit]int)
	suitScore := make(map[CardSuit]int)
	hasKing := make(map[CardSuit]bool)
	hasQueen := make(map[CardSuit]bool)
	totalPoints := 0
	offSuitJacks := 0
	offSuitNines := 0

	for _, c := range hand {
		suitCounts[c.Suit]++
		pts := c.Points()
		totalPoints += pts

		switch c.Rank {
		case RankJack:
			suitScore[c.Suit] += 6
			offSuitJacks++
		case RankNine:
			suitScore[c.Suit] += 4
			offSuitNines++
		case RankAce:
			suitScore[c.Suit] += 3
		case RankTen:
			suitScore[c.Suit] += 2
		case RankKing:
			suitScore[c.Suit] += 1
			hasKing[c.Suit] = true
		case RankQueen:
			suitScore[c.Suit] += 1
			hasQueen[c.Suit] = true
		default:
			suitScore[c.Suit] += 1
		}
	}

	bestSuit := SuitSpades
	maxSuitScore := -1
	for s := SuitSpades; s <= SuitClubs; s++ {
		score := suitScore[s] + suitCounts[s]*2
		if hasKing[s] && hasQueen[s] {
			score += 3 // Royals potential
		}
		if score > maxSuitScore {
			maxSuitScore = score
			bestSuit = s
		}
	}

	// Count trump control + side winners
	trumpCount := suitCounts[bestSuit]
	trumpHasJack := false
	trumpHasNine := false
	for _, c := range hand {
		if c.Suit == bestSuit {
			if c.Rank == RankJack {
				trumpHasJack = true
			} else if c.Rank == RankNine {
				trumpHasNine = true
			}
		}
	}

	strength := maxSuitScore + totalPoints
	if trumpHasJack {
		strength += 3
	}
	if trumpHasNine {
		strength += 2
	}
	if trumpCount >= 3 {
		strength += 3
	}

	// Minimum threshold to bid 16
	if strength < 12 && !(trumpHasJack && trumpCount >= 2) && totalPoints < 6 {
		return 0, bestSuit
	}

	bid := 16
	if strength >= 16 {
		bid = 17
	}
	if strength >= 19 {
		bid = 18
	}
	if strength >= 22 {
		bid = 19
	}
	if strength >= 25 && trumpHasJack && trumpHasNine {
		bid = 20
	}
	if strength >= 28 && trumpCount >= 3 && trumpHasJack && trumpHasNine {
		bid = 21
	}

	return bid, bestSuit
}

// ShouldBotBid decides whether a bot should bid at minBid, considering partner's current bid.
func ShouldBotBid(hand []Card, seat int, highBid BidInfo, minBid int) (int, bool) {
	maxBid, _ := EvaluateHandStrength(hand)
	if maxBid < minBid || minBid > 28 {
		return 0, false
	}

	// Do not outbid our own partner unless our hand is significantly stronger
	if highBid.Bidder >= 0 && int(highBid.Bidder)%2 == seat%2 {
		if maxBid < minBid+3 {
			return 0, false
		}
	}

	// Bid conservatively (minBid rather than jumping straight to maxBid)
	return minBid, true
}

func PickTrumpSuit(hand []Card) CardSuit {
	_, bestSuit := EvaluateHandStrength(hand)
	return bestSuit
}

// ShouldRevealTrump decides if a bot should reveal the hidden trump suit on its turn.
func ShouldRevealTrump(
	hand []Card,
	currentTrick []TrickPlay,
	trumpSuit *CardSuit,
	myPos PlayerPosition,
) bool {
	if trumpSuit == nil || len(currentTrick) == 0 {
		return false
	}

	// Only reveal if bot actually holds at least one trump card
	hasTrump := false
	for _, c := range hand {
		if c.Suit == *trumpSuit {
			hasTrump = true
			break
		}
	}
	if !hasTrump {
		return false
	}

	ledSuit := currentTrick[0].Card.Suit
	winner := DetermineTrickWinner(currentTrick, ledSuit, trumpSuit, false)
	partnerWinning := winner.Team() == myPos.Team()

	if partnerWinning {
		// If we are last to play or partner is winning with Jack, no need to reveal
		if len(currentTrick) == 3 {
			return false
		}
		for _, p := range currentTrick {
			if p.Player == winner && p.Card.Rank == RankJack {
				return false
			}
		}
	}

	// Reveal to ruff when trick has points or partner is losing
	pts := TrickPoints(currentTrick)
	return !partnerWinning || pts >= 3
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

	// 1. Leading a trick
	if len(currentTrick) == 0 {
		// Lead revealed Trump Jack to draw trumps and secure 3 points
		if trumpRevealed && trumpSuit != nil {
			for _, c := range legalCards {
				if c.Suit == *trumpSuit && c.Rank == RankJack {
					return c
				}
			}
		}

		// Lead an off-suit Jack (highest non-trump card)
		for _, c := range legalCards {
			if (trumpSuit == nil || c.Suit != *trumpSuit) && c.Rank == RankJack {
				return c
			}
		}

		// Lead lowest-point, lowest-rank non-trump card from shortest suit to establish voids
		suitCounts := make(map[CardSuit]int)
		for _, c := range hand {
			suitCounts[c.Suit]++
		}
		bestLead := legalCards[0]
		bestScore := 1 << 30
		for _, c := range legalCards {
			score := c.Points()*100 + c.Rank.RankValue()*10 + suitCounts[c.Suit]*3
			if trumpSuit != nil && c.Suit == *trumpSuit {
				score += 500 // Avoid leading trumps unnecessarily
			}
			if score < bestScore {
				bestScore = score
				bestLead = c
			}
		}
		return bestLead
	}

	// 2. Following or discarding
	ledSuit := currentTrick[0].Card.Suit
	currentWinnerPos := DetermineTrickWinner(currentTrick, ledSuit, trumpSuit, trumpRevealed)
	partnerWinning := currentWinnerPos.Team() == myTeam
	isLastToPlay := len(currentTrick) == 3

	// Check if partner's winning card is a Jack (very safe)
	partnerHasJack := false
	if partnerWinning {
		for _, p := range currentTrick {
			if p.Player == currentWinnerPos && p.Card.Rank == RankJack {
				partnerHasJack = true
				break
			}
		}
	}

	if partnerWinning {
		// Feed points only when last to play or partner holds a Jack
		if isLastToPlay || partnerHasJack {
			bestFeed := legalCards[0]
			bestFeedScore := -1
			for _, c := range legalCards {
				score := c.Points()*100 + (8 - c.Rank.RankValue())
				if trumpSuit != nil && c.Suit == *trumpSuit {
					score -= 500 // Keep trumps instead of feeding them
				}
				if score > bestFeedScore {
					bestFeedScore = score
					bestFeed = c
				}
			}
			if bestFeed.Points() > 0 && (trumpSuit == nil || bestFeed.Suit != *trumpSuit) {
				return bestFeed
			}
		}
		return lowestDumpCard(legalCards, trumpSuit)
	}

	// Partner is NOT winning: find all winning cards
	var nonTrumpWinners []Card
	var trumpWinners []Card
	for _, c := range legalCards {
		simulated := append([]TrickPlay{}, currentTrick...)
		simulated = append(simulated, TrickPlay{Player: myPos, Card: c})
		if DetermineTrickWinner(simulated, ledSuit, trumpSuit, trumpRevealed) == myPos {
			if trumpSuit != nil && c.Suit == *trumpSuit {
				trumpWinners = append(trumpWinners, c)
			} else {
				nonTrumpWinners = append(nonTrumpWinners, c)
			}
		}
	}

	// Prefer winning without spending trump
	if len(nonTrumpWinners) > 0 {
		return lowestCostWinner(nonTrumpWinners)
	}
	if len(trumpWinners) > 0 {
		pts := TrickPoints(currentTrick)
		bestTrump := lowestCostWinner(trumpWinners)
		// Avoid wasting Trump J/9 on a 0-point trick before last seat if a 0-pt dump exists
		if pts == 0 && !isLastToPlay && (bestTrump.Rank == RankJack || bestTrump.Rank == RankNine) {
			dump := lowestDumpCard(legalCards, trumpSuit)
			if dump.Points() == 0 && (trumpSuit == nil || dump.Suit != *trumpSuit) {
				return dump
			}
		}
		return bestTrump
	}

	// Cannot win: dump lowest-point card, preserving trumps
	return lowestDumpCard(legalCards, trumpSuit)
}

func lowestCostWinner(cards []Card) Card {
	best := cards[0]
	for _, c := range cards[1:] {
		if c.Points() < best.Points() ||
			(c.Points() == best.Points() && c.Rank.RankValue() < best.Rank.RankValue()) {
			best = c
		}
	}
	return best
}

func lowestDumpCard(cards []Card, trumpSuit *CardSuit) Card {
	best := cards[0]
	bestScore := 1 << 30
	for _, c := range cards {
		score := c.Points()*100 + c.Rank.RankValue()
		if trumpSuit != nil && c.Suit == *trumpSuit {
			score += 500
		}
		if score < bestScore {
			bestScore = score
			best = c
		}
	}
	return best
}
