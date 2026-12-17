package ludo

import (
	"fmt"
	"sync"
	"time"
)

type LudoPlayerState struct {
	Seat     int
	Name     string
	Avatar   string
	Color    LudoColor
	IsHuman  bool
	Pawns    [4]PawnState
	Finished bool
	Rank     int
}

type ServerGameLudo struct {
	mu                sync.Mutex
	Room              *GameRoom
	Players           []*LudoPlayerState
	ActiveCount       int
	CurrentTurn       int
	ConsecutiveSixes  int
	CurrentDiceResult int
	State             LudoGameState
	Winners           []WinnerInfo
	disposed          bool
	turnTimer         *time.Timer
}

func NewServerGameLudo(r *GameRoom) *ServerGameLudo {
	cap := r.Capacity()
	colors := []LudoColor{ColorGreen, ColorYellow}
	if cap == 4 {
		colors = []LudoColor{ColorGreen, ColorYellow, ColorBlue, ColorRed}
	}

	players := make([]*LudoPlayerState, cap)
	for i := 0; i < cap; i++ {
		cp := r.Seats[i]
		pawns := [4]PawnState{}
		for p := 0; p < 4; p++ {
			pawns[p] = PawnState{Index: p, Step: -1}
		}

		if cp != nil {
			players[i] = &LudoPlayerState{
				Seat:     i,
				Name:     cp.DisplayName,
				Avatar:   cp.AvatarPath,
				Color:    colors[i],
				IsHuman:  true,
				Pawns:    pawns,
				Finished: false,
			}
		} else {
			players[i] = &LudoPlayerState{
				Seat:     i,
				Name:     fmt.Sprintf("Bot %s", colors[i].String()),
				Avatar:   "",
				Color:    colors[i],
				IsHuman:  false,
				Pawns:    pawns,
				Finished: false,
			}
		}
	}

	g := &ServerGameLudo{
		Room:        r,
		Players:     players,
		ActiveCount: cap,
		CurrentTurn: 0,
		State:       StateThrowDice,
		Winners:     make([]WinnerInfo, 0),
	}
	r.Game = g
	return g
}

func (g *ServerGameLudo) StartGame() {
	g.mu.Lock()
	defer g.mu.Unlock()

	activeColors := make([]string, g.ActiveCount)
	for i := 0; i < g.ActiveCount; i++ {
		activeColors[i] = g.Players[i].Color.String()
	}

	seats := g.Room.PublicSeats()
	for i := 0; i < g.ActiveCount; i++ {
		cp := g.Room.Seats[i]
		if cp != nil {
			startMsg, _ := EncodeGameStart(seats, i, activeColors)
			cp.Send(startMsg)
		}
	}

	g.CurrentTurn = 0
	g.ConsecutiveSixes = 0
	g.startTurnLocked()
}

func (g *ServerGameLudo) cancelTimer() {
	if g.turnTimer != nil {
		g.turnTimer.Stop()
		g.turnTimer = nil
	}
}

func (g *ServerGameLudo) startTurnLocked() {
	g.cancelTimer()

	// Skip players that already finished
	for g.Players[g.CurrentTurn].Finished {
		g.CurrentTurn = (g.CurrentTurn + 1) % g.ActiveCount
	}

	g.State = StateThrowDice
	g.CurrentDiceResult = 0

	turnPlayer := g.Players[g.CurrentTurn]
	turnMsg, _ := EncodeYourTurnRoll(turnPlayer.Seat, turnPlayer.Color.String())
	g.Room.Broadcast(turnMsg)

	if turnPlayer.IsHuman {
		// 15 seconds auto-roll timer
		g.turnTimer = time.AfterFunc(15*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.State == StateThrowDice && g.CurrentTurn == turnPlayer.Seat {
				g.rollDiceInternalLocked()
			}
		})
	} else {
		// Bot rolls dice after natural pause
		g.turnTimer = time.AfterFunc(800*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.State == StateThrowDice && g.CurrentTurn == turnPlayer.Seat {
				g.rollDiceInternalLocked()
			}
		})
	}
}

func (g *ServerGameLudo) rollDiceInternalLocked() {
	g.cancelTimer()
	if g.State != StateThrowDice {
		return
	}

	turnPlayer := g.Players[g.CurrentTurn]
	dice := RollDice()
	g.CurrentDiceResult = dice

	if dice == 6 {
		g.ConsecutiveSixes++
		if g.ConsecutiveSixes >= 3 {
			// Triple 6 penalty: pass turn!
			g.ConsecutiveSixes = 0
			diceMsg, _ := EncodeDiceRolled(turnPlayer.Seat, turnPlayer.Color.String(), dice)
			g.Room.Broadcast(diceMsg)
			g.nextTurnLocked()
			return
		}
	} else {
		g.ConsecutiveSixes = 0
	}

	diceMsg, _ := EncodeDiceRolled(turnPlayer.Seat, turnPlayer.Color.String(), dice)
	g.Room.Broadcast(diceMsg)

	movable := MovablePawns(turnPlayer.Pawns, dice)
	movMsg, _ := EncodeMovablePawns(turnPlayer.Seat, turnPlayer.Color.String(), movable)
	g.Room.Broadcast(movMsg)

	if len(movable) == 0 {
		// No moves possible
		if dice == 6 {
			// Rolled 6 gets another chance
			g.turnTimer = time.AfterFunc(1000*time.Millisecond, func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				g.startTurnLocked()
			})
		} else {
			g.turnTimer = time.AfterFunc(1000*time.Millisecond, func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				g.nextTurnLocked()
			})
		}
		return
	}

	if len(movable) == 1 {
		// Auto move single candidate after short animation delay
		singleIndex := movable[0]
		g.State = StateMoving
		g.turnTimer = time.AfterFunc(700*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.executeMoveLocked(singleIndex)
		})
		return
	}

	// Multiple movable pawns
	g.State = StatePickPawn
	if turnPlayer.IsHuman {
		cp := g.Room.Seats[turnPlayer.Seat]
		if cp != nil {
			yourMoveMsg, _ := EncodeYourTurnMove(movable)
			cp.Send(yourMoveMsg)
		}
		// 15 seconds pick timer before auto picking best
		g.turnTimer = time.AfterFunc(15*time.Second, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.State == StatePickPawn && g.CurrentTurn == turnPlayer.Seat {
				best := g.aiPickPawnLocked(turnPlayer, dice, movable)
				g.executeMoveLocked(best)
			}
		})
	} else {
		// Bot picks best move after natural pause
		g.turnTimer = time.AfterFunc(900*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.State == StatePickPawn && g.CurrentTurn == turnPlayer.Seat {
				best := g.aiPickPawnLocked(turnPlayer, dice, movable)
				g.executeMoveLocked(best)
			}
		})
	}
}

func (g *ServerGameLudo) aiPickPawnLocked(player *LudoPlayerState, dice int, movable []int) int {
	otherPawns := make(map[LudoColor][4]PawnState)
	for _, p := range g.Players {
		if p.Seat != player.Seat {
			otherPawns[p.Color] = p.Pawns
		}
	}
	return SelectBestPawn(player.Color, player.Pawns, dice, movable, otherPawns)
}

func (g *ServerGameLudo) executeMoveLocked(pawnIndex int) {
	g.cancelTimer()
	g.State = StateMoving

	turnPlayer := g.Players[g.CurrentTurn]
	oldStep := turnPlayer.Pawns[pawnIndex].Step
	destStep := CalculateDestinationStep(oldStep, g.CurrentDiceResult)

	turnPlayer.Pawns[pawnIndex].Step = destStep

	moveMsg, _ := EncodePawnMoved(turnPlayer.Seat, turnPlayer.Color.String(), pawnIndex, oldStep, destStep)
	g.Room.Broadcast(moveMsg)

	// Check kills
	otherPawns := make(map[LudoColor][4]PawnState)
	for _, p := range g.Players {
		if p.Seat != turnPlayer.Seat {
			otherPawns[p.Color] = p.Pawns
		}
	}

	kill, enemyColor, enemyPawnIdx := CheckKill(turnPlayer.Color, destStep, otherPawns)
	if kill {
		for _, p := range g.Players {
			if p.Color == enemyColor {
				p.Pawns[enemyPawnIdx].Step = -1
				capMsg, _ := EncodePawnCaptured(
					turnPlayer.Seat,
					turnPlayer.Color.String(),
					p.Seat,
					enemyColor.String(),
					enemyPawnIdx,
				)
				g.Room.Broadcast(capMsg)
				break
			}
		}
	}

	// Check win for turn player
	justWon := false
	if CheckAllPawnsHome(turnPlayer.Pawns) && !turnPlayer.Finished {
		turnPlayer.Finished = true
		rank := len(g.Winners) + 1
		turnPlayer.Rank = rank
		winInfo := WinnerInfo{
			Seat:  turnPlayer.Seat,
			Color: turnPlayer.Color.String(),
			Name:  turnPlayer.Name,
			Rank:  rank,
		}
		g.Winners = append(g.Winners, winInfo)
		justWon = true

		wonMsg, _ := EncodePlayerWon(turnPlayer.Seat, turnPlayer.Color.String(), rank)
		g.Room.Broadcast(wonMsg)

		// Check if game is over (only 1 player unfinished)
		finishedCount := 0
		for _, p := range g.Players {
			if p.Finished {
				finishedCount++
			}
		}
		if finishedCount >= g.ActiveCount-1 {
			g.State = StateFinish
			overMsg, _ := EncodeGameOver(g.Winners)
			g.Room.Broadcast(overMsg)
			return
		}
	}

	// Extra turn condition: rolled 6 or killed opponent, and haven't just won
	hasExtraTurn := (g.CurrentDiceResult == 6 || kill) && !justWon
	if hasExtraTurn {
		reason := "six"
		if kill {
			reason = "kill"
		}
		extraMsg, _ := EncodeExtraTurn(reason)
		g.Room.Broadcast(extraMsg)

		g.turnTimer = time.AfterFunc(700*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.startTurnLocked()
		})
	} else {
		g.turnTimer = time.AfterFunc(700*time.Millisecond, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			g.nextTurnLocked()
		})
	}
}

func (g *ServerGameLudo) nextTurnLocked() {
	g.cancelTimer()
	g.ConsecutiveSixes = 0

	for {
		g.CurrentTurn = (g.CurrentTurn + 1) % g.ActiveCount
		if !g.Players[g.CurrentTurn].Finished {
			break
		}
	}

	turnPlayer := g.Players[g.CurrentTurn]
	turnChgMsg, _ := EncodeTurnChanged(turnPlayer.Seat, turnPlayer.Color.String())
	g.Room.Broadcast(turnChgMsg)

	g.startTurnLocked()
}

// Client Handlers
func (g *ServerGameLudo) AcceptRollDice(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.State != StateThrowDice || g.CurrentTurn != seat {
		return
	}
	g.rollDiceInternalLocked()
}

func (g *ServerGameLudo) AcceptMovePawn(seat int, pawnIndex int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.State != StatePickPawn || g.CurrentTurn != seat {
		return
	}
	turnPlayer := g.Players[seat]
	movable := MovablePawns(turnPlayer.Pawns, g.CurrentDiceResult)
	isMovable := false
	for _, idx := range movable {
		if idx == pawnIndex {
			isMovable = true
			break
		}
	}
	if !isMovable {
		return
	}
	g.executeMoveLocked(pawnIndex)
}

func (g *ServerGameLudo) HandleReaction(seat int, reaction string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	msg, _ := EncodeReaction(seat, reaction)
	g.Room.Broadcast(msg)
}

func (g *ServerGameLudo) ReplaceWithBot(seat int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if seat >= 0 && seat < len(g.Players) && g.Players[seat] != nil {
		g.Players[seat].IsHuman = false
		g.Players[seat].Name = fmt.Sprintf("Bot %s", g.Players[seat].Color.String())

		if g.CurrentTurn == seat && !g.disposed {
			g.cancelTimer()
			if g.State == StateThrowDice {
				g.rollDiceInternalLocked()
			} else if g.State == StatePickPawn {
				movable := MovablePawns(g.Players[seat].Pawns, g.CurrentDiceResult)
				if len(movable) > 0 {
					best := g.aiPickPawnLocked(g.Players[seat], g.CurrentDiceResult, movable)
					g.executeMoveLocked(best)
				}
			}
		}
	}
}

func (g *ServerGameLudo) Dispose() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.disposed = true
	g.cancelTimer()
}
