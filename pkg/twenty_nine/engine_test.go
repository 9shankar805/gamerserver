package twenty_nine

import (
	"testing"
)

func TestDeckAndPoints(t *testing.T) {
	deck := NewDeck()
	if len(deck) != 32 {
		t.Fatalf("expected 32 cards, got %d", len(deck))
	}

	totalPoints := 0
	for _, c := range deck {
		totalPoints += c.Points()
	}
	if totalPoints != 28 {
		t.Fatalf("expected 28 total points in 29 cards deck, got %d", totalPoints)
	}
}

func TestDealPhases(t *testing.T) {
	first4, second4 := DealPhases()
	for i := 0; i < 4; i++ {
		if len(first4[i]) != 4 {
			t.Errorf("expected 4 cards in first pack for player %d, got %d", i, len(first4[i]))
		}
		if len(second4[i]) != 4 {
			t.Errorf("expected 4 cards in second pack for player %d, got %d", i, len(second4[i]))
		}
	}
}

func TestTrickWinner(t *testing.T) {
	// Led suit Hearts: 7H vs 9H vs AH vs JH -> Jack of Hearts wins
	plays := []TrickPlay{
		{Player: PosSouth, Card: Card{Suit: SuitHearts, Rank: RankSeven}},
		{Player: PosWest, Card: Card{Suit: SuitHearts, Rank: RankNine}},
		{Player: PosNorth, Card: Card{Suit: SuitHearts, Rank: RankAce}},
		{Player: PosEast, Card: Card{Suit: SuitHearts, Rank: RankJack}},
	}
	winner := DetermineTrickWinner(plays, SuitHearts, nil, false)
	if winner != PosEast {
		t.Fatalf("expected East (Jack of Hearts) to win, got %d", winner)
	}

	// Trump Spades revealed: 7H vs JH vs 7S (Trump) vs 9S (Trump) -> 9 of Spades (higher trump rank) wins
	trump := SuitSpades
	playsWithTrump := []TrickPlay{
		{Player: PosSouth, Card: Card{Suit: SuitHearts, Rank: RankSeven}},
		{Player: PosWest, Card: Card{Suit: SuitHearts, Rank: RankJack}}, // high hearts
		{Player: PosNorth, Card: Card{Suit: SuitSpades, Rank: RankSeven}}, // small trump
		{Player: PosEast, Card: Card{Suit: SuitSpades, Rank: RankNine}},   // high trump
	}
	trumpWinner := DetermineTrickWinner(playsWithTrump, SuitHearts, &trump, true)
	if trumpWinner != PosEast {
		t.Fatalf("expected East (9 of Spades trump) to win, got %d", trumpWinner)
	}
}

func TestRoyalsAndScoring(t *testing.T) {
	trump := SuitHearts
	handWithRoyals := []Card{
		{Suit: SuitHearts, Rank: RankKing},
		{Suit: SuitHearts, Rank: RankQueen},
		{Suit: SuitSpades, Rank: RankJack},
	}
	if !CanDeclareRoyals(handWithRoyals, &trump, true, true) {
		t.Fatalf("expected player to be able to declare Royals")
	}

	bid := BidInfo{Amount: 18, Bidder: PosSouth, BidType: BidNormal}
	res := CalculateRoundResult(bid, 20, 8, true, false, 0, false)
	if !res.BiddingTeamWon {
		t.Fatalf("expected bidding team to win")
	}
	// Effective bid should be 18 - 4 = 14 -> clamped to 16
	if res.EffectiveBid != 16 {
		t.Fatalf("expected effective bid 16, got %d", res.EffectiveBid)
	}
}
