package ai

import (
	"testing"
	"callbreak_server_go/pkg/models"
)

func TestBotAIBidding(t *testing.T) {
	// Hand with Spades A, K, Q, Hearts A
	strongHand := []models.PlayingCard{
		{Suit: models.Spades, Rank: models.Ace},
		{Suit: models.Spades, Rank: models.King},
		{Suit: models.Spades, Rank: models.Queen},
		{Suit: models.Hearts, Rank: models.Ace},
		{Suit: models.Clubs, Rank: models.Two},
	}
	bid := EstimateWins(strongHand)
	if bid < 4 {
		t.Fatalf("expected at least 4 wins estimated, got %d", bid)
	}

	weakHand := []models.PlayingCard{
		{Suit: models.Clubs, Rank: models.Two},
		{Suit: models.Clubs, Rank: models.Three},
		{Suit: models.Diamonds, Rank: models.Four},
	}
	weakBid := EstimateWins(weakHand)
	if weakBid != 1 {
		t.Fatalf("expected min bid of 1 for weak hand, got %d", weakBid)
	}
}

func TestBotAIChooseCard(t *testing.T) {
	hand := []models.PlayingCard{
		{Suit: models.Hearts, Rank: models.Two},
		{Suit: models.Hearts, Rank: models.Ace},
		{Suit: models.Spades, Rank: models.King},
	}
	// Trick led with Hearts Ten
	trick := []models.TrickPlay{
		{Seat: 0, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.Ten}},
	}
	// Needs more tricks: should play Hearts Ace to win
	card := ChooseCard(hand, trick, 3, 0)
	if card.Suit != models.Hearts || card.Rank != models.Ace {
		t.Fatalf("expected Hearts Ace, got %s", card.ID())
	}

	// Already met bid: should discard Hearts Two
	cardDump := ChooseCard(hand, trick, 2, 2)
	if cardDump.Suit != models.Hearts || cardDump.Rank != models.Two {
		t.Fatalf("expected Hearts Two (dump low), got %s", cardDump.ID())
	}
}
