package platform

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"callbreak_server_go/pkg/topup"
	"callbreak_server_go/pkg/wallet"
)

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func extractUserID(r *http.Request) string {
	if u := strings.TrimSpace(r.URL.Query().Get("userId")); u != "" {
		return u
	}
	if u := strings.TrimSpace(r.URL.Query().Get("playerId")); u != "" {
		return u
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(auth, "Bearer ") {
		id := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if id != "" {
			return id
		}
	}
	return "usr_guest"
}

// ---------------------------------------------------------------------------
// Models
// ---------------------------------------------------------------------------

type Tournament struct {
	ID                   string            `json:"id"`
	Title                string            `json:"title"`
	GameID               string            `json:"game_id"`
	Mode                 string            `json:"mode"`
	Region               string            `json:"region"`
	Banner               string            `json:"banner"`
	Description          string            `json:"description"`
	EntryFee             float64           `json:"entry_fee"`
	PrizePool            float64           `json:"prize_pool"`
	PrizeSplit           map[string]int    `json:"prize_split"`
	MaxSlots             int               `json:"max_slots"`
	RegisteredCount      int               `json:"registered_count"`
	StartsAt             string            `json:"starts_at"`
	RegistrationClosesAt string            `json:"registration_closes_at"`
	CheckInOpensAt       string            `json:"check_in_opens_at"`
	RoomReleaseAt        string            `json:"room_release_at"`
	Status               string            `json:"status"`
	Rules                []string          `json:"rules"`
	RoomID               string            `json:"room_id,omitempty"`
	RoomPassword         string            `json:"room_password,omitempty"`
}

type Registration struct {
	RegistrationID string            `json:"registration_id"`
	UserID         string            `json:"user_id"`
	TournamentID   string            `json:"tournament_id"`
	TeamName       string            `json:"team_name"`
	PlayerDetails  map[string]string `json:"player_details"`
	Status         string            `json:"status"`
	ReceiptNumber  string            `json:"receipt_number"`
	RegisteredAt   string            `json:"registered_at"`
}

type AiKey struct {
	ID         string  `json:"id"`
	Tool       string  `json:"tool"`
	Code       string  `json:"code"`
	Status     string  `json:"status"`
	AssignedTo *string `json:"assigned_to"`
	CreatedAt  string  `json:"created_at"`
}

type AiSubscription struct {
	ID         string `json:"id"`
	UserID     string `json:"user_id"`
	ToolID     string `json:"tool_id"`
	ToolName   string `json:"tool_name"`
	PlanName   string `json:"plan_name"`
	LicenseKey string `json:"license_key"`
	Status     string `json:"status"`
	StartsAt   string `json:"starts_at"`
	ExpiresAt  string `json:"expires_at"`
}

type ChatMessage struct {
	ID         string `json:"id"`
	ThreadID   string `json:"thread_id"`
	SenderID   string `json:"sender_id"`
	SenderRole string `json:"sender_role"`
	SenderName string `json:"sender_name"`
	Message    string `json:"message"`
	CreatedAt  string `json:"created_at"`
	IsRead     int    `json:"is_read"`
}

type UserEngagement struct {
	UserID            string `json:"user_id"`
	Points            int    `json:"points"`
	TotalPointsEarned int    `json:"total_points_earned"`
	VipTier           string `json:"vip_tier"`
	StreakDays        int    `json:"streak_days"`
	LastCheckinDate   string `json:"last_checkin_date"`
	LastSpinDate      string `json:"last_spin_date"`
	BonusSpins        int    `json:"bonus_spins"`
}

// ---------------------------------------------------------------------------
// Store
// ---------------------------------------------------------------------------

type PlatformStore struct {
	mu          sync.RWMutex
	dataDir     string
	wallet      *wallet.WalletStore
	topups      *topup.TopUpStore
	tournaments []Tournament
	regs        []Registration
	aiKeys      []AiKey
	aiSubs      []AiSubscription
	chatMsgs    []ChatMessage
	engagement  map[string]*UserEngagement
}

func NewPlatformStore(dataDir string, w *wallet.WalletStore, t *topup.TopUpStore) *PlatformStore {
	_ = os.MkdirAll(dataDir, 0755)
	ps := &PlatformStore{
		dataDir:    dataDir,
		wallet:     w,
		topups:     t,
		engagement: make(map[string]*UserEngagement),
	}
	ps.load()
	return ps
}

func (ps *PlatformStore) load() {
	if raw, err := os.ReadFile(filepath.Join(ps.dataDir, "tournaments_platform.json")); err == nil {
		var disk struct {
			Tournaments   []Tournament   `json:"tournaments"`
			Registrations []Registration `json:"registrations"`
		}
		if json.Unmarshal(raw, &disk) == nil {
			ps.tournaments = disk.Tournaments
			ps.regs = disk.Registrations
		}
	}
	if raw, err := os.ReadFile(filepath.Join(ps.dataDir, "ai_platform.json")); err == nil {
		var disk struct {
			Keys []AiKey          `json:"keys"`
			Subs []AiSubscription `json:"subs"`
		}
		if json.Unmarshal(raw, &disk) == nil {
			ps.aiKeys = disk.Keys
			ps.aiSubs = disk.Subs
		}
	}
	if raw, err := os.ReadFile(filepath.Join(ps.dataDir, "chat_platform.json")); err == nil {
		_ = json.Unmarshal(raw, &ps.chatMsgs)
	}
	if raw, err := os.ReadFile(filepath.Join(ps.dataDir, "engagement_platform.json")); err == nil {
		_ = json.Unmarshal(raw, &ps.engagement)
	}
}

func (ps *PlatformStore) saveEngagementLocked() {
	raw, _ := json.MarshalIndent(ps.engagement, "", "  ")
	_ = os.WriteFile(filepath.Join(ps.dataDir, "engagement_platform.json"), raw, 0644)
}

func (ps *PlatformStore) saveTournamentsLocked() {
	raw, _ := json.MarshalIndent(map[string]any{
		"tournaments":   ps.tournaments,
		"registrations": ps.regs,
	}, "", "  ")
	_ = os.WriteFile(filepath.Join(ps.dataDir, "tournaments_platform.json"), raw, 0644)
}

func (ps *PlatformStore) saveAiLocked() {
	raw, _ := json.MarshalIndent(map[string]any{
		"keys": ps.aiKeys,
		"subs": ps.aiSubs,
	}, "", "  ")
	_ = os.WriteFile(filepath.Join(ps.dataDir, "ai_platform.json"), raw, 0644)
}

func (ps *PlatformStore) saveChatLocked() {
	raw, _ := json.MarshalIndent(ps.chatMsgs, "", "  ")
	_ = os.WriteFile(filepath.Join(ps.dataDir, "chat_platform.json"), raw, 0644)
}

// ---------------------------------------------------------------------------
// Tournaments Handlers
// ---------------------------------------------------------------------------

func (ps *PlatformStore) HandleGetTournaments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	gameID := strings.TrimSpace(r.URL.Query().Get("game_id"))

	ps.mu.RLock()
	defer ps.mu.RUnlock()
	out := make([]Tournament, 0, len(ps.tournaments))
	for _, t := range ps.tournaments {
		if status != "" && status != "All" && !strings.EqualFold(t.Status, status) {
			continue
		}
		if gameID != "" && gameID != "All" && t.GameID != gameID {
			continue
		}
		out = append(out, t)
	}
	writeJSON(w, http.StatusOK, out)
}

func (ps *PlatformStore) HandleMyTournaments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID := extractUserID(r)
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	tourMap := make(map[string]Tournament, len(ps.tournaments))
	for _, t := range ps.tournaments {
		tourMap[t.ID] = t
	}

	out := make([]map[string]any, 0)
	for _, reg := range ps.regs {
		if reg.UserID != userID {
			continue
		}
		t := tourMap[reg.TournamentID]
		roomDecrypted := t.RoomID != "" && t.RoomPassword != ""
		out = append(out, map[string]any{
			"registration_id":  reg.RegistrationID,
			"tournament_id":    reg.TournamentID,
			"tournament_title": t.Title,
			"game_id":          t.GameID,
			"mode":             t.Mode,
			"banner":           t.Banner,
			"status":           reg.Status,
			"receipt_number":   reg.ReceiptNumber,
			"registered_at":    reg.RegisteredAt,
			"match_starts_at":  t.StartsAt,
			"room_release_at":  t.RoomReleaseAt,
			"entry_fee":        t.EntryFee,
			"prize_pool":       t.PrizePool,
			"room_id":          t.RoomID,
			"room_password":    t.RoomPassword,
			"room_decrypted":   roomDecrypted,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (ps *PlatformStore) HandleTournamentAction(w http.ResponseWriter, r *http.Request) {
	// /api/tournaments/{id}/register | /cancel-registration | /room
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		writeErr(w, http.StatusNotFound, "invalid tournament path")
		return
	}
	tourID := parts[2]
	action := parts[3]
	userID := extractUserID(r)

	switch action {
	case "register":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			TeamName      string            `json:"team_name"`
			PlayerDetails map[string]string `json:"player_details"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)

		ps.mu.Lock()
		defer ps.mu.Unlock()
		idx := -1
		for i := range ps.tournaments {
			if ps.tournaments[i].ID == tourID {
				idx = i
				break
			}
		}
		if idx == -1 {
			writeErr(w, http.StatusNotFound, "tournament not found")
			return
		}
		t := &ps.tournaments[idx]
		if t.MaxSlots > 0 && t.RegisteredCount >= t.MaxSlots {
			writeErr(w, http.StatusConflict, "tournament is full")
			return
		}
		for _, r0 := range ps.regs {
			if r0.TournamentID == tourID && r0.UserID == userID {
				writeErr(w, http.StatusConflict, "already registered for this tournament")
				return
			}
		}

		feeCoins := int(math.Round(t.EntryFee))
		if feeCoins > 0 {
			if _, ok := ps.wallet.Debit(userID, feeCoins); !ok {
				writeErr(w, http.StatusBadRequest, "insufficient wallet balance for entry fee")
				return
			}
		}

		reg := Registration{
			RegistrationID: "reg_" + randHex(5),
			UserID:         userID,
			TournamentID:   tourID,
			TeamName:       strings.TrimSpace(body.TeamName),
			PlayerDetails:  body.PlayerDetails,
			Status:         "CONFIRMED",
			ReceiptNumber:  "REC-TN-" + strings.ToUpper(randHex(3)),
			RegisteredAt:   time.Now().UTC().Format(time.RFC3339),
		}
		ps.regs = append([]Registration{reg}, ps.regs...)
		t.RegisteredCount++
		ps.saveTournamentsLocked()

		writeJSON(w, http.StatusCreated, map[string]any{
			"status":  "CONFIRMED",
			"message": "Registration confirmed",
			"receipt": reg.ReceiptNumber,
		})

	case "cancel-registration":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		ps.mu.Lock()
		defer ps.mu.Unlock()
		regIdx := -1
		for i, r0 := range ps.regs {
			if r0.TournamentID == tourID && r0.UserID == userID {
				regIdx = i
				break
			}
		}
		if regIdx == -1 {
			writeErr(w, http.StatusNotFound, "registration not found")
			return
		}
		ps.regs = append(ps.regs[:regIdx], ps.regs[regIdx+1:]...)
		for i := range ps.tournaments {
			if ps.tournaments[i].ID == tourID {
				feeCoins := int(math.Round(ps.tournaments[i].EntryFee))
				if feeCoins > 0 {
					ps.wallet.Credit(userID, feeCoins)
				}
				if ps.tournaments[i].RegisteredCount > 0 {
					ps.tournaments[i].RegisteredCount--
				}
				break
			}
		}
		ps.saveTournamentsLocked()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	case "room":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		ps.mu.RLock()
		defer ps.mu.RUnlock()
		for _, t := range ps.tournaments {
			if t.ID == tourID {
				if t.RoomID == "" || t.RoomPassword == "" {
					writeErr(w, http.StatusForbidden, "room credentials not released yet")
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"room_id":       t.RoomID,
					"room_password": t.RoomPassword,
					"status":        "RELEASED",
				})
				return
			}
		}
		writeErr(w, http.StatusNotFound, "tournament not found")

	default:
		writeErr(w, http.StatusNotFound, "unknown tournament action")
	}
}

func (ps *PlatformStore) HandleAdminCreateTournament(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var t Tournament
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil || strings.TrimSpace(t.Title) == "" {
		writeErr(w, http.StatusBadRequest, "valid tournament payload with title required")
		return
	}
	if t.ID == "" {
		t.ID = "tour_" + randHex(4)
	}
	if t.Status == "" {
		t.Status = "Upcoming"
	}
	if t.StartsAt == "" {
		t.StartsAt = time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	}
	if t.RegistrationClosesAt == "" {
		t.RegistrationClosesAt = t.StartsAt
	}
	if t.CheckInOpensAt == "" {
		t.CheckInOpensAt = t.StartsAt
	}
	if t.RoomReleaseAt == "" {
		t.RoomReleaseAt = t.StartsAt
	}
	ps.mu.Lock()
	ps.tournaments = append([]Tournament{t}, ps.tournaments...)
	ps.saveTournamentsLocked()
	ps.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "tournament": t})
}

func (ps *PlatformStore) HandleAdminReleaseRoom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 5 {
		writeErr(w, http.StatusNotFound, "invalid path")
		return
	}
	tourID := parts[3]
	var body struct {
		RoomID       string `json:"roomId"`
		RoomPassword string `json:"roomPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RoomID == "" {
		writeErr(w, http.StatusBadRequest, "roomId and roomPassword required")
		return
	}

	ps.mu.Lock()
	defer ps.mu.Unlock()
	for i := range ps.tournaments {
		if ps.tournaments[i].ID == tourID {
			ps.tournaments[i].RoomID = body.RoomID
			ps.tournaments[i].RoomPassword = body.RoomPassword
			ps.tournaments[i].RoomReleaseAt = time.Now().UTC().Format(time.RFC3339)
			ps.tournaments[i].Status = "Live"
			ps.saveTournamentsLocked()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tournament": ps.tournaments[i]})
			return
		}
	}
	writeErr(w, http.StatusNotFound, "tournament not found")
}

// ---------------------------------------------------------------------------
// Leaderboard, Platform Metrics & Arcade Reward
// ---------------------------------------------------------------------------

func (ps *PlatformStore) HandleLeaderboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Build leaderboard from real WalletStore balances/earnings
	ps.wallet.RLockAndSnapshot(func(balances map[string]int, earned map[string]int) {
		type entry struct {
			ID       string  `json:"id"`
			Name     string  `json:"name"`
			Wins     int     `json:"wins"`
			Earnings float64 `json:"earnings"`
			Badge    string  `json:"badge"`
		}
		var list []entry
		for pid, bal := range balances {
			if pid == "" || pid == "usr_guest" {
				continue
			}
			e := earned[pid]
			if bal <= 0 && e <= 0 {
				continue
			}
			list = append(list, entry{
				ID:       pid,
				Name:     pid,
				Wins:     e / 10,
				Earnings: float64(e),
				Badge:    "Competitor",
			})
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].Earnings > list[j].Earnings
		})
		if len(list) > 20 {
			list = list[:20]
		}
		out := make([]map[string]any, 0, len(list))
		for i, item := range list {
			out = append(out, map[string]any{
				"rank":     i + 1,
				"name":     item.Name,
				"wins":     item.Wins,
				"earnings": item.Earnings,
				"badge":    item.Badge,
			})
		}
		writeJSON(w, http.StatusOK, out)
	})
}

func (ps *PlatformStore) HandlePlatformMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ps.mu.RLock()
	tourCount := len(ps.tournaments)
	regCount := len(ps.regs)
	ps.mu.RUnlock()

	gamesCount, ordersCount, gmv := ps.topups.MetricsSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"activeGames":            gamesCount,
		"totalTournaments":       tourCount,
		"totalRegistrations":     regCount,
		"totalLedgerTx":          ordersCount,
		"status":                 "OPERATIONAL",
		"grossMerchandiseVolume": gmv,
	})
}

func (ps *PlatformStore) HandleArcadeReward(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		PlayerID  string  `json:"playerId"`
		Amount    float64 `json:"amount"`
		GameTitle string  `json:"gameTitle"`
		Score     int     `json:"score"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	pid := strings.TrimSpace(body.PlayerID)
	if pid == "" {
		pid = extractUserID(r)
	}
	if pid == "" || pid == "usr_guest" {
		writeErr(w, http.StatusBadRequest, "playerId required")
		return
	}
	coins := int(math.Round(body.Amount))
	if coins < 1 {
		coins = 1
	}
	if coins > 500 {
		coins = 500 // Anti-abuse cap per arcade session
	}
	ps.wallet.RecordMatchEarning(pid, "ARCADE-"+strings.ToUpper(randHex(2)), 0, coins, true, coins)
	newBal := ps.wallet.Credit(pid, coins)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "balance": newBal, "credited": coins})
}

// ---------------------------------------------------------------------------
// AI Tools, Keys & Subscriptions
// ---------------------------------------------------------------------------

func (ps *PlatformStore) HandleAiTools(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, []any{})
}

func (ps *PlatformStore) HandleMyAiSubscriptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID := extractUserID(r)
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	out := make([]AiSubscription, 0)
	for _, s := range ps.aiSubs {
		if s.UserID == userID {
			out = append(out, s)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (ps *PlatformStore) HandleAdminAiKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ps.mu.RLock()
		defer ps.mu.RUnlock()
		writeJSON(w, http.StatusOK, ps.aiKeys)
	case http.MethodPost:
		var body struct {
			Tool string `json:"tool"`
			Code string `json:"code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Tool == "" || body.Code == "" {
			writeErr(w, http.StatusBadRequest, "tool and code required")
			return
		}
		key := AiKey{
			ID:        "key_" + randHex(4),
			Tool:      body.Tool,
			Code:      body.Code,
			Status:    "AVAILABLE",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		ps.mu.Lock()
		ps.aiKeys = append([]AiKey{key}, ps.aiKeys...)
		ps.saveAiLocked()
		ps.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "key": key})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (ps *PlatformStore) HandleAdminDeleteAiKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	keyID := parts[len(parts)-1]
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for i, k := range ps.aiKeys {
		if k.ID == keyID {
			ps.aiKeys = append(ps.aiKeys[:i], ps.aiKeys[i+1:]...)
			ps.saveAiLocked()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
	}
	writeErr(w, http.StatusNotFound, "key not found")
}

// ---------------------------------------------------------------------------
// Live Support Chat
// ---------------------------------------------------------------------------

func (ps *PlatformStore) HandleChatUnreadCount(w http.ResponseWriter, r *http.Request) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	unread := 0
	for _, m := range ps.chatMsgs {
		if m.SenderRole == "player" && m.IsRead == 0 {
			unread++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"unreadCount": unread})
}

func (ps *PlatformStore) HandleChatThreads(w http.ResponseWriter, r *http.Request) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	byUser := make(map[string]map[string]any)
	order := make([]string, 0)
	for _, m := range ps.chatMsgs {
		th, exists := byUser[m.ThreadID]
		if !exists {
			th = map[string]any{
				"user_id":          m.ThreadID,
				"display_name":     m.SenderName,
				"email":            "",
				"avatar":           "https://api.dicebear.com/7.x/bottts/svg?seed=" + m.ThreadID,
				"wallet_balance":   float64(ps.wallet.GetBalance(m.ThreadID)),
				"last_message":     m.Message,
				"last_message_at":  m.CreatedAt,
				"last_sender_role": m.SenderRole,
				"unread_count":     0,
			}
			byUser[m.ThreadID] = th
			order = append(order, m.ThreadID)
		}
		th["last_message"] = m.Message
		th["last_message_at"] = m.CreatedAt
		th["last_sender_role"] = m.SenderRole
		if m.SenderRole == "player" && m.IsRead == 0 {
			th["unread_count"] = th["unread_count"].(int) + 1
		}
	}
	threads := make([]map[string]any, 0, len(order))
	for i := len(order) - 1; i >= 0; i-- {
		threads = append(threads, byUser[order[i]])
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": threads})
}

func (ps *PlatformStore) HandleChatThreadMessages(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	targetID := parts[len(parts)-1]

	ps.mu.Lock()
	msgs := make([]ChatMessage, 0)
	changed := false
	for i := range ps.chatMsgs {
		if ps.chatMsgs[i].ThreadID == targetID {
			if ps.chatMsgs[i].SenderRole == "player" && ps.chatMsgs[i].IsRead == 0 {
				ps.chatMsgs[i].IsRead = 1
				changed = true
			}
			msgs = append(msgs, ps.chatMsgs[i])
		}
	}
	if changed {
		ps.saveChatLocked()
	}
	ps.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"messages": msgs,
		"targetUser": map[string]any{
			"id":             targetID,
			"display_name":   targetID,
			"wallet_balance": float64(ps.wallet.GetBalance(targetID)),
		},
	})
}

func (ps *PlatformStore) HandleChatSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Message     string `json:"message"`
		ThreadID    string `json:"threadId"`
		RecipientID string `json:"recipientId"`
		SenderName  string `json:"senderName"`
		SenderRole  string `json:"senderRole"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Message) == "" {
		writeErr(w, http.StatusBadRequest, "message is required")
		return
	}
	senderID := extractUserID(r)
	threadID := body.RecipientID
	if threadID == "" {
		threadID = body.ThreadID
	}
	if threadID == "" {
		threadID = senderID
	}
	role := body.SenderRole
	if role == "" {
		if body.RecipientID != "" {
			role = "admin"
		} else {
			role = "player"
		}
	}
	name := body.SenderName
	if name == "" {
		if role == "admin" {
			name = "TnT Support"
		} else {
			name = senderID
		}
	}

	msg := ChatMessage{
		ID:         "msg_" + randHex(4),
		ThreadID:   threadID,
		SenderID:   senderID,
		SenderRole: role,
		SenderName: name,
		Message:    strings.TrimSpace(body.Message),
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
		IsRead:     0,
	}
	if role == "admin" {
		msg.IsRead = 1
	}

	ps.mu.Lock()
	ps.chatMsgs = append(ps.chatMsgs, msg)
	ps.saveChatLocked()
	ps.mu.Unlock()

	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "message": msg})
}

// ---------------------------------------------------------------------------
// Engagement: Daily Check-In Streak, Lucky Spin, TnT Points & VIP Tiers
// ---------------------------------------------------------------------------

var streakSchedule = []int{5, 10, 15, 20, 30, 40, 75}

func computeVipTier(totalPts int) (tier string, nextTier string, nextThreshold int) {
	switch {
	case totalPts >= 5000:
		return "Challenger", "Max Rank", 5000
	case totalPts >= 2000:
		return "Diamond", "Challenger", 5000
	case totalPts >= 750:
		return "Gold", "Diamond", 2000
	case totalPts >= 200:
		return "Silver", "Gold", 750
	default:
		return "Bronze", "Silver", 200
	}
}

func (ps *PlatformStore) getOrInitEngagementLocked(userID string) *UserEngagement {
	if ps.engagement == nil {
		ps.engagement = make(map[string]*UserEngagement)
	}
	e, ok := ps.engagement[userID]
	if !ok {
		e = &UserEngagement{
			UserID:     userID,
			VipTier:    "Bronze",
			BonusSpins: 1, // Welcome bonus spin
		}
		ps.engagement[userID] = e
	}
	tier, _, _ := computeVipTier(e.TotalPointsEarned)
	e.VipTier = tier
	return e
}

func (ps *PlatformStore) engagementStatusPayload(e *UserEngagement) map[string]any {
	today := time.Now().UTC().Format("2006-01-02")
	tier, nextTier, nextThreshold := computeVipTier(e.TotalPointsEarned)
	return map[string]any{
		"user_id":             e.UserID,
		"points":              e.Points,
		"total_points_earned": e.TotalPointsEarned,
		"vip_tier":            tier,
		"next_tier":           nextTier,
		"next_threshold":      nextThreshold,
		"streak_days":         e.StreakDays,
		"can_checkin_today":   e.LastCheckinDate != today,
		"can_spin_today":      e.LastSpinDate != today || e.BonusSpins > 0,
		"daily_spin_free":     e.LastSpinDate != today,
		"bonus_spins":         e.BonusSpins,
		"streak_rewards":      streakSchedule,
		"point_value_usd":     0.01, // 100 points = $1.00 discount
	}
}

func (ps *PlatformStore) HandleEngagementStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID := extractUserID(r)
	ps.mu.Lock()
	e := ps.getOrInitEngagementLocked(userID)
	payload := ps.engagementStatusPayload(e)
	ps.mu.Unlock()
	writeJSON(w, http.StatusOK, payload)
}

func (ps *PlatformStore) HandleEngagementCheckIn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID := extractUserID(r)
	if userID == "" || userID == "usr_guest" {
		writeErr(w, http.StatusUnauthorized, "Please sign in to claim Daily Check-In")
		return
	}

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	yesterday := now.Add(-24 * time.Hour).Format("2006-01-02")

	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.getOrInitEngagementLocked(userID)
	if e.LastCheckinDate == today {
		writeErr(w, http.StatusConflict, "Daily Check-In already claimed today")
		return
	}

	if e.LastCheckinDate == yesterday {
		e.StreakDays = (e.StreakDays % 7) + 1
	} else {
		e.StreakDays = 1
	}
	reward := streakSchedule[e.StreakDays-1]
	e.LastCheckinDate = today
	e.Points += reward
	e.TotalPointsEarned += reward
	tier, _, _ := computeVipTier(e.TotalPointsEarned)
	e.VipTier = tier
	ps.saveEngagementLocked()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"points_awarded": reward,
		"streak_days":    e.StreakDays,
		"status":         ps.engagementStatusPayload(e),
	})
}

func (ps *PlatformStore) HandleEngagementSpin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID := extractUserID(r)
	if userID == "" || userID == "usr_guest" {
		writeErr(w, http.StatusUnauthorized, "Please sign in to spin the Lucky Wheel")
		return
	}

	today := time.Now().UTC().Format("2006-01-02")

	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.getOrInitEngagementLocked(userID)
	if e.LastSpinDate == today && e.BonusSpins <= 0 {
		writeErr(w, http.StatusConflict, "No spins left today! Top up to earn a bonus spin.")
		return
	}

	if e.LastSpinDate != today {
		e.LastSpinDate = today
	} else {
		e.BonusSpins--
	}

	type spinOption struct {
		Label  string
		Points int
		Weight int
	}
	options := []spinOption{
		{Label: "+5 TnT Pts", Points: 5, Weight: 35},
		{Label: "+10 TnT Pts", Points: 10, Weight: 30},
		{Label: "+15 TnT Pts", Points: 15, Weight: 18},
		{Label: "+25 TnT Pts", Points: 25, Weight: 10},
		{Label: "+50 TnT Pts", Points: 50, Weight: 5},
		{Label: "+100 Jackpot!", Points: 100, Weight: 2},
	}

	// Deterministic-safe weighted pick using crypto/rand byte
	roll := int(randHex(1)[0]) % 100
	acc := 0
	chosenIdx := 0
	for i, opt := range options {
		acc += opt.Weight
		if roll < acc {
			chosenIdx = i
			break
		}
	}
	chosen := options[chosenIdx]
	e.Points += chosen.Points
	e.TotalPointsEarned += chosen.Points
	tier, _, _ := computeVipTier(e.TotalPointsEarned)
	e.VipTier = tier
	ps.saveEngagementLocked()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"reward_index":   chosenIdx,
		"reward_label":   chosen.Label,
		"points_awarded": chosen.Points,
		"status":         ps.engagementStatusPayload(e),
	})
}

// RedeemPointsForOrder redeems up to 50% of orderPrice (100 pts = $1.00).
func (ps *PlatformStore) RedeemPointsForOrder(userID string, orderPrice float64) (int, float64) {
	if userID == "" || userID == "usr_guest" || orderPrice <= 0 {
		return 0, 0
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.getOrInitEngagementLocked(userID)
	if e.Points < 10 {
		return 0, 0
	}
	maxDiscount := math.Floor(orderPrice*0.50*100) / 100
	maxPtsForOrder := int(math.Floor(maxDiscount * 100))
	ptsToUse := e.Points
	if ptsToUse > maxPtsForOrder {
		ptsToUse = maxPtsForOrder
	}
	if ptsToUse < 10 {
		return 0, 0
	}
	discount := math.Round(float64(ptsToUse)) / 100.0
	e.Points -= ptsToUse
	ps.saveEngagementLocked()
	return ptsToUse, discount
}

// AwardOrderPoints rewards 10 TnT Points per $1 spent + 1 bonus Lucky Spin.
func (ps *PlatformStore) AwardOrderPoints(userID string, amountSpent float64) {
	if userID == "" || userID == "usr_guest" || amountSpent <= 0 {
		return
	}
	pts := int(math.Round(amountSpent * 10))
	if pts < 1 {
		pts = 1
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.getOrInitEngagementLocked(userID)
	e.Points += pts
	e.TotalPointsEarned += pts
	e.BonusSpins++
	tier, _, _ := computeVipTier(e.TotalPointsEarned)
	e.VipTier = tier
	ps.saveEngagementLocked()
}
