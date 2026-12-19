package ops

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type PlayerRecord struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	App         string `json:"app"` // callbreak, twenty_nine, ludo, topup_tourney, blocky_quest
	Level       int    `json:"level"`
	Coins       int    `json:"coins"`
	WinRate     string `json:"winRate"`
	Matches     int    `json:"matches"`
	KYCStatus   string `json:"kycStatus"` // verified, pending, unverified
	Status      string `json:"status"`    // active, blocked
	BlockReason string `json:"blockReason,omitempty"`
	LastActive  string `json:"lastActive"`
}

type TournamentRecord struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	App           string `json:"app"`
	EntryFee      int    `json:"entryFee"`
	PrizePool     int    `json:"prizePool"`
	PlayersJoined int    `json:"playersJoined"`
	MaxPlayers    int    `json:"maxPlayers"`
	Status        string `json:"status"` // live, upcoming, completed
	StartsAt      string `json:"startsAt"`
}

type MatchHistoryRecord struct {
	ID       string `json:"id"`
	RoomCode string `json:"roomCode"`
	App      string `json:"app"`
	Winner   string `json:"winner"`
	Stake    string `json:"stake"`
	PotCoins int    `json:"potCoins"`
	Duration string `json:"duration"`
	EndedAt  string `json:"endedAt"`
}

type RewardRecord struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	App          string `json:"app"`
	Type         string `json:"type"`
	RewardCoins  int    `json:"rewardCoins"`
	ClaimedCount int    `json:"claimedCount"`
	Active       bool   `json:"active"`
}

type CouponRecord struct {
	Code          string `json:"code"`
	App           string `json:"app"`
	DiscountLabel string `json:"discountLabel"`
	Uses          int    `json:"uses"`
	MaxUses       int    `json:"maxUses"`
	ExpiresAt     string `json:"expiresAt"`
	Active        bool   `json:"active"`
}

type SystemLogRecord struct {
	ID        string `json:"id"`
	App       string `json:"app"`
	Level     string `json:"level"` // INFO, WARN, ERROR
	Source    string `json:"source"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

type DisputeRecord struct {
	ID         string `json:"id"`
	App        string `json:"app"`
	PlayerName string `json:"playerName"`
	Subject    string `json:"subject"`
	Category   string `json:"category"`
	Priority   string `json:"priority"` // high, medium, low
	Status     string `json:"status"`   // open, investigating, resolved
	CreatedAt  string `json:"createdAt"`
}

type StaffRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	AppAccess string `json:"appAccess"`
	LastLogin string `json:"lastLogin"`
	Active    bool   `json:"active"`
}

type AuditRecord struct {
	ID        string `json:"id"`
	Actor     string `json:"actor"`
	App       string `json:"app"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	IP        string `json:"ip"`
	Timestamp string `json:"timestamp"`
}

type NotificationRecord struct {
	ID        string `json:"id"`
	App       string `json:"app"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

type CrashRecord struct {
	ID         string `json:"id"`
	App        string `json:"app"`
	Platform   string `json:"platform"`
	AppVersion string `json:"appVersion,omitempty"`
	Error      string `json:"error"`
	StackTrace string `json:"stackTrace,omitempty"`
	Fatal      bool   `json:"fatal"`
	Timestamp  string `json:"timestamp"`
}

type AnalyticsEventRecord struct {
	ID        string            `json:"id"`
	App       string            `json:"app"`
	Event     string            `json:"event"`
	UserID    string            `json:"userId,omitempty"`
	Platform  string            `json:"platform,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	Timestamp string            `json:"timestamp"`
}

type opsPersistence struct {
	Players         []PlayerRecord         `json:"players"`
	Tournaments     []TournamentRecord     `json:"tournaments"`
	MatchHistory    []MatchHistoryRecord   `json:"matchHistory"`
	Rewards         []RewardRecord         `json:"rewards"`
	Coupons         []CouponRecord         `json:"coupons"`
	Logs            []SystemLogRecord      `json:"logs"`
	Disputes        []DisputeRecord        `json:"disputes"`
	Staff           []StaffRecord          `json:"staff"`
	AuditLogs       []AuditRecord          `json:"auditLogs"`
	Notifications   []NotificationRecord   `json:"notifications"`
	Crashes         []CrashRecord          `json:"crashes"`
	AnalyticsEvents []AnalyticsEventRecord `json:"analyticsEvents"`
}

type BroadcastNotifier interface {
	BroadcastAll(title, body string)
}

type OpsStore struct {
	mu       sync.RWMutex
	filePath string
	data     opsPersistence
	notifier BroadcastNotifier
}

func (s *OpsStore) SetNotifier(n BroadcastNotifier) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifier = n
}

func NewOpsStore(dataDir string) *OpsStore {
	_ = os.MkdirAll(dataDir, 0755)
	s := &OpsStore{
		filePath: filepath.Join(dataDir, "ops_store.json"),
		data: opsPersistence{
			Players:       []PlayerRecord{},
			Tournaments:   []TournamentRecord{},
			MatchHistory:  []MatchHistoryRecord{},
			Rewards:       []RewardRecord{},
			Coupons:       []CouponRecord{},
			Logs:          []SystemLogRecord{},
			Disputes:      []DisputeRecord{},
			Staff:           []StaffRecord{},
			AuditLogs:       []AuditRecord{},
			Notifications:   []NotificationRecord{},
			Crashes:         []CrashRecord{},
			AnalyticsEvents: []AnalyticsEventRecord{},
		},
	}
	s.load()
	return s
}

func (s *OpsStore) load() {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	var loaded opsPersistence
	if err := json.Unmarshal(raw, &loaded); err == nil {
		if loaded.Players != nil {
			s.data.Players = loaded.Players
		}
		if loaded.Tournaments != nil {
			s.data.Tournaments = loaded.Tournaments
		}
		if loaded.MatchHistory != nil {
			s.data.MatchHistory = loaded.MatchHistory
		}
		if loaded.Rewards != nil {
			s.data.Rewards = loaded.Rewards
		}
		if loaded.Coupons != nil {
			s.data.Coupons = loaded.Coupons
		}
		if loaded.Logs != nil {
			s.data.Logs = loaded.Logs
		}
		if loaded.Disputes != nil {
			s.data.Disputes = loaded.Disputes
		}
		if loaded.Staff != nil {
			s.data.Staff = loaded.Staff
		}
		if loaded.AuditLogs != nil {
			s.data.AuditLogs = loaded.AuditLogs
		}
		if loaded.Notifications != nil {
			s.data.Notifications = loaded.Notifications
		}
		if loaded.Crashes != nil {
			s.data.Crashes = loaded.Crashes
		}
		if loaded.AnalyticsEvents != nil {
			s.data.AnalyticsEvents = loaded.AnalyticsEvents
		}
	}
}

func (s *OpsStore) saveLocked() {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.filePath, raw, 0644)
}

func (s *OpsStore) AddLog(app, level, source, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := SystemLogRecord{
		ID:        fmt.Sprintf("LG-%d", time.Now().UnixNano()),
		App:       app,
		Level:     level,
		Source:    source,
		Message:   message,
		Timestamp: time.Now().Format("2006-01-02 15:04:05"),
	}
	s.data.Logs = append([]SystemLogRecord{entry}, s.data.Logs...)
	if len(s.data.Logs) > 250 {
		s.data.Logs = s.data.Logs[:250]
	}
	s.saveLocked()
}

func (s *OpsStore) AddAuditLog(actor, app, action, target, ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := AuditRecord{
		ID:        fmt.Sprintf("AUD-%d", time.Now().UnixNano()),
		Actor:     actor,
		App:       app,
		Action:    action,
		Target:    target,
		IP:        ip,
		Timestamp: time.Now().Format("2006-01-02 15:04:05"),
	}
	s.data.AuditLogs = append([]AuditRecord{entry}, s.data.AuditLogs...)
	if len(s.data.AuditLogs) > 250 {
		s.data.AuditLogs = s.data.AuditLogs[:250]
	}
	s.saveLocked()
}

func (s *OpsStore) UpsertPlayer(p PlayerRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.LastActive == "" {
		p.LastActive = time.Now().Format("2006-01-02 15:04:05")
	}
	if p.KYCStatus == "" {
		p.KYCStatus = "pending"
	}
	if p.Status == "" {
		p.Status = "active"
	}
	for i := range s.data.Players {
		if s.data.Players[i].ID == p.ID && s.data.Players[i].App == p.App {
			if p.Name != "" {
				s.data.Players[i].Name = p.Name
			}
			if p.Level > 0 {
				s.data.Players[i].Level = p.Level
			}
			if p.Coins >= 0 {
				s.data.Players[i].Coins = p.Coins
			}
			if p.Matches > 0 {
				s.data.Players[i].Matches = p.Matches
			}
			if p.WinRate != "" {
				s.data.Players[i].WinRate = p.WinRate
			}
			s.data.Players[i].LastActive = p.LastActive
			s.saveLocked()
			return
		}
	}
	s.data.Players = append([]PlayerRecord{p}, s.data.Players...)
	s.saveLocked()
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func matchApp(appFilter, itemApp string) bool {
	return appFilter == "" || appFilter == "all" || strings.EqualFold(appFilter, itemApp)
}

// HandleGetOps returns all operational datasets filtered by ?app=<scope>
func (s *OpsStore) HandleGetOps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	appFilter := strings.TrimSpace(r.URL.Query().Get("app"))
	if appFilter == "" {
		appFilter = "all"
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	res := opsPersistence{
		Players:         []PlayerRecord{},
		Tournaments:     []TournamentRecord{},
		MatchHistory:    []MatchHistoryRecord{},
		Rewards:         []RewardRecord{},
		Coupons:         []CouponRecord{},
		Logs:            []SystemLogRecord{},
		Disputes:        []DisputeRecord{},
		Staff:           []StaffRecord{},
		AuditLogs:       []AuditRecord{},
		Notifications:   []NotificationRecord{},
		Crashes:         []CrashRecord{},
		AnalyticsEvents: []AnalyticsEventRecord{},
	}

	for _, item := range s.data.Players {
		if matchApp(appFilter, item.App) {
			res.Players = append(res.Players, item)
		}
	}
	for _, item := range s.data.Tournaments {
		if matchApp(appFilter, item.App) {
			res.Tournaments = append(res.Tournaments, item)
		}
	}
	for _, item := range s.data.MatchHistory {
		if matchApp(appFilter, item.App) {
			res.MatchHistory = append(res.MatchHistory, item)
		}
	}
	for _, item := range s.data.Rewards {
		if matchApp(appFilter, item.App) {
			res.Rewards = append(res.Rewards, item)
		}
	}
	for _, item := range s.data.Coupons {
		if matchApp(appFilter, item.App) {
			res.Coupons = append(res.Coupons, item)
		}
	}
	for _, item := range s.data.Logs {
		if matchApp(appFilter, item.App) {
			res.Logs = append(res.Logs, item)
		}
	}
	for _, item := range s.data.Disputes {
		if matchApp(appFilter, item.App) {
			res.Disputes = append(res.Disputes, item)
		}
	}
	for _, item := range s.data.Staff {
		if item.AppAccess == "all" || matchApp(appFilter, item.AppAccess) {
			res.Staff = append(res.Staff, item)
		}
	}
	for _, item := range s.data.AuditLogs {
		if matchApp(appFilter, item.App) {
			res.AuditLogs = append(res.AuditLogs, item)
		}
	}
	for _, item := range s.data.Notifications {
		if matchApp(appFilter, item.App) {
			res.Notifications = append(res.Notifications, item)
		}
	}
	for _, item := range s.data.Crashes {
		if matchApp(appFilter, item.App) {
			res.Crashes = append(res.Crashes, item)
		}
	}
	for _, item := range s.data.AnalyticsEvents {
		if matchApp(appFilter, item.App) {
			res.AnalyticsEvents = append(res.AnalyticsEvents, item)
		}
	}

	writeJSON(w, http.StatusOK, res)
}

func (s *OpsStore) HandleRegisterPlayer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var p PlayerRecord
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.ID == "" || p.App == "" {
		http.Error(w, "invalid player payload (id and app required)", http.StatusBadRequest)
		return
	}
	s.UpsertPlayer(p)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "player": p})
}

func (s *OpsStore) HandlePlayerAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Path: /api/admin/ops/players/{id}/kyc or /block
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/ops/players/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	playerID, action := parts[0], parts[1]

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.data.Players {
		if s.data.Players[i].ID == playerID {
			idx = i
			break
		}
	}
	if idx == -1 {
		http.Error(w, "player not found", http.StatusNotFound)
		return
	}

	if action == "kyc" {
		var body struct {
			Status string `json:"status"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Status != "verified" && body.Status != "unverified" && body.Status != "pending" {
			http.Error(w, "invalid kyc status", http.StatusBadRequest)
			return
		}
		s.data.Players[idx].KYCStatus = body.Status
		s.data.AuditLogs = append([]AuditRecord{{
			ID:        fmt.Sprintf("AUD-%d", time.Now().UnixNano()),
			Actor:     "Admin",
			App:       s.data.Players[idx].App,
			Action:    "Updated Player KYC -> " + body.Status,
			Target:    playerID,
			IP:        r.RemoteAddr,
			Timestamp: time.Now().Format("2006-01-02 15:04:05"),
		}}, s.data.AuditLogs...)
		s.saveLocked()
		writeJSON(w, http.StatusOK, s.data.Players[idx])
		return
	}

	if action == "block" {
		var body struct {
			Blocked bool   `json:"blocked"`
			Reason  string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Blocked {
			s.data.Players[idx].Status = "blocked"
			if body.Reason != "" {
				s.data.Players[idx].BlockReason = body.Reason
			} else {
				s.data.Players[idx].BlockReason = "Suspended by Admin"
			}
		} else {
			s.data.Players[idx].Status = "active"
			s.data.Players[idx].BlockReason = ""
		}
		s.data.AuditLogs = append([]AuditRecord{{
			ID:        fmt.Sprintf("AUD-%d", time.Now().UnixNano()),
			Actor:     "Admin",
			App:       s.data.Players[idx].App,
			Action:    "Set Player Status -> " + s.data.Players[idx].Status,
			Target:    playerID,
			IP:        r.RemoteAddr,
			Timestamp: time.Now().Format("2006-01-02 15:04:05"),
		}}, s.data.AuditLogs...)
		s.saveLocked()
		writeJSON(w, http.StatusOK, s.data.Players[idx])
		return
	}

	http.NotFound(w, r)
}

func (s *OpsStore) HandleCreateTournament(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var t TournamentRecord
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil || t.Title == "" || t.App == "" {
		http.Error(w, "title and app required", http.StatusBadRequest)
		return
	}
	if t.ID == "" {
		t.ID = fmt.Sprintf("TRN-%d", time.Now().Unix())
	}
	if t.Status == "" {
		t.Status = "upcoming"
	}
	s.mu.Lock()
	s.data.Tournaments = append([]TournamentRecord{t}, s.data.Tournaments...)
	s.saveLocked()
	s.mu.Unlock()
	s.AddAuditLog("Admin", t.App, "Created Tournament", t.Title, r.RemoteAddr)
	writeJSON(w, http.StatusOK, t)
}

func (s *OpsStore) HandleRecordMatchHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var m MatchHistoryRecord
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil || m.RoomCode == "" || m.App == "" {
		http.Error(w, "roomCode and app required", http.StatusBadRequest)
		return
	}
	if m.ID == "" {
		m.ID = fmt.Sprintf("MH-%d", time.Now().UnixNano())
	}
	if m.EndedAt == "" {
		m.EndedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	s.mu.Lock()
	s.data.MatchHistory = append([]MatchHistoryRecord{m}, s.data.MatchHistory...)
	if len(s.data.MatchHistory) > 300 {
		s.data.MatchHistory = s.data.MatchHistory[:300]
	}
	s.saveLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, m)
}

func (s *OpsStore) HandleRewards(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/admin/ops/rewards/") && strings.HasSuffix(r.URL.Path, "/toggle") {
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/admin/ops/rewards/"), "/toggle")
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.data.Rewards {
			if s.data.Rewards[i].ID == id {
				s.data.Rewards[i].Active = !s.data.Rewards[i].Active
				s.saveLocked()
				writeJSON(w, http.StatusOK, s.data.Rewards[i])
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	var rw RewardRecord
	if err := json.NewDecoder(r.Body).Decode(&rw); err != nil || rw.Title == "" || rw.App == "" {
		http.Error(w, "title and app required", http.StatusBadRequest)
		return
	}
	if rw.ID == "" {
		rw.ID = fmt.Sprintf("RW-%d", time.Now().Unix())
	}
	rw.Active = true
	s.mu.Lock()
	s.data.Rewards = append([]RewardRecord{rw}, s.data.Rewards...)
	s.saveLocked()
	s.mu.Unlock()
	s.AddAuditLog("Admin", rw.App, "Created Reward", rw.Title, r.RemoteAddr)
	writeJSON(w, http.StatusOK, rw)
}

func (s *OpsStore) HandleCoupons(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/admin/ops/coupons/") && strings.HasSuffix(r.URL.Path, "/toggle") {
		code := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/admin/ops/coupons/"), "/toggle")
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.data.Coupons {
			if strings.EqualFold(s.data.Coupons[i].Code, code) {
				s.data.Coupons[i].Active = !s.data.Coupons[i].Active
				s.saveLocked()
				writeJSON(w, http.StatusOK, s.data.Coupons[i])
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	var c CouponRecord
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || c.Code == "" || c.App == "" {
		http.Error(w, "code and app required", http.StatusBadRequest)
		return
	}
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	c.Active = true
	s.mu.Lock()
	s.data.Coupons = append([]CouponRecord{c}, s.data.Coupons...)
	s.saveLocked()
	s.mu.Unlock()
	s.AddAuditLog("Admin", c.App, "Created Coupon", c.Code, r.RemoteAddr)
	writeJSON(w, http.StatusOK, c)
}

func (s *OpsStore) HandleDisputes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/admin/ops/disputes/") && strings.HasSuffix(r.URL.Path, "/resolve") {
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/admin/ops/disputes/"), "/resolve")
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.data.Disputes {
			if s.data.Disputes[i].ID == id {
				s.data.Disputes[i].Status = "resolved"
				s.saveLocked()
				writeJSON(w, http.StatusOK, s.data.Disputes[i])
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	var d DisputeRecord
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil || d.Subject == "" || d.App == "" {
		http.Error(w, "subject and app required", http.StatusBadRequest)
		return
	}
	if d.ID == "" {
		d.ID = fmt.Sprintf("DSP-%d", time.Now().Unix())
	}
	if d.Status == "" {
		d.Status = "open"
	}
	if d.Priority == "" {
		d.Priority = "medium"
	}
	if d.CreatedAt == "" {
		d.CreatedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	s.mu.Lock()
	s.data.Disputes = append([]DisputeRecord{d}, s.data.Disputes...)
	s.saveLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, d)
}

func (s *OpsStore) HandleNotifications(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var n NotificationRecord
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil || n.Title == "" {
		http.Error(w, "title required", http.StatusBadRequest)
		return
	}
	if n.App == "" {
		n.App = "all"
	}
	n.ID = fmt.Sprintf("NTF-%d", time.Now().UnixNano())
	n.CreatedAt = time.Now().Format("2006-01-02 15:04:05")
	s.mu.Lock()
	s.data.Notifications = append([]NotificationRecord{n}, s.data.Notifications...)
	s.saveLocked()
	notifRef := s.notifier
	s.mu.Unlock()
	if notifRef != nil {
		notifRef.BroadcastAll(n.Title, n.Body)
	}
	s.AddAuditLog("Admin", n.App, "Sent Push Notification", n.Title, r.RemoteAddr)
	writeJSON(w, http.StatusOK, n)
}

func (s *OpsStore) HandleStaff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var st StaffRecord
	if err := json.NewDecoder(r.Body).Decode(&st); err != nil || st.Name == "" || st.Email == "" {
		http.Error(w, "name and email required", http.StatusBadRequest)
		return
	}
	if st.ID == "" {
		st.ID = fmt.Sprintf("STF-%d", time.Now().Unix())
	}
	if st.AppAccess == "" {
		st.AppAccess = "all"
	}
	st.Active = true
	st.LastLogin = "Invited"
	s.mu.Lock()
	s.data.Staff = append([]StaffRecord{st}, s.data.Staff...)
	s.saveLocked()
	s.mu.Unlock()
	s.AddAuditLog("Admin", st.AppAccess, "Added Staff Member", st.Email, r.RemoteAddr)
	writeJSON(w, http.StatusOK, st)
}

func (s *OpsStore) HandleReportCrash(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var c CrashRecord
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || c.App == "" || c.Error == "" {
		http.Error(w, "app and error required", http.StatusBadRequest)
		return
	}
	c.ID = fmt.Sprintf("CRS-%d", time.Now().UnixNano())
	if c.Timestamp == "" {
		c.Timestamp = time.Now().Format("2006-01-02 15:04:05")
	}
	if c.Platform == "" {
		c.Platform = "unknown"
	}

	s.mu.Lock()
	s.data.Crashes = append([]CrashRecord{c}, s.data.Crashes...)
	if len(s.data.Crashes) > 300 {
		s.data.Crashes = s.data.Crashes[:300]
	}
	s.saveLocked()
	s.mu.Unlock()

	level := "WARN"
	if c.Fatal {
		level = "ERROR"
	}
	s.AddLog(c.App, level, "crash-telemetry", fmt.Sprintf("[%s] %s", c.Platform, c.Error))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": c.ID})
}

func (s *OpsStore) HandleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	expectedEmail := os.Getenv("ADMIN_EMAIL")
	if expectedEmail == "" {
		expectedEmail = "admin@trigamearena.com"
	}
	expectedPass := os.Getenv("ADMIN_PASSWORD")
	if expectedPass == "" {
		expectedPass = "Admin@123"
	}

	if !strings.EqualFold(strings.TrimSpace(body.Email), expectedEmail) || body.Password != expectedPass {
		s.AddAuditLog(strings.TrimSpace(body.Email), "all", "Failed Admin Login Attempt", "Admin Panel", r.RemoteAddr)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Invalid email or password"})
		return
	}

	s.AddAuditLog(expectedEmail, "all", "Admin Signed In", "Admin Panel", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"token": fmt.Sprintf("adm_%d", time.Now().UnixNano()),
		"admin": map[string]string{
			"name":  "Admin Master",
			"email": expectedEmail,
			"role":  "Super Admin",
		},
	})
}

func (s *OpsStore) HandleReportAnalyticsEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var ev AnalyticsEventRecord
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil || ev.App == "" || ev.Event == "" {
		http.Error(w, "app and event required", http.StatusBadRequest)
		return
	}
	ev.ID = fmt.Sprintf("EVT-%d", time.Now().UnixNano())
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().Format("2006-01-02 15:04:05")
	}

	s.mu.Lock()
	s.data.AnalyticsEvents = append([]AnalyticsEventRecord{ev}, s.data.AnalyticsEvents...)
	if len(s.data.AnalyticsEvents) > 500 {
		s.data.AnalyticsEvents = s.data.AnalyticsEvents[:500]
	}
	s.saveLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": ev.ID})
}
