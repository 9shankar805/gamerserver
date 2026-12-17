package game

import (
	"fmt"
	"sync"
	"time"

	"callbreak_server_go/pkg/ai"
	"callbreak_server_go/pkg/engine"
	"callbreak_server_go/pkg/models"
	"callbreak_server_go/pkg/protocol"
	"callbreak_server_go/pkg/room"
)

type GamePhase int

const (
	PhaseIdle GamePhase = iota
	PhaseBidding
	PhasePlaying
	PhaseTrickReveal
	PhaseRoundEnd
	PhaseGameOver
)

type PlayerState struct {
	Seat       int
	Name       string
	AvatarPath string
	IsHuman    bool
	Hand       []models.PlayingCard
	Bid        *int
	TricksWon  int
}

type ServerGame struct {
	mu           sync.Mutex
	Room         *room.GameRoom
	Players      [4]*PlayerState
	CurrentRound int
	Dealer       int
	TurnSeat     int
	Phase        GamePhase
	CurrentTrick []models.TrickPlay
	TotalScores  [4]float64
	RoundHistory []models.RoundResult
	disposed     bool
	pendingTimer *time.Timer
}

func NewServerGame(r *room.GameRoom) *ServerGame {
	g := &ServerGame{
		Room:         r,
		CurrentRound: 0,
		Dealer:       0,
		TurnSeat:     0,
		Phase:        PhaseIdle,
		CurrentTrick: make([]models.TrickPlay, 0),
		RoundHistory: make([]models.RoundResult, 0),
	}
	r.Game = g
	return g
}

func (g *ServerGame) StartGame() {
	g.mu.Lock()
	defer g.mu.Unlock()

	for i := 0; i < 4; i++ {
		cp := g.Room.Seats[i]
		if cp != nil {
			g.Players[i] = &PlayerState{
				Seat:       i,
				Name:       cp.DisplayName,
				AvatarPath: cp.AvatarPath,
				IsHuman:    true,
			}
		} else {
			g.Players[i] = &PlayerState{
				Seat:       i,
				Name:       fmt.Sprintf("Bot %d", i+1),
				AvatarPath: "",
				IsHuman:    false,
			}
		}
	}

	g.TotalScores = [4]float64{0, 0, 0, 0}
	g.RoundHistory = make([]models.RoundResult, 0)
	g.CurrentRound = 0
	g.Dealer = 0

	g.startRoundLocked()
}

func (g *ServerGame) startRoundLocked() {
	g.CurrentRound++
	hands := engine.DealHands()

	for i := 0; i < 4; i++ {
		g.Players[i].Hand = hands[i]
		g.Players[i].Bid = nil
		g.Players[i].TricksWon = 0
	}
	g.CurrentTrick = make([]models.TrickPlay, 0)

	// Send private hands to each connected player
	for i := 0; i < 4; i++ {
		if cp := g.Room.Seats[i]; cp != nil {
			msg, _ := protocol.EncodeDealHand(g.Players[i].Hand, g.Dealer, g.CurrentRound)
			cp.Send(msg)
		}
	}

	g.Phase = PhaseBidding
	g.TurnSeat = (g.Dealer + 1) % 4
	g.advanceBidLocked()
}

func (g *ServerGame) advanceBidLocked() {
	if g.Phase != PhaseBidding || g.disposed {
		return
	}

	curPlayer := g.Players[g.TurnSeat]
	seat := g.TurnSeat
	if curPlayer.IsHuman {
		cp := g.Room.Seats[g.TurnSeat]
		if cp != nil {
			suggested := ai.EstimateWins(curPlayer.Hand)
			msg, _ := protocol.EncodeYourTurnBid(suggested)
			cp.Send(msg)
		}
		// 15 seconds human bidding timeout: auto-bid with AI fallback
		g.scheduleAction(15*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhaseBidding || g.TurnSeat != seat || g.disposed {
				return
			}
			var bidsSoFar []int
			for _, p := range g.Players {
				if p.Bid != nil {
					bidsSoFar = append(bidsSoFar, *p.Bid)
				}
			}
			botBid := ai.ChooseBid(curPlayer.Hand, bidsSoFar)
			g.acceptBidLocked(seat, botBid)
		})
	} else {
		// Bot bids after short realistic delay
		g.scheduleAction(700*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhaseBidding || g.TurnSeat != seat || g.disposed {
				return
			}
			var bidsSoFar []int
			for _, p := range g.Players {
				if p.Bid != nil {
					bidsSoFar = append(bidsSoFar, *p.Bid)
				}
			}
			botBid := ai.ChooseBid(curPlayer.Hand, bidsSoFar)
			g.acceptBidLocked(seat, botBid)
		})
	}
}

func (g *ServerGame) AcceptHumanBid(seat int, value int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.Phase != PhaseBidding || seat != g.TurnSeat {
		return
	}
	if !engine.IsLegalBid(value) {
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
	g.acceptBidLocked(seat, value)
}

func (g *ServerGame) acceptBidLocked(seat int, value int) {
	g.Players[seat].Bid = &value

	// Broadcast bid
	msg, _ := protocol.EncodeBidPlaced(seat, value)
	g.Room.Broadcast(msg)

	allBid := true
	for _, p := range g.Players {
		if p.Bid == nil {
			allBid = false
			break
		}
	}

	if allBid {
		g.Phase = PhasePlaying
		g.TurnSeat = (g.Dealer + 1) % 4
		g.advancePlayLocked()
	} else {
		g.TurnSeat = (g.TurnSeat + 1) % 4
		g.advanceBidLocked()
	}
}

func (g *ServerGame) advancePlayLocked() {
	if g.Phase != PhasePlaying || g.disposed {
		return
	}

	curPlayer := g.Players[g.TurnSeat]
	seat := g.TurnSeat
	if curPlayer.IsHuman {
		cp := g.Room.Seats[g.TurnSeat]
		if cp != nil {
			legal := engine.GetLegalMoves(curPlayer.Hand, g.CurrentTrick)
			wireMoves := make([]string, len(legal))
			for i, c := range legal {
				wireMoves[i] = c.Wire()
			}
			msg, _ := protocol.EncodeYourTurnPlay(wireMoves)
			cp.Send(msg)
		}
		// 15 seconds human play timeout: auto-play best legal move with AI fallback
		g.scheduleAction(15*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhasePlaying || g.TurnSeat != seat || g.disposed {
				return
			}
			bid := 1
			if curPlayer.Bid != nil {
				bid = *curPlayer.Bid
			}
			card := ai.ChooseCard(curPlayer.Hand, g.CurrentTrick, bid, curPlayer.TricksWon)
			g.acceptCardLocked(seat, card)
		})
	} else {
		g.scheduleAction(900*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhasePlaying || g.TurnSeat != seat || g.disposed {
				return
			}
			bid := 1
			if curPlayer.Bid != nil {
				bid = *curPlayer.Bid
			}
			card := ai.ChooseCard(curPlayer.Hand, g.CurrentTrick, bid, curPlayer.TricksWon)
			g.acceptCardLocked(seat, card)
		})
	}
}

func (g *ServerGame) AcceptHumanCard(seat int, card models.PlayingCard) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.Phase != PhasePlaying || seat != g.TurnSeat {
		return
	}
	if !engine.IsMoveLegal(g.Players[seat].Hand, g.CurrentTrick, card) {
		if cp := g.Room.Seats[seat]; cp != nil {
			errMsg, _ := protocol.EncodeError("Illegal move.")
			cp.Send(errMsg)
		}
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
	g.acceptCardLocked(seat, card)
}

func (g *ServerGame) acceptCardLocked(seat int, card models.PlayingCard) {
	// Remove from hand
	newHand := make([]models.PlayingCard, 0, len(g.Players[seat].Hand)-1)
	for _, c := range g.Players[seat].Hand {
		if c != card {
			newHand = append(newHand, c)
		}
	}
	g.Players[seat].Hand = newHand

	g.CurrentTrick = append(g.CurrentTrick, models.TrickPlay{Seat: seat, Card: card})

	// Broadcast played card
	msg, _ := protocol.EncodeCardPlayed(seat, card.Wire())
	g.Room.Broadcast(msg)

	if len(g.CurrentTrick) == 4 {
		// Trick finished
		winnerSeat := engine.DetermineTrickWinner(g.CurrentTrick)
		g.Players[winnerSeat].TricksWon++

		playsWire := make([]protocol.TrickPlayWire, 4)
		for i, tp := range g.CurrentTrick {
			playsWire[i] = protocol.TrickPlayWire{Seat: tp.Seat, Card: tp.Card.Wire()}
		}
		tricksWon := []int{
			g.Players[0].TricksWon,
			g.Players[1].TricksWon,
			g.Players[2].TricksWon,
			g.Players[3].TricksWon,
		}

		trickMsg, _ := protocol.EncodeTrickComplete(playsWire, winnerSeat, tricksWon)
		g.Room.Broadcast(trickMsg)

		g.CurrentTrick = make([]models.TrickPlay, 0)
		g.TurnSeat = winnerSeat

		// Check if round finished
		if len(g.Players[0].Hand) == 0 {
			g.scheduleAction(1200*time.Millisecond, func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				g.finishRoundLocked()
			})
		} else {
			g.scheduleAction(1200*time.Millisecond, func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				g.advancePlayLocked()
			})
		}
	} else {
		g.TurnSeat = (g.TurnSeat + 1) % 4
		g.advancePlayLocked()
	}
}

func (g *ServerGame) finishRoundLocked() {
	bids := make([]int, 4)
	tricksWon := make([]int, 4)
	for i := 0; i < 4; i++ {
		if g.Players[i].Bid != nil {
			bids[i] = *g.Players[i].Bid
		}
		tricksWon[i] = g.Players[i].TricksWon
	}

	scores := engine.ScoreRound(bids, tricksWon)
	for i := 0; i < 4; i++ {
		g.TotalScores[i] = engine.Round1dp(g.TotalScores[i] + scores[i])
	}

	totScores := make([]float64, 4)
	copy(totScores, g.TotalScores[:])

	result := models.RoundResult{
		Round:       g.CurrentRound,
		Bids:        bids,
		TricksWon:   tricksWon,
		Scores:      scores,
		TotalScores: totScores,
	}
	g.RoundHistory = append(g.RoundHistory, result)

	msg, _ := protocol.EncodeRoundEnd(result)
	g.Room.Broadcast(msg)

	if g.CurrentRound >= engine.TotalRounds {
		g.scheduleAction(2000*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.finishGameLocked()
		})
	} else {
		g.scheduleAction(3000*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.Dealer = (g.Dealer + 1) % 4
			g.startRoundLocked()
		})
	}
}

func (g *ServerGame) finishGameLocked() {
	g.Phase = PhaseGameOver
	maxScore := g.TotalScores[0]
	winnerSeat := 0
	for i := 1; i < 4; i++ {
		if g.TotalScores[i] > maxScore {
			maxScore = g.TotalScores[i]
			winnerSeat = i
		}
	}

	lastResult := g.RoundHistory[len(g.RoundHistory)-1]
	msg, _ := protocol.EncodeGameOver(lastResult, winnerSeat)
	g.Room.Broadcast(msg)
	g.Dispose()
}

func (g *ServerGame) HandleEmote(seat int, emote string) {
	msg, _ := protocol.EncodeEmote(seat, emote)
	g.Room.BroadcastExcept(seat, msg)
}

func (g *ServerGame) ReplaceWithBot(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if seat >= 0 && seat < 4 && g.Players[seat] != nil {
		g.Players[seat].IsHuman = false
		g.Players[seat].Name = fmt.Sprintf("Bot %d", seat+1)

		if g.pendingTimer != nil {
			g.pendingTimer.Stop()
			g.pendingTimer = nil
		}

		if g.Phase == PhaseBidding && g.TurnSeat == seat {
			g.advanceBidLocked()
		} else if g.Phase == PhasePlaying && g.TurnSeat == seat {
			g.advancePlayLocked()
		}
	}
}

func (g *ServerGame) scheduleAction(delay time.Duration, action func()) {
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
	}
	g.pendingTimer = time.AfterFunc(delay, func() {
		g.mu.Lock()
		disposed := g.disposed
		g.mu.Unlock()
		if !disposed {
			action()
		}
	})
}

func (g *ServerGame) Dispose() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.disposed = true
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
}
