package twenty_nine

import (
	"fmt"
	"sync"
	"time"
)

type GamePhase29 int

const (
	PhaseIdle29 GamePhase29 = iota
	PhaseBidding29
	PhaseTrumpSelection29
	PhasePlaying29
	PhaseTrickReveal29
	PhaseRoundEnd29
	PhaseGameOver29
)

type PlayerState29 struct {
	Seat       int
	Name       string
	AvatarPath string
	IsHuman    bool
	Hand       []Card
	FirstFour  []Card
	TricksWon  int
}

type ServerGame29 struct {
	mu                         sync.Mutex
	Room                       *GameRoom
	Players                    [4]*PlayerState29
	Dealer                     int
	CurrentRound               int
	Phase                      GamePhase29
	HighBid                    BidInfo
	PassedPlayers              map[int]bool
	BiddingTurn                int
	TrumpSuit                  *CardSuit
	TrumpRevealed              bool
	TrumpRevealedBySeat        int
	Team0Points                int
	Team1Points                int
	CurrentTrick               []TrickPlay
	TurnSeat                   int
	TricksPlayed               int
	RoyalsDeclaredByBidder     bool
	RoyalsDeclaredByOpponents  bool
	SetScore                   SetScore
	SecondPacks                [4][]Card
	disposed                   bool
	pendingTimer               *time.Timer
}

func NewServerGame29(r *GameRoom) *ServerGame29 {
	g := &ServerGame29{
		Room:          r,
		CurrentRound:  0,
		Dealer:        0,
		Phase:         PhaseIdle29,
		PassedPlayers: make(map[int]bool),
		CurrentTrick:  make([]TrickPlay, 0),
		SetScore:      SetScore{Team0Score: 0, Team1Score: 0},
	}
	r.Game = g
	return g
}

func (g *ServerGame29) StartGame() {
	g.mu.Lock()
	defer g.mu.Unlock()

	for i := 0; i < 4; i++ {
		cp := g.Room.Seats[i]
		if cp != nil {
			g.Players[i] = &PlayerState29{
				Seat:       i,
				Name:       cp.DisplayName,
				AvatarPath: cp.AvatarPath,
				IsHuman:    true,
			}
		} else {
			g.Players[i] = &PlayerState29{
				Seat:       i,
				Name:       fmt.Sprintf("Bot %d", i+1),
				AvatarPath: "",
				IsHuman:    false,
			}
		}
	}

	g.CurrentRound = 0
	g.Dealer = 0
	g.SetScore = SetScore{Team0Score: 0, Team1Score: 0}
	g.startRoundLocked()
}

func (g *ServerGame29) startRoundLocked() {
	g.CurrentRound++
	g.Phase = PhaseBidding29
	g.HighBid = BidInfo{Amount: 16, Bidder: -1, BidType: BidNormal}
	g.PassedPlayers = make(map[int]bool)
	g.TrumpSuit = nil
	g.TrumpRevealed = false
	g.TrumpRevealedBySeat = -1
	g.Team0Points = 0
	g.Team1Points = 0
	g.TricksPlayed = 0
	g.CurrentTrick = make([]TrickPlay, 0)
	g.RoyalsDeclaredByBidder = false
	g.RoyalsDeclaredByOpponents = false

	first4, second4 := DealPhases()
	g.SecondPacks = second4

	for i := 0; i < 4; i++ {
		g.Players[i].FirstFour = first4[i]
		g.Players[i].Hand = make([]Card, len(first4[i]))
		copy(g.Players[i].Hand, first4[i])
		g.Players[i].TricksWon = 0

		cp := g.Room.Seats[i]
		if cp != nil {
			dealMsg, _ := EncodeDealFirstHand(first4[i], g.Dealer, g.CurrentRound)
			cp.Send(dealMsg)
		}
	}

	g.BiddingTurn = (g.Dealer + 1) % 4
	g.promptBiddingTurnLocked()
}

func (g *ServerGame29) promptBiddingTurnLocked() {
	// Check if auction is complete
	if len(g.PassedPlayers) >= 3 && g.HighBid.Bidder >= 0 {
		g.finishBiddingLocked()
		return
	}
	if len(g.PassedPlayers) >= 4 {
		// All passed: dealer forced to bid 16
		g.HighBid = BidInfo{Amount: 16, Bidder: PlayerPosition(g.Dealer), BidType: BidNormal}
		g.finishBiddingLocked()
		return
	}
	if g.HighBid.Amount >= 28 {
		g.finishBiddingLocked()
		return
	}

	// Skip players who already passed
	for g.PassedPlayers[g.BiddingTurn] {
		g.BiddingTurn = (g.BiddingTurn + 1) % 4
	}

	turnPlayer := g.Players[g.BiddingTurn]
	minBid := g.HighBid.Amount
	if g.HighBid.Bidder >= 0 {
		minBid++
	}
	if minBid < 16 {
		minBid = 16
	}

	seat := g.BiddingTurn
	if turnPlayer.IsHuman {
		turnBroadcast, _ := EncodeTurnChanged(seat, "bidding", 30)
		g.Room.Broadcast(turnBroadcast)
		cp := g.Room.Seats[g.BiddingTurn]
		if cp != nil {
			sug, _ := EvaluateHandStrength(turnPlayer.Hand)
			turnMsg, _ := EncodeYourTurnBid(g.HighBid.Amount, minBid, sug, 30)
			cp.Send(turnMsg)
		}
		// 30 seconds human bidding timeout: auto-pass
		g.scheduleAction(30*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhaseBidding29 || g.BiddingTurn != seat || g.disposed {
				return
			}
			g.applyPassLocked(seat)
		})
	} else {
		g.scheduleAction(700*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhaseBidding29 || g.BiddingTurn != seat || g.disposed {
				return
			}
			botBid, shouldBid := ShouldBotBid(turnPlayer.Hand, seat, g.HighBid, minBid)
			if shouldBid {
				g.applyBidLocked(seat, botBid, int(BidNormal))
			} else {
				g.applyPassLocked(seat)
			}
		})
	}
}

func (g *ServerGame29) applyBidLocked(seat int, bid int, bidType int) {
	g.HighBid = BidInfo{
		Amount:  bid,
		Bidder:  PlayerPosition(seat),
		BidType: BidType(bidType),
	}
	bidMsg, _ := EncodeBidPlaced(seat, bid, bidType)
	g.Room.Broadcast(bidMsg)

	g.BiddingTurn = (g.BiddingTurn + 1) % 4
	g.promptBiddingTurnLocked()
}

func (g *ServerGame29) applyPassLocked(seat int) {
	g.PassedPlayers[seat] = true
	passMsg, _ := EncodePassPlaced(seat)
	g.Room.Broadcast(passMsg)

	g.BiddingTurn = (g.BiddingTurn + 1) % 4
	g.promptBiddingTurnLocked()
}

func (g *ServerGame29) finishBiddingLocked() {
	g.Phase = PhaseTrumpSelection29
	completeMsg, _ := EncodeBiddingComplete(int(g.HighBid.Bidder), g.HighBid.Amount, int(g.HighBid.BidType))
	g.Room.Broadcast(completeMsg)

	bidderSeat := int(g.HighBid.Bidder)
	bidder := g.Players[bidderSeat]

	if bidder.IsHuman {
		turnBroadcast, _ := EncodeTurnChanged(bidderSeat, "trump_selection", 30)
		g.Room.Broadcast(turnBroadcast)
		cp := g.Room.Seats[bidderSeat]
		if cp != nil {
			selMsg, _ := EncodeYourTurnTrumpSelect(30)
			cp.Send(selMsg)
		}
		// 30 seconds human trump selection timeout: auto-pick strongest suit
		g.scheduleAction(30*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhaseTrumpSelection29 || g.disposed {
				return
			}
			trump := PickTrumpSuit(bidder.Hand)
			g.applyTrumpSelectedLocked(int(trump))
		})
	} else {
		g.scheduleAction(600*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhaseTrumpSelection29 || g.disposed {
				return
			}
			trump := PickTrumpSuit(bidder.Hand)
			g.applyTrumpSelectedLocked(int(trump))
		})
	}
}

func (g *ServerGame29) applyTrumpSelectedLocked(suit int) {
	tSuit := CardSuit(suit)
	g.TrumpSuit = &tSuit

	// Inform everyone trump has been chosen
	selectedMsg, _ := EncodeTrumpSelected(int(g.HighBid.Bidder), nil)
	g.Room.Broadcast(selectedMsg)

	// Now deal second 4 cards to everyone (all 8 cards)
	for i := 0; i < 4; i++ {
		g.Players[i].Hand = append(g.Players[i].Hand, g.SecondPacks[i]...)
		cp := g.Room.Seats[i]
		if cp != nil {
			deal2Msg, _ := EncodeDealSecondHand(g.Players[i].Hand)
			cp.Send(deal2Msg)
		}
	}

	g.Phase = PhasePlaying29
	g.TurnSeat = (g.Dealer + 1) % 4
	g.promptPlayTurnLocked()
}

func (g *ServerGame29) promptPlayTurnLocked() {
	if g.Phase != PhasePlaying29 {
		return
	}

	turnPlayer := g.Players[g.TurnSeat]
	legal := LegalCards(turnPlayer.Hand, g.CurrentTrick, g.TrumpSuit, g.TrumpRevealed)

	canReveal := !g.TrumpRevealed && len(g.CurrentTrick) > 0
	if canReveal {
		ledSuit := g.CurrentTrick[0].Card.Suit
		hasLed := false
		for _, c := range turnPlayer.Hand {
			if c.Suit == ledSuit {
				hasLed = true
				break
			}
		}
		canReveal = !hasLed
	}

	canRoyals := CanDeclareRoyals(turnPlayer.Hand, g.TrumpSuit, g.TrumpRevealed, turnPlayer.TricksWon > 0)

	seat := g.TurnSeat
	if turnPlayer.IsHuman {
		turnBroadcast, _ := EncodeTurnChanged(seat, "playing", 30)
		g.Room.Broadcast(turnBroadcast)
		cp := g.Room.Seats[g.TurnSeat]
		if cp != nil {
			turnMsg, _ := EncodeYourTurnPlay(legal, canReveal, canRoyals, 30)
			cp.Send(turnMsg)
		}
		// 30 seconds human card play timeout: auto-play best legal move with AI fallback
		g.scheduleAction(30*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhasePlaying29 || g.TurnSeat != seat || g.disposed {
				return
			}
			if canReveal && !g.TrumpRevealed {
				g.applyTrumpRevealLocked(seat)
			}
			card := PickCardToPlay(
				turnPlayer.Hand,
				legal,
				g.CurrentTrick,
				g.TrumpSuit,
				g.TrumpRevealed,
				PlayerPosition(seat),
			)
			g.applyCardPlayLocked(seat, card)
		})
	} else {
		g.scheduleAction(650*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.Phase != PhasePlaying29 || g.TurnSeat != seat || g.disposed {
				return
			}
			// Smart trump reveal: only reveal when bot has trump and needs to ruff
			if canReveal && !g.TrumpRevealed &&
				ShouldRevealTrump(turnPlayer.Hand, g.CurrentTrick, g.TrumpSuit, PlayerPosition(seat)) {
				g.applyTrumpRevealLocked(seat)
				legal = LegalCards(turnPlayer.Hand, g.CurrentTrick, g.TrumpSuit, g.TrumpRevealed)
			}
			// Auto-declare Royals (K+Q of trump) for 4-point bid advantage
			if CanDeclareRoyals(turnPlayer.Hand, g.TrumpSuit, g.TrumpRevealed, turnPlayer.TricksWon > 0) {
				g.applyRoyalsLocked(seat)
			}
			card := PickCardToPlay(
				turnPlayer.Hand,
				legal,
				g.CurrentTrick,
				g.TrumpSuit,
				g.TrumpRevealed,
				PlayerPosition(seat),
			)
			g.applyCardPlayLocked(seat, card)
		})
	}
}

func (g *ServerGame29) applyCardPlayLocked(seat int, card Card) {
	player := g.Players[seat]

	// Remove from hand
	for i, c := range player.Hand {
		if c.Equals(card) {
			player.Hand = append(player.Hand[:i], player.Hand[i+1:]...)
			break
		}
	}

	g.CurrentTrick = append(g.CurrentTrick, TrickPlay{
		Player: PlayerPosition(seat),
		Card:   card,
	})

	cardMsg, _ := EncodeCardPlayed(seat, card)
	g.Room.Broadcast(cardMsg)

	if len(g.CurrentTrick) == 4 {
		g.resolveTrickLocked()
	} else {
		g.TurnSeat = (g.TurnSeat + 1) % 4
		g.promptPlayTurnLocked()
	}
}

func (g *ServerGame29) resolveTrickLocked() {
	g.Phase = PhaseTrickReveal29
	ledSuit := g.CurrentTrick[0].Card.Suit
	winnerPos := DetermineTrickWinner(g.CurrentTrick, ledSuit, g.TrumpSuit, g.TrumpRevealed)
	winnerSeat := int(winnerPos)
	pts := TrickPoints(g.CurrentTrick)

	g.Players[winnerSeat].TricksWon++
	if winnerPos.Team() == 0 {
		g.Team0Points += pts
	} else {
		g.Team1Points += pts
	}

	g.TricksPlayed++

	trickMsg, _ := EncodeTrickComplete(g.CurrentTrick, winnerSeat, pts, g.Team0Points, g.Team1Points)
	g.Room.Broadcast(trickMsg)

	g.scheduleBot(1500*time.Millisecond, func() {
		g.mu.Lock()
		defer g.mu.Unlock()

		g.CurrentTrick = make([]TrickPlay, 0)
		g.TurnSeat = winnerSeat

		if g.TricksPlayed >= 8 {
			g.finishRoundLocked(winnerPos.Team())
		} else {
			g.Phase = PhasePlaying29
			g.promptPlayTurnLocked()
		}
	})
}

func (g *ServerGame29) finishRoundLocked(lastTrickWinnerTeam int) {
	g.Phase = PhaseRoundEnd29

	res := CalculateRoundResult(
		g.HighBid,
		g.Team0Points,
		g.Team1Points,
		g.RoyalsDeclaredByBidder,
		g.RoyalsDeclaredByOpponents,
		lastTrickWinnerTeam,
		true, // count last trick
	)

	g.SetScore.ApplyWin(res.BiddingTeam, res.GamePointDelta)
	if !res.BiddingTeamWon {
		// Opponents score
		g.SetScore.ApplyWin(1-res.BiddingTeam, res.GamePointDelta)
	}

	endMsg, _ := EncodeRoundEnd(res, g.SetScore)
	g.Room.Broadcast(endMsg)

	if g.SetScore.IsGameOver() {
		g.Phase = PhaseGameOver29
		w := g.SetScore.Winner()
		winTeam := 0
		if w != nil {
			winTeam = *w
		}

		totalPot := 0
		partnershipPayout := 0
		payoutPerWinner := 0
		if g.Room != nil && !g.Room.Settled && g.Room.Pot > 0 && g.Room.Wallet != nil {
			g.Room.Settled = true
			totalPot = g.Room.Pot
			partnershipPayout = (totalPot * 85) / 100
			payoutPerWinner = partnershipPayout / 2
			entryFee := g.Room.Stake.EntryFee()
			for seatIdx := 0; seatIdx < 4; seatIdx++ {
				p := g.Room.Seats[seatIdx]
				if p == nil || p.WalletID == "" {
					continue
				}
				won := seatIdx%2 == winTeam
				payout := 0
				if won && payoutPerWinner > 0 {
					payout = payoutPerWinner
					g.Room.Wallet.Credit(p.WalletID, payout)
				}
				g.Room.Wallet.RecordMatchEarning(p.WalletID, g.Room.Code, entryFee, totalPot, won, payout)
			}
		}

		overMsg, _ := EncodeGameOver(winTeam, g.SetScore, totalPot, partnershipPayout, payoutPerWinner)
		g.Room.Broadcast(overMsg)
	} else {
		g.scheduleBot(3500*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.Dealer = (g.Dealer + 1) % 4
			g.startRoundLocked()
		})
	}
}

func (g *ServerGame29) applyTrumpRevealLocked(seat int) {
	if g.TrumpRevealed || g.TrumpSuit == nil {
		return
	}
	g.TrumpRevealed = true
	g.TrumpRevealedBySeat = seat

	revMsg, _ := EncodeTrumpRevealed(seat, *g.TrumpSuit)
	g.Room.Broadcast(revMsg)
}

func (g *ServerGame29) applyRoyalsLocked(seat int) {
	player := g.Players[seat]
	pos := PlayerPosition(seat)
	if !CanDeclareRoyals(player.Hand, g.TrumpSuit, g.TrumpRevealed, player.TricksWon > 0) {
		return
	}

	isBidderTeam := pos.Team() == g.HighBid.Bidder.Team()
	if isBidderTeam {
		g.RoyalsDeclaredByBidder = true
	} else {
		g.RoyalsDeclaredByOpponents = true
	}

	adjBid := g.HighBid.Amount
	if isBidderTeam {
		adjBid -= 4
		if adjBid < 16 {
			adjBid = 16
		}
	} else {
		adjBid += 4
		if adjBid > 28 {
			adjBid = 28
		}
	}

	royalsMsg, _ := EncodeRoyalsDeclared(seat, adjBid)
	g.Room.Broadcast(royalsMsg)
}

// Client Handlers
func (g *ServerGame29) AcceptHumanBid(seat int, bid int, bidType int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Phase != PhaseBidding29 || g.BiddingTurn != seat {
		return
	}
	minBid := g.HighBid.Amount
	if g.HighBid.Bidder >= 0 {
		minBid++
	}
	if minBid < 16 {
		minBid = 16
	}
	if bid < minBid || bid > 28 {
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
	g.applyBidLocked(seat, bid, bidType)
}

func (g *ServerGame29) AcceptHumanPass(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Phase != PhaseBidding29 || g.BiddingTurn != seat {
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
	g.applyPassLocked(seat)
}

func (g *ServerGame29) AcceptHumanTrump(seat int, suit int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Phase != PhaseTrumpSelection29 || int(g.HighBid.Bidder) != seat {
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
	g.applyTrumpSelectedLocked(suit)
}

func (g *ServerGame29) AcceptHumanRevealTrump(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Phase != PhasePlaying29 {
		return
	}
	g.applyTrumpRevealLocked(seat)
}

func (g *ServerGame29) AcceptHumanDeclareRoyals(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Phase != PhasePlaying29 {
		return
	}
	g.applyRoyalsLocked(seat)
}

func (g *ServerGame29) AcceptHumanCard(seat int, card Card) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Phase != PhasePlaying29 || g.TurnSeat != seat {
		return
	}
	player := g.Players[seat]
	legal := LegalCards(player.Hand, g.CurrentTrick, g.TrumpSuit, g.TrumpRevealed)
	isLegal := false
	for _, c := range legal {
		if c.Equals(card) {
			isLegal = true
			break
		}
	}
	if !isLegal {
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
	g.applyCardPlayLocked(seat, card)
}

func (g *ServerGame29) HandleEmote(seat int, emote string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	msg, _ := EncodeEmote(seat, emote)
	g.Room.Broadcast(msg)
}

func (g *ServerGame29) ReplaceWithBot(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if seat >= 0 && seat < 4 && g.Players[seat] != nil {
		g.Players[seat].IsHuman = false
		g.Players[seat].Name = fmt.Sprintf("Bot %d", seat+1)

		if g.pendingTimer != nil {
			g.pendingTimer.Stop()
			g.pendingTimer = nil
		}

		if g.Phase == PhaseBidding29 && g.BiddingTurn == seat {
			g.promptBiddingTurnLocked()
		} else if g.Phase == PhaseTrumpSelection29 && int(g.HighBid.Bidder) == seat {
			trump := PickTrumpSuit(g.Players[seat].Hand)
			g.applyTrumpSelectedLocked(int(trump))
		} else if g.Phase == PhasePlaying29 && g.TurnSeat == seat {
			g.promptPlayTurnLocked()
		}
	}
}

func (g *ServerGame29) scheduleAction(d time.Duration, fn func()) {
	if g.disposed {
		return
	}
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
	}
	g.pendingTimer = time.AfterFunc(d, func() {
		g.mu.Lock()
		disposed := g.disposed
		g.mu.Unlock()
		if !disposed {
			fn()
		}
	})
}

func (g *ServerGame29) scheduleBot(d time.Duration, fn func()) {
	g.scheduleAction(d, fn)
}

func (g *ServerGame29) Dispose() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.disposed = true
	if g.pendingTimer != nil {
		g.pendingTimer.Stop()
		g.pendingTimer = nil
	}
}
