package admin

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"callbreak_server_go/pkg/game"
	"callbreak_server_go/pkg/ludo"
	"callbreak_server_go/pkg/protocol"
	"callbreak_server_go/pkg/room"
	"callbreak_server_go/pkg/twenty_nine"
	"callbreak_server_go/pkg/wallet"
)

//go:embed admin.html
var adminHTML []byte

type AdminHandler struct {
	cbRM      *room.RoomManager
	tnRM      *twenty_nine.RoomManager
	ldRM      *ludo.RoomManager
	wallet    *wallet.WalletStore
	startTime time.Time
}

func NewAdminHandler(
	cbRM *room.RoomManager,
	tnRM *twenty_nine.RoomManager,
	ldRM *ludo.RoomManager,
	wStore *wallet.WalletStore,
) *AdminHandler {
	return &AdminHandler{
		cbRM:      cbRM,
		tnRM:      tnRM,
		ldRM:      ldRM,
		wallet:    wStore,
		startTime: time.Now(),
	}
}

type ServerStats struct {
	Uptime              string  `json:"uptime"`
	UptimeSeconds       int64   `json:"uptimeSeconds"`
	ActiveRooms         int     `json:"activeRooms"`
	PlayersInGame       int     `json:"playersInGame"`
	PlayersInQueue      int     `json:"playersInQueue"`
	TotalMatchesStarted int64   `json:"totalMatchesStarted"`
	TotalConnections    int64   `json:"totalConnections"`
	Goroutines          int     `json:"goroutines"`
	MemoryAllocMB       string  `json:"memoryAllocMB"`
	GoVersion           string  `json:"goVersion"`

	// Per-game breakdown
	CallbreakRooms    int `json:"callbreakRooms"`
	CallbreakPlayers  int `json:"callbreakPlayers"`
	CallbreakQueue    int `json:"callbreakQueue"`

	TwentyNineRooms   int `json:"twentyNineRooms"`
	TwentyNinePlayers int `json:"twentyNinePlayers"`
	TwentyNineQueue   int `json:"twentyNineQueue"`

	LudoRooms         int `json:"ludoRooms"`
	LudoPlayers       int `json:"ludoPlayers"`
	LudoQueue         int `json:"ludoQueue"`

	// Wallet KPIs
	PendingTopups       int     `json:"pendingTopups"`
	PendingWithdrawals  int     `json:"pendingWithdrawals"`
	TotalApprovedVolume float64 `json:"totalApprovedVolume"`
	TotalPayouts        float64 `json:"totalPayouts"`
}

type RoomDetail struct {
	Game         string       `json:"game"` // "callbreak", "twenty_nine", "ludo"
	Code         string       `json:"code"`
	IsPrivate    bool         `json:"isPrivate"`
	Stake        string       `json:"stake"`
	StakeFee     int          `json:"stakeFee"`
	Started      bool         `json:"started"`
	CurrentRound int          `json:"currentRound"`
	Phase        string       `json:"phase"`
	PlayerCount  int          `json:"playerCount"`
	Players      []PlayerView `json:"players"`
	CreatedAt    string       `json:"createdAt"`
	Duration     string       `json:"duration"`
}

type PlayerView struct {
	Seat       int     `json:"seat"`
	Name       string  `json:"name"`
	IsHuman    bool    `json:"isHuman"`
	Bid        *int    `json:"bid,omitempty"`
	TricksWon  int     `json:"tricksWon"`
	TotalScore float64 `json:"totalScore"`
	Color      string  `json:"color,omitempty"`
}

func (h *AdminHandler) ServeAdminPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(adminHTML)
}

func (h *AdminHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	cbRooms := h.cbRM.GetAllRooms()
	cbPlayers := 0
	for _, rm := range cbRooms {
		cbPlayers += rm.OccupiedCount()
	}

	tnRooms := h.tnRM.GetAllRooms()
	tnPlayers := 0
	for _, rm := range tnRooms {
		tnPlayers += rm.OccupiedCount()
	}

	ldRooms := h.ldRM.GetAllRooms()
	ldPlayers := 0
	for _, rm := range ldRooms {
		ldPlayers += rm.OccupiedCount()
	}

	totalRooms := len(cbRooms) + len(tnRooms) + len(ldRooms)
	totalPlayers := cbPlayers + tnPlayers + ldPlayers
	totalQueue := len(h.cbRM.Queue) + h.tnRM.TotalQueueLength() + h.ldRM.TotalQueueLength()
	totalMatches := h.cbRM.TotalMatchesStarted + h.tnRM.TotalMatchesStarted + h.ldRM.TotalMatchesStarted
	totalConns := h.cbRM.TotalConnections + h.tnRM.TotalConnections + h.ldRM.TotalConnections

	// Wallet stats
	pendingTopups := 0
	totalApprovedVol := 0.0
	pendingWithdrawals := 0
	totalPayouts := 0.0

	if h.wallet != nil {
		for _, t := range h.wallet.TopupList {
			if t.Status == "pending" {
				pendingTopups++
			} else if t.Status == "approved" {
				totalApprovedVol += t.AmountNPR
			}
		}
		for _, w := range h.wallet.WithdrawList {
			if w.Status == "pending" {
				pendingWithdrawals++
			} else if w.Status == "completed" {
				totalPayouts += w.NetNPR
			}
		}
	}

	uptimeDur := time.Since(h.startTime)
	stats := ServerStats{
		Uptime:              uptimeDur.Round(time.Second).String(),
		UptimeSeconds:       int64(uptimeDur.Seconds()),
		ActiveRooms:         totalRooms,
		PlayersInGame:       totalPlayers,
		PlayersInQueue:      totalQueue,
		TotalMatchesStarted: totalMatches,
		TotalConnections:    totalConns,
		Goroutines:          runtime.NumGoroutine(),
		MemoryAllocMB:       formatMB(m.Alloc),
		GoVersion:           runtime.Version(),

		CallbreakRooms:    len(cbRooms),
		CallbreakPlayers:  cbPlayers,
		CallbreakQueue:    len(h.cbRM.Queue),

		TwentyNineRooms:   len(tnRooms),
		TwentyNinePlayers: tnPlayers,
		TwentyNineQueue:   h.tnRM.TotalQueueLength(),

		LudoRooms:         len(ldRooms),
		LudoPlayers:       ldPlayers,
		LudoQueue:         h.ldRM.TotalQueueLength(),

		PendingTopups:       pendingTopups,
		PendingWithdrawals:  pendingWithdrawals,
		TotalApprovedVolume: totalApprovedVol,
		TotalPayouts:        totalPayouts,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(stats)
}

func (h *AdminHandler) GetRooms(w http.ResponseWriter, r *http.Request) {
	filterGame := strings.ToLower(r.URL.Query().Get("game"))
	details := make([]RoomDetail, 0)

	// 1. Callbreak rooms
	if filterGame == "" || filterGame == "all" || filterGame == "callbreak" {
		for _, rm := range h.cbRM.GetAllRooms() {
			d := RoomDetail{
				Game:        "callbreak",
				Code:        rm.Code,
				IsPrivate:   rm.IsPrivate,
				Stake:       rm.Stake.Label(),
				StakeFee:    rm.Stake.EntryFee(),
				Started:     rm.Started,
				PlayerCount: rm.OccupiedCount(),
				CreatedAt:   rm.CreatedAt.Format("15:04:05"),
				Duration:    time.Since(rm.CreatedAt).Round(time.Second).String(),
				Players:     make([]PlayerView, 0, 4),
			}

			if sg, ok := rm.Game.(*game.ServerGame); ok && sg != nil {
				d.CurrentRound = sg.CurrentRound
				switch sg.Phase {
				case game.PhaseIdle:
					d.Phase = "Idle"
				case game.PhaseBidding:
					d.Phase = "Bidding"
				case game.PhasePlaying:
					d.Phase = "Playing"
				case game.PhaseTrickReveal:
					d.Phase = "Trick Reveal"
				case game.PhaseRoundEnd:
					d.Phase = "Round End"
				case game.PhaseGameOver:
					d.Phase = "Game Over"
				default:
					d.Phase = "In Progress"
				}

				for i := 0; i < 4; i++ {
					p := sg.Players[i]
					if p != nil {
						d.Players = append(d.Players, PlayerView{
							Seat:       i,
							Name:       p.Name,
							IsHuman:    p.IsHuman,
							Bid:        p.Bid,
							TricksWon:  p.TricksWon,
							TotalScore: sg.TotalScores[i],
						})
					}
				}
			} else {
				d.Phase = "Waiting in Lobby"
				for i, p := range rm.Seats {
					if p != nil {
						d.Players = append(d.Players, PlayerView{
							Seat:    i,
							Name:    p.DisplayName,
							IsHuman: true,
						})
					}
				}
			}
			details = append(details, d)
		}
	}

	// 2. Twenty Nine rooms
	if filterGame == "" || filterGame == "all" || filterGame == "twenty_nine" || filterGame == "29" {
		for _, rm := range h.tnRM.GetAllRooms() {
			d := RoomDetail{
				Game:        "twenty_nine",
				Code:        rm.Code,
				IsPrivate:   rm.IsPrivate,
				Stake:       rm.Stake.Label(),
				StakeFee:    rm.Stake.EntryFee(),
				Started:     rm.Started,
				PlayerCount: rm.OccupiedCount(),
				CreatedAt:   rm.CreatedAt.Format("15:04:05"),
				Duration:    time.Since(rm.CreatedAt).Round(time.Second).String(),
				Players:     make([]PlayerView, 0, 4),
			}

			if sg, ok := rm.Game.(*twenty_nine.ServerGame29); ok && sg != nil {
				d.CurrentRound = sg.CurrentRound
				switch sg.Phase {
				case twenty_nine.PhaseIdle29:
					d.Phase = "Idle"
				case twenty_nine.PhaseBidding29:
					d.Phase = "Bidding"
				case twenty_nine.PhaseTrumpSelection29:
					d.Phase = "Trump Selection"
				case twenty_nine.PhasePlaying29:
					d.Phase = "Playing"
				case twenty_nine.PhaseTrickReveal29:
					d.Phase = "Trick Reveal"
				case twenty_nine.PhaseRoundEnd29:
					d.Phase = "Round End"
				case twenty_nine.PhaseGameOver29:
					d.Phase = "Game Over"
				default:
					d.Phase = "In Progress"
				}

				for i := 0; i < 4; i++ {
					p := sg.Players[i]
					if p != nil {
						bidAmt := sg.HighBid.Amount
						d.Players = append(d.Players, PlayerView{
							Seat:       i,
							Name:       p.Name,
							IsHuman:    p.IsHuman,
							Bid:        &bidAmt,
							TricksWon:  p.TricksWon,
							TotalScore: float64(sg.SetScore.Team0Score),
						})
					}
				}
			} else {
				d.Phase = "Waiting in Lobby"
				for i, p := range rm.Seats {
					if p != nil {
						d.Players = append(d.Players, PlayerView{
							Seat:    i,
							Name:    p.DisplayName,
							IsHuman: true,
						})
					}
				}
			}
			details = append(details, d)
		}
	}

	// 3. Ludo rooms
	if filterGame == "" || filterGame == "all" || filterGame == "ludo" {
		for _, rm := range h.ldRM.GetAllRooms() {
			d := RoomDetail{
				Game:        "ludo",
				Code:        rm.Code,
				IsPrivate:   rm.IsPrivate,
				Stake:       rm.Stake.Label(),
				StakeFee:    rm.Stake.EntryFee(),
				Started:     rm.Started,
				PlayerCount: rm.OccupiedCount(),
				CreatedAt:   rm.CreatedAt.Format("15:04:05"),
				Duration:    time.Since(rm.CreatedAt).Round(time.Second).String(),
				Players:     make([]PlayerView, 0, rm.Capacity()),
			}

			if sg, ok := rm.Game.(*ludo.ServerGameLudo); ok && sg != nil {
				switch sg.State {
				case ludo.StateThrowDice:
					d.Phase = "Rolling Dice"
				case ludo.StatePickPawn:
					d.Phase = "Picking Pawn"
				case ludo.StateMoving:
					d.Phase = "Moving"
				case ludo.StateFinish:
					d.Phase = "Finished"
				default:
					d.Phase = "Playing"
				}

				for i := 0; i < sg.ActiveCount; i++ {
					p := sg.Players[i]
					if p != nil {
						d.Players = append(d.Players, PlayerView{
							Seat:       i,
							Name:       p.Name,
							IsHuman:    p.IsHuman,
							Color:      p.Color.String(),
							TotalScore: float64(p.Rank),
						})
					}
				}
			} else {
				d.Phase = "Waiting in Lobby"
				for i := 0; i < rm.Capacity(); i++ {
					p := rm.Seats[i]
					if p != nil {
						d.Players = append(d.Players, PlayerView{
							Seat:    i,
							Name:    p.DisplayName,
							IsHuman: true,
							Color:   p.Color.String(),
						})
					}
				}
			}
			details = append(details, d)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(details)
}

func (h *AdminHandler) CloseRoom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}
	code := strings.ToUpper(pathParts[3])

	// Try closing in Callbreak, 29 Cards, or Ludo
	closed := h.cbRM.CloseRoom(code)
	if !closed {
		closed = h.tnRM.CloseRoom(code)
	}
	if !closed {
		closed = h.ldRM.CloseRoom(code)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": closed,
		"code":    code,
	})
}

func (h *AdminHandler) BroadcastAnnouncement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Message string `json:"message"`
		Game    string `json:"game"` // "all", "callbreak", "twenty_nine", "ludo"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Message == "" {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	target := strings.ToLower(req.Game)
	if target == "" || target == "all" {
		errMsg, _ := protocol.EncodeError("[ANNOUNCEMENT]: " + req.Message)
		h.cbRM.BroadcastAll(errMsg)
		h.tnRM.BroadcastAnnouncement(req.Message)
		h.ldRM.BroadcastAnnouncement(req.Message)
	} else if target == "callbreak" {
		errMsg, _ := protocol.EncodeError("[ANNOUNCEMENT]: " + req.Message)
		h.cbRM.BroadcastAll(errMsg)
	} else if target == "twenty_nine" || target == "29" {
		h.tnRM.BroadcastAnnouncement(req.Message)
	} else if target == "ludo" {
		h.ldRM.BroadcastAnnouncement(req.Message)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": req.Message,
		"target":  target,
	})
}

func formatMB(bytes uint64) string {
	return fmt.Sprintf("%.2f MB", float64(bytes)/1024/1024)
}
