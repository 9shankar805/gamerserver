package engine

import (
	"testing"
	"callbreak_server_go/pkg/models"
)

func TestDealHands(t *testing.T) {
	hands := DealHands()
	if len(hands) != 4 {
		t.Fatalf("expected 4 hands, got %d", len(hands))
	}
	seen := make(map[string]bool)
	for i, h := range hands {
		if len(h) != 13 {
			t.Fatalf("hand %d has %d cards, expected 13", i, len(h))
		}
		for _, c := range h {
			if seen[c.ID()] {
				t.Fatalf("duplicate card: %s", c.ID())
			}
			seen[c.ID()] = true
		}
	}
	if len(seen) != 52 {
		t.Fatalf("expected 52 unique cards, got %d", len(seen))
	}
}

func TestDetermineTrickWinner(t *testing.T) {
	// Lead Hearts 5, someone plays Hearts Ace -> Hearts Ace wins
	trick1 := []models.TrickPlay{
		{Seat: 0, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.Five}},
		{Seat: 1, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.Ace}},
		{Seat: 2, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.Seven}},
		{Seat: 3, Card: models.PlayingCard{Suit: models.Clubs, Rank: models.Ace}}, // Slough
	}
	if winner := DetermineTrickWinner(trick1); winner != 1 {
		t.Fatalf("trick 1 expected winner 1, got %d", winner)
	}

	// Lead Hearts, someone trumps with Spade 2 -> Spade 2 wins over Hearts Ace
	trick2 := []models.TrickPlay{
		{Seat: 0, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.King}},
		{Seat: 1, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.Ace}},
		{Seat: 2, Card: models.PlayingCard{Suit: models.Spades, Rank: models.Two}},
		{Seat: 3, Card: models.PlayingCard{Suit: models.Hearts, Rank: models.Three}},
	}
	if winner := DetermineTrickWinner(trick2); winner != 2 {
		t.Fatalf("trick 2 expected winner 2 (trump), got %d", winner)
	}

	// Higher trump wins over lower trump
	trick3 := []models.TrickPlay{
		{Seat: 0, Card: models.PlayingCard{Suit: models.Diamonds, Rank: models.Ten}},
		{Seat: 1, Card: models.PlayingCard{Suit: models.Spades, Rank: models.Five}},
		{Seat: 2, Card: models.PlayingCard{Suit: models.Spades, Rank: models.Queen}},
		{Seat: 3, Card: models.PlayingCard{Suit: models.Diamonds, Rank: models.Ace}},
	}
	if winner := DetermineTrickWinner(trick3); winner != 2 {
		t.Fatalf("trick 3 expected winner 2 (higher trump), got %d", winner)
	}
}

func TestScoreRound(t *testing.T) {
	bids := []int{3, 4, 2, 5}
	tricksWon := []int{4, 4, 1, 6} // +1 over, exact, -1 missed, +1 over

	scores := ScoreRound(bids, tricksWon)
	expected := []float64{3.1, 4.0, -2.0, 5.1}

	for i := 0; i < 4; i++ {
		if scores[i] != expected[i] {
			t.Fatalf("seat %d score mismatch: got %f, want %f", i, scores[i], expected[i])
		}
	}
}
