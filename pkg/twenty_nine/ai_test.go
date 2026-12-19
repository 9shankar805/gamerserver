package twenty_nine

import "testing"

func TestBotDoesNotOverbidPartnerUnnecessarily(t *testing.T) {
	hand := []Card{
		{Suit: SuitSpades, Rank: RankJack},
		{Suit: SuitSpades, Rank: RankNine},
		{Suit: SuitHearts, Rank: RankSeven},
		{Suit: SuitClubs, Rank: RankEight},
	}
	highBid := BidInfo{Amount: 16, Bidder: PosSouth, BidType: BidNormal}
	// Seat 2 (North) is South's partner; should not outbid partner by 1
	if _, shouldBid := ShouldBotBid(hand, 2, highBid, 17); shouldBid {
		t.Fatalf("bot should not unnecessarily outbid its own partner")
	}
	// Seat 1 (West) is opponent; should compete
	if bid, shouldBid := ShouldBotBid(hand, 1, highBid, 17); !shouldBid || bid != 17 {
		t.Fatalf("opponent bot should bid 17, got (%d, %v)", bid, shouldBid)
	}
}

func TestBotSmartTrumpReveal(t *testing.T) {
	trump := SuitSpades
	trickPartnerWinning := []TrickPlay{
		{Player: PosSouth, Card: Card{Suit: SuitHearts, Rank: RankJack}},
		{Player: PosWest, Card: Card{Suit: SuitHearts, Rank: RankSeven}},
	}
	handWithTrump := []Card{
		{Suit: SuitSpades, Rank: RankSeven},
		{Suit: SuitClubs, Rank: RankEight},
	}
	// North (PosNorth, partner of South) should NOT reveal trump when South is winning with Jack
	if ShouldRevealTrump(handWithTrump, trickPartnerWinning, &trump, PosNorth) {
		t.Fatalf("bot should not reveal trump when partner is winning with Jack")
	}

	// West (PosWest) has no trumps: should NOT reveal trump
	trickOpponentWinning := []TrickPlay{
		{Player: PosSouth, Card: Card{Suit: SuitHearts, Rank: RankAce}},
	}
	handNoTrump := []Card{
		{Suit: SuitClubs, Rank: RankSeven},
		{Suit: SuitDiamonds, Rank: RankEight},
	}
	if ShouldRevealTrump(handNoTrump, trickOpponentWinning, &trump, PosWest) {
		t.Fatalf("bot should not reveal trump when holding zero trumps")
	}

	// West holds trump and South is winning with Ace: should reveal trump to ruff
	if !ShouldRevealTrump(handWithTrump, trickOpponentWinning, &trump, PosWest) {
		t.Fatalf("bot should reveal trump to ruff opponent's Ace")
	}
}

func TestBotPrefersNonTrumpWinnerAndSavesTrump(t *testing.T) {
	trump := SuitSpades
	trick := []TrickPlay{
		{Player: PosSouth, Card: Card{Suit: SuitHearts, Rank: RankAce}},
	}
	legal := []Card{
		{Suit: SuitHearts, Rank: RankJack},
		{Suit: SuitSpades, Rank: RankNine},
	}
	chosen := PickCardToPlay(legal, legal, trick, &trump, true, PosWest)
	if chosen.Suit != SuitHearts || chosen.Rank != RankJack {
		t.Fatalf("expected bot to win with Jack of Hearts instead of spending trump, got %+v", chosen)
	}
}
