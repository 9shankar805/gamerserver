package twenty_nine

import (
	"fmt"
	"strings"
)

type CardSuit int

const (
	SuitSpades CardSuit = iota
	SuitHearts
	SuitDiamonds
	SuitClubs
)

func (s CardSuit) Symbol() string {
	switch s {
	case SuitSpades:
		return "♠"
	case SuitHearts:
		return "♥"
	case SuitDiamonds:
		return "♦"
	case SuitClubs:
		return "♣"
	default:
		return "?"
	}
}

func (s CardSuit) Name() string {
	switch s {
	case SuitSpades:
		return "Spades"
	case SuitHearts:
		return "Hearts"
	case SuitDiamonds:
		return "Diamonds"
	case SuitClubs:
		return "Clubs"
	default:
		return "Unknown"
	}
}

type CardRank int

const (
	RankSeven CardRank = iota
	RankEight
	RankQueen
	RankKing
	RankTen
	RankAce
	RankNine
	RankJack
)

func (r CardRank) ShortName() string {
	switch r {
	case RankJack:
		return "J"
	case RankNine:
		return "9"
	case RankAce:
		return "A"
	case RankTen:
		return "10"
	case RankKing:
		return "K"
	case RankQueen:
		return "Q"
	case RankEight:
		return "8"
	case RankSeven:
		return "7"
	default:
		return "?"
	}
}

func (r CardRank) Points() int {
	switch r {
	case RankJack:
		return 3
	case RankNine:
		return 2
	case RankAce:
		return 1
	case RankTen:
		return 1
	default:
		return 0
	}
}

func (r CardRank) RankValue() int {
	return int(r)
}

type Card struct {
	Suit CardSuit `json:"suit"`
	Rank CardRank `json:"rank"`
}

func (c Card) Points() int {
	return c.Rank.Points()
}

func (c Card) String() string {
	return fmt.Sprintf("%s%s", c.Rank.ShortName(), c.Suit.Symbol())
}

func (c Card) Equals(o Card) bool {
	return c.Suit == o.Suit && c.Rank == o.Rank
}

// ParseCard parses either string like "J♠", "9H", or rank/suit names
func ParseCard(raw string) (Card, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 0 {
		return Card{}, fmt.Errorf("empty card string")
	}

	var suit CardSuit
	var rankStr string

	if strings.HasSuffix(s, "♠") || strings.HasSuffix(s, "S") || strings.HasSuffix(s, "s") {
		suit = SuitSpades
		rankStr = s[:len(s)-len("♠")]
		if strings.HasSuffix(s, "S") || strings.HasSuffix(s, "s") {
			rankStr = s[:len(s)-1]
		}
	} else if strings.HasSuffix(s, "♥") || strings.HasSuffix(s, "H") || strings.HasSuffix(s, "h") {
		suit = SuitHearts
		rankStr = s[:len(s)-len("♥")]
		if strings.HasSuffix(s, "H") || strings.HasSuffix(s, "h") {
			rankStr = s[:len(s)-1]
		}
	} else if strings.HasSuffix(s, "♦") || strings.HasSuffix(s, "D") || strings.HasSuffix(s, "d") {
		suit = SuitDiamonds
		rankStr = s[:len(s)-len("♦")]
		if strings.HasSuffix(s, "D") || strings.HasSuffix(s, "d") {
			rankStr = s[:len(s)-1]
		}
	} else if strings.HasSuffix(s, "♣") || strings.HasSuffix(s, "C") || strings.HasSuffix(s, "c") {
		suit = SuitClubs
		rankStr = s[:len(s)-len("♣")]
		if strings.HasSuffix(s, "C") || strings.HasSuffix(s, "c") {
			rankStr = s[:len(s)-1]
		}
	} else {
		return Card{}, fmt.Errorf("unknown suit in card: %s", raw)
	}

	rankStr = strings.ToUpper(strings.TrimSpace(rankStr))
	var rank CardRank
	switch rankStr {
	case "J", "JACK":
		rank = RankJack
	case "9", "NINE":
		rank = RankNine
	case "A", "ACE":
		rank = RankAce
	case "10", "TEN":
		rank = RankTen
	case "K", "KING":
		rank = RankKing
	case "Q", "QUEEN":
		rank = RankQueen
	case "8", "EIGHT":
		rank = RankEight
	case "7", "SEVEN":
		rank = RankSeven
	default:
		return Card{}, fmt.Errorf("unknown rank: %s", rankStr)
	}

	return Card{Suit: suit, Rank: rank}, nil
}

type PlayerPosition int

const (
	PosSouth PlayerPosition = iota // Seat 0 (You / Human by default)
	PosWest                        // Seat 1
	PosNorth                       // Seat 2 (Partner of South)
	PosEast                        // Seat 3
)

func (p PlayerPosition) Team() int {
	if int(p)%2 == 0 {
		return 0 // South + North
	}
	return 1 // East + West
}

func (p PlayerPosition) Partner() PlayerPosition {
	switch p {
	case PosSouth:
		return PosNorth
	case PosNorth:
		return PosSouth
	case PosWest:
		return PosEast
	case PosEast:
		return PosWest
	default:
		return PosSouth
	}
}

type BidType int

const (
	BidNormal BidType = iota
	BidDouble
	BidRedouble
)

type TrumpType int

const (
	TrumpSuit TrumpType = iota
	TrumpSeventhCard
	TrumpJoker
)

type BidInfo struct {
	Amount  int            `json:"amount"` // 16 to 28
	Bidder  PlayerPosition `json:"bidder"` // 0 to 3
	BidType BidType        `json:"bidType"`
}

type TrickPlay struct {
	Player PlayerPosition `json:"player"`
	Card   Card           `json:"card"`
}

type SetScore struct {
	Team0Score int `json:"team0"` // -6 to +6 (positive = red pips, negative = black pips)
	Team1Score int `json:"team1"`
}

func (s *SetScore) ApplyWin(team int, delta int) {
	if team == 0 {
		s.Team0Score += delta
		if s.Team0Score > 6 {
			s.Team0Score = 6
		} else if s.Team0Score < -6 {
			s.Team0Score = -6
		}
	} else {
		s.Team1Score += delta
		if s.Team1Score > 6 {
			s.Team1Score = 6
		} else if s.Team1Score < -6 {
			s.Team1Score = -6
		}
	}
}

func (s *SetScore) IsGameOver() bool {
	return s.Team0Score >= 6 || s.Team0Score <= -6 || s.Team1Score >= 6 || s.Team1Score <= -6
}

func (s *SetScore) Winner() *int {
	if s.Team0Score >= 6 || s.Team1Score <= -6 {
		w := 0
		return &w
	}
	if s.Team1Score >= 6 || s.Team0Score <= -6 {
		w := 1
		return &w
	}
	return nil
}

type RoundResult struct {
	BiddingTeam               int     `json:"biddingTeam"`
	Bid                       int     `json:"bid"`
	EffectiveBid              int     `json:"effectiveBid"`
	BiddingTeamPoints         int     `json:"biddingTeamPoints"`
	OpposingTeamPoints        int     `json:"opposingTeamPoints"`
	BiddingTeamWon            bool    `json:"biddingTeamWon"`
	GamePointDelta            int     `json:"gamePointDelta"`
	BidType                   BidType `json:"bidType"`
	RoyalsDeclaredByBidder     bool    `json:"royalsDeclaredByBidder"`
	RoyalsDeclaredByOpponents  bool    `json:"royalsDeclaredByOpponents"`
}

type StakeLevel int

const (
	StakeFree StakeLevel = iota
	StakeBronze
	StakeSilver
	StakeGold
	StakePlatinum
)

func (s StakeLevel) EntryFee() int {
	switch s {
	case StakeFree:
		return 0
	case StakeBronze:
		return 50
	case StakeSilver:
		return 200
	case StakeGold:
		return 500
	case StakePlatinum:
		return 2000
	default:
		return 0
	}
}

func (s StakeLevel) Label() string {
	switch s {
	case StakeFree:
		return "Free"
	case StakeBronze:
		return "Bronze"
	case StakeSilver:
		return "Silver"
	case StakeGold:
		return "Gold"
	case StakePlatinum:
		return "Platinum"
	default:
		return "Unknown"
	}
}
