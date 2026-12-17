package twenty_nine

import (
	"crypto/rand"
	"math/big"
)

type DeckEngine struct{}

func NewDeck() []Card {
	ranks := []CardRank{
		RankSeven, RankEight, RankQueen, RankKing,
		RankTen, RankAce, RankNine, RankJack,
	}
	suits := []CardSuit{SuitSpades, SuitHearts, SuitDiamonds, SuitClubs}

	deck := make([]Card, 0, 32)
	for _, s := range suits {
		for _, r := range ranks {
			deck = append(deck, Card{Suit: s, Rank: r})
		}
	}
	return deck
}

func ShuffleDeck(cards []Card) []Card {
	shuffled := make([]Card, len(cards))
	copy(shuffled, cards)

	for i := len(shuffled) - 1; i > 0; i-- {
		nBig, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			continue
		}
		j := int(nBig.Int64())
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	}
	return shuffled
}

// DealPhases deals 32 cards into 4 hands of 8 cards:
// first4[4] has 4 cards each for bidding, second4[4] has the remaining 4 cards.
func DealPhases() ([4][]Card, [4][]Card) {
	deck := ShuffleDeck(NewDeck())
	var first4 [4][]Card
	var second4 [4][]Card

	for i := 0; i < 4; i++ {
		first4[i] = make([]Card, 4)
		copy(first4[i], deck[i*4:(i+1)*4])
	}

	for i := 0; i < 4; i++ {
		second4[i] = make([]Card, 4)
		copy(second4[i], deck[16+i*4:16+(i+1)*4])
	}

	return first4, second4
}

// LegalCards returns cards that the player is allowed to play.
func LegalCards(hand []Card, currentTrick []TrickPlay, trumpSuit *CardSuit, trumpRevealed bool) []Card {
	if len(currentTrick) == 0 {
		legal := make([]Card, len(hand))
		copy(legal, hand)
		return legal
	}

	ledSuit := currentTrick[0].Card.Suit
	var followSuitCards []Card
	for _, c := range hand {
		if c.Suit == ledSuit {
			followSuitCards = append(followSuitCards, c)
		}
	}

	if len(followSuitCards) > 0 {
		return followSuitCards
	}

	// Player cannot follow suit: can play any card from hand
	legal := make([]Card, len(hand))
	copy(legal, hand)
	return legal
}

// DetermineTrickWinner resolves the trick winner.
func DetermineTrickWinner(plays []TrickPlay, ledSuit CardSuit, trumpSuit *CardSuit, trumpRevealed bool) PlayerPosition {
	if len(plays) == 0 {
		return PosSouth
	}

	winnerPlay := plays[0]

	for i := 1; i < len(plays); i++ {
		challenger := plays[i]
		if beats(challenger.Card, winnerPlay.Card, ledSuit, trumpSuit, trumpRevealed) {
			winnerPlay = challenger
		}
	}

	return winnerPlay.Player
}

func beats(challenger Card, currentWinner Card, ledSuit CardSuit, trump *CardSuit, trumpRevealed bool) bool {
	challengerIsTrump := trumpRevealed && trump != nil && challenger.Suit == *trump
	winnerIsTrump := trumpRevealed && trump != nil && currentWinner.Suit == *trump

	if challengerIsTrump && !winnerIsTrump {
		return true
	}
	if !challengerIsTrump && winnerIsTrump {
		return false
	}

	// Both are trumps
	if challengerIsTrump && winnerIsTrump {
		return challenger.Rank.RankValue() > currentWinner.Rank.RankValue()
	}

	// Neither is trump
	if challenger.Suit == ledSuit && currentWinner.Suit == ledSuit {
		return challenger.Rank.RankValue() > currentWinner.Rank.RankValue()
	}
	if challenger.Suit == ledSuit && currentWinner.Suit != ledSuit {
		return true
	}

	return false
}

func TrickPoints(plays []TrickPlay) int {
	pts := 0
	for _, p := range plays {
		pts += p.Card.Points()
	}
	return pts
}

func CanDeclareRoyals(hand []Card, trumpSuit *CardSuit, trumpRevealed bool, teamHasWonTrick bool) bool {
	if !trumpRevealed || trumpSuit == nil || !teamHasWonTrick {
		return false
	}

	hasKing := false
	hasQueen := false
	for _, c := range hand {
		if c.Suit == *trumpSuit {
			if c.Rank == RankKing {
				hasKing = true
			}
			if c.Rank == RankQueen {
				hasQueen = true
			}
		}
	}
	return hasKing && hasQueen
}

func CalculateRoundResult(
	bid BidInfo,
	team0Points int,
	team1Points int,
	royalsDeclaredByBidder bool,
	royalsDeclaredByOpponents bool,
	lastTrickWinnerTeam int,
	countLastTrick bool,
) RoundResult {
	biddingTeam := bid.Bidder.Team()
	biddingPoints := team0Points
	if biddingTeam == 1 {
		biddingPoints = team1Points
	}

	if countLastTrick && lastTrickWinnerTeam == biddingTeam {
		biddingPoints += 1
	}

	effectiveBid := bid.Amount
	if royalsDeclaredByBidder {
		effectiveBid -= 4
		if effectiveBid < 16 {
			effectiveBid = 16
		}
	}
	if royalsDeclaredByOpponents {
		effectiveBid += 4
		if effectiveBid > 28 {
			effectiveBid = 28
		}
	}

	won := biddingPoints >= effectiveBid

	multiplier := 1
	if bid.BidType == BidDouble {
		multiplier = 2
	} else if bid.BidType == BidRedouble {
		multiplier = 4
	}

	delta := multiplier
	// Underhalf penalty
	if !won && biddingPoints < (effectiveBid+1)/2 {
		delta = multiplier * 2
	}

	totalPoints := 28
	if countLastTrick {
		totalPoints = 29
	}
	opposingPoints := totalPoints - biddingPoints

	return RoundResult{
		BiddingTeam:               biddingTeam,
		Bid:                       bid.Amount,
		EffectiveBid:              effectiveBid,
		BiddingTeamPoints:         biddingPoints,
		OpposingTeamPoints:        opposingPoints,
		BiddingTeamWon:            won,
		GamePointDelta:            delta,
		BidType:                   bid.BidType,
		RoyalsDeclaredByBidder:     royalsDeclaredByBidder,
		RoyalsDeclaredByOpponents:  royalsDeclaredByOpponents,
	}
}
