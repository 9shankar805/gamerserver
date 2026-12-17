package engine

import (
	"math"
	"math/rand"
	"sort"
	"time"
	"callbreak_server_go/pkg/models"
)

const (
	TotalRounds = 5
	MaxBid      = 10
	TrumpSuit   = models.Spades
)

func CreateDeck() []models.PlayingCard {
	deck := make([]models.PlayingCard, 0, 52)
	for suit := models.Clubs; suit <= models.Spades; suit++ {
		for rank := models.Two; rank <= models.Ace; rank++ {
			deck = append(deck, models.PlayingCard{Suit: suit, Rank: rank})
		}
	}
	return deck
}

func Shuffle(deck []models.PlayingCard, r *rand.Rand) []models.PlayingCard {
	if r == nil {
		r = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	shuffled := make([]models.PlayingCard, len(deck))
	copy(shuffled, deck)
	r.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})
	return shuffled
}

func SortHand(cards []models.PlayingCard) []models.PlayingCard {
	suitOrder := map[models.Suit]int{
		models.Spades:   0,
		models.Hearts:   1,
		models.Clubs:    2,
		models.Diamonds: 3,
	}

	sorted := make([]models.PlayingCard, len(cards))
	copy(sorted, cards)

	sort.Slice(sorted, func(i, j int) bool {
		si := suitOrder[sorted[i].Suit]
		sj := suitOrder[sorted[j].Suit]
		if si != sj {
			return si < sj
		}
		// High rank to low rank
		return sorted[i].Rank.Value() > sorted[j].Rank.Value()
	})

	return sorted
}

func DealHands() [][]models.PlayingCard {
	deck := Shuffle(CreateDeck(), nil)
	hands := make([][]models.PlayingCard, 4)
	for i := 0; i < 4; i++ {
		hands[i] = make([]models.PlayingCard, 0, 13)
	}
	for i := 0; i < 52; i++ {
		hands[i%4] = append(hands[i%4], deck[i])
	}
	for i := 0; i < 4; i++ {
		hands[i] = SortHand(hands[i])
	}
	return hands
}

func LegalBids() []int {
	bids := make([]int, MaxBid)
	for i := 0; i < MaxBid; i++ {
		bids[i] = i + 1
	}
	return bids
}

func IsLegalBid(value int) bool {
	return value >= 1 && value <= MaxBid
}

func GetLegalMoves(hand []models.PlayingCard, trick []models.TrickPlay) []models.PlayingCard {
	if len(trick) == 0 {
		res := make([]models.PlayingCard, len(hand))
		copy(res, hand)
		return res
	}

	leadSuit := trick[0].Card.Suit
	var followers []models.PlayingCard
	for _, c := range hand {
		if c.Suit == leadSuit {
			followers = append(followers, c)
		}
	}

	if len(followers) > 0 {
		return followers
	}

	res := make([]models.PlayingCard, len(hand))
	copy(res, hand)
	return res
}

func IsMoveLegal(hand []models.PlayingCard, trick []models.TrickPlay, card models.PlayingCard) bool {
	legal := GetLegalMoves(hand, trick)
	for _, c := range legal {
		if c == card {
			return true
		}
	}
	return false
}

func DetermineTrickWinner(trick []models.TrickPlay) int {
	if len(trick) == 0 {
		return 0
	}

	leadSuit := trick[0].Card.Suit
	var trumps []models.TrickPlay
	var leadCards []models.TrickPlay

	for _, t := range trick {
		if t.Card.Suit == TrumpSuit {
			trumps = append(trumps, t)
		} else if t.Card.Suit == leadSuit {
			leadCards = append(leadCards, t)
		}
	}

	pool := trumps
	if len(pool) == 0 {
		pool = leadCards
	}
	if len(pool) == 0 {
		return trick[0].Seat
	}

	winner := pool[0]
	for _, t := range pool[1:] {
		if t.Card.Rank.Value() > winner.Card.Rank.Value() {
			winner = t
		}
	}
	return winner.Seat
}

func Round1dp(v float64) float64 {
	return math.Round(v*10.0) / 10.0
}

func ScoreRound(bids []int, tricksWon []int) []float64 {
	scores := make([]float64, 4)
	for i := 0; i < 4; i++ {
		bid := bids[i]
		won := tricksWon[i]
		if won >= bid {
			over := won - bid
			scores[i] = Round1dp(float64(bid) + float64(over)*0.1)
		} else {
			scores[i] = -float64(bid)
		}
	}
	return scores
}
