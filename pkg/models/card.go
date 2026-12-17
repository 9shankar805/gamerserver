package models

import (
	"fmt"
	"strconv"
	"strings"
)

type Suit int

const (
	Clubs Suit = iota
	Diamonds
	Hearts
	Spades
)

func (s Suit) Symbol() string {
	switch s {
	case Clubs:
		return "♣"
	case Diamonds:
		return "♦"
	case Hearts:
		return "♥"
	case Spades:
		return "♠"
	default:
		return "?"
	}
}

func (s Suit) Letter() string {
	switch s {
	case Clubs:
		return "C"
	case Diamonds:
		return "D"
	case Hearts:
		return "H"
	case Spades:
		return "S"
	default:
		return "?"
	}
}

func (s Suit) IsRed() bool {
	return s == Diamonds || s == Hearts
}

type Rank int

const (
	Two Rank = iota
	Three
	Four
	Five
	Six
	Seven
	Eight
	Nine
	Ten
	Jack
	Queen
	King
	Ace
)

func (r Rank) Value() int {
	return int(r) + 2
}

func (r Rank) Display() string {
	switch r {
	case Two, Three, Four, Five, Six, Seven, Eight, Nine, Ten:
		return strconv.Itoa(r.Value())
	case Jack:
		return "J"
	case Queen:
		return "Q"
	case King:
		return "K"
	case Ace:
		return "A"
	default:
		return "?"
	}
}

type PlayingCard struct {
	Suit Suit `json:"suit"`
	Rank Rank `json:"rank"`
}

func (c PlayingCard) ID() string {
	return fmt.Sprintf("%s%s", c.Rank.Display(), c.Suit.Letter())
}

func (c PlayingCard) IsTrump() bool {
	return c.Suit == Spades
}

func (c PlayingCard) Wire() string {
	return fmt.Sprintf("%d-%d", c.Suit, c.Rank)
}

func CardFromWire(s string) (PlayingCard, error) {
	parts := strings.Split(s, "-")
	if len(parts) != 2 {
		return PlayingCard{}, fmt.Errorf("invalid card wire format: %s", s)
	}
	suitInt, err := strconv.Atoi(parts[0])
	if err != nil {
		return PlayingCard{}, err
	}
	rankInt, err := strconv.Atoi(parts[1])
	if err != nil {
		return PlayingCard{}, err
	}
	return PlayingCard{
		Suit: Suit(suitInt),
		Rank: Rank(rankInt),
	}, nil
}

type TrickPlay struct {
	Seat int         `json:"seat"`
	Card PlayingCard `json:"card"`
}

type RoundResult struct {
	Round       int       `json:"round"`
	Bids        []int     `json:"bids"`
	TricksWon   []int     `json:"tricksWon"`
	Scores      []float64 `json:"scores"`
	TotalScores []float64 `json:"totalScores"`
}
