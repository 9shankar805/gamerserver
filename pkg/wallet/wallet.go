package wallet

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type PaymentConfig struct {
	QRImageBase64 string  `json:"qrImageBase64"`
	PaymentMethod string  `json:"paymentMethod"`
	AccountName   string  `json:"accountName"`
	AccountNumber string  `json:"accountNumber"`
	Instructions  string  `json:"instructions"`
	CoinRate      float64 `json:"coinRate"`
}

type TopupRecord struct {
	ID               string    `json:"id"`
	PlayerID         string    `json:"playerId"`
	PlayerName       string    `json:"playerName"`
	AmountCoins      int       `json:"amountCoins"`
	AmountNPR        float64   `json:"amountNpr"`
	PaymentMethod    string    `json:"paymentMethod"`
	TxReference      string    `json:"txReference"`
	ScreenshotBase64 string    `json:"screenshotBase64"`
	Status           string    `json:"status"` // "pending", "approved", "rejected"
	RejectionReason  string    `json:"rejectionReason"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type WithdrawRecord struct {
	ID              string    `json:"id"`
	PlayerID        string    `json:"playerId"`
	PlayerName      string    `json:"playerName"`
	AmountCoins     int       `json:"amountCoins"`
	FeeCoins        int       `json:"feeCoins"`
	NetNPR          float64   `json:"netNpr"`
	PaymentMethod   string    `json:"paymentMethod"`
	AccountName     string    `json:"accountName"`
	AccountNumber   string    `json:"accountNumber"`
	Status          string    `json:"status"` // "pending", "approved", "rejected"
	TxReference     string    `json:"txReference"`
	RejectionReason string    `json:"rejectionReason"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type MatchEarningRecord struct {
	ID        string    `json:"id"`
	PlayerID  string    `json:"playerId"`
	RoomCode  string    `json:"roomCode"`
	EntryFee  int       `json:"entryFee"`
	TotalPot  int       `json:"totalPot"`
	Won       bool      `json:"won"`
	Payout    int       `json:"payout"`
	Net       int       `json:"net"`
	CreatedAt time.Time `json:"createdAt"`
}

type WalletStore struct {
	mu           sync.RWMutex
	dataDir      string
	Config       PaymentConfig
	Topups       map[string]*TopupRecord
	Withdrawals  map[string]*WithdrawRecord
	TopupList    []*TopupRecord
	WithdrawList []*WithdrawRecord
	Balances     map[string]int
	TotalEarned  map[string]int
	TotalStaked  map[string]int
	EarningList  []*MatchEarningRecord
}

func NewWalletStore(dataDir string) *WalletStore {
	_ = os.MkdirAll(dataDir, 0755)

	store := &WalletStore{
		dataDir:      dataDir,
		Topups:       make(map[string]*TopupRecord),
		Withdrawals:  make(map[string]*WithdrawRecord),
		TopupList:    make([]*TopupRecord, 0),
		WithdrawList: make([]*WithdrawRecord, 0),
		Balances:     make(map[string]int),
		TotalEarned:  make(map[string]int),
		TotalStaked:  make(map[string]int),
		EarningList:  make([]*MatchEarningRecord, 0),
		Config: PaymentConfig{
			QRImageBase64: "",
			PaymentMethod: "eSewa / Khalti / Bank QR",
			AccountName:   "Callbreak Games Admin",
			AccountNumber: "9801234567",
			Instructions:  "1. Scan QR and complete payment.\n2. Submit Transaction Reference ID below for instant credit.",
			CoinRate:      1.0,
		},
	}

	store.loadData()
	return store
}

func (s *WalletStore) loadData() {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfgPath := filepath.Join(s.dataDir, "payment_config.json")
	if data, err := os.ReadFile(cfgPath); err == nil {
		_ = json.Unmarshal(data, &s.Config)
	}

	topupsPath := filepath.Join(s.dataDir, "topups.json")
	if data, err := os.ReadFile(topupsPath); err == nil {
		var list []*TopupRecord
		if err := json.Unmarshal(data, &list); err == nil {
			s.TopupList = list
			for _, t := range list {
				s.Topups[t.ID] = t
			}
		}
	}

	withdrawsPath := filepath.Join(s.dataDir, "withdrawals.json")
	if data, err := os.ReadFile(withdrawsPath); err == nil {
		var list []*WithdrawRecord
		if err := json.Unmarshal(data, &list); err == nil {
			s.WithdrawList = list
			for _, w := range list {
				s.Withdrawals[w.ID] = w
			}
		}
	}

	balancesPath := filepath.Join(s.dataDir, "balances.json")
	if data, err := os.ReadFile(balancesPath); err == nil {
		var b map[string]int
		if err := json.Unmarshal(data, &b); err == nil && b != nil {
			s.Balances = b
		}
	}

	earningsPath := filepath.Join(s.dataDir, "earnings.json")
	if data, err := os.ReadFile(earningsPath); err == nil {
		var list []*MatchEarningRecord
		if err := json.Unmarshal(data, &list); err == nil {
			s.EarningList = list
			for _, e := range list {
				s.TotalStaked[e.PlayerID] += e.EntryFee
				if e.Won {
					s.TotalEarned[e.PlayerID] += e.Payout
				}
			}
		}
	}
}

func (s *WalletStore) saveEarningsLocked() {
	earningsPath := filepath.Join(s.dataDir, "earnings.json")
	if data, err := json.MarshalIndent(s.EarningList, "", "  "); err == nil {
		_ = os.WriteFile(earningsPath, data, 0644)
	}
}

// RecordMatchEarning records a player's staked match outcome (win or loss) and updates totals.
func (s *WalletStore) RecordMatchEarning(playerID, roomCode string, entryFee, totalPot int, won bool, payout int) {
	if playerID == "" || entryFee <= 0 {
		return
	}
	net := -entryFee
	if won {
		net = payout - entryFee
	}
	rec := &MatchEarningRecord{
		ID:        generateID("match"),
		PlayerID:  playerID,
		RoomCode:  roomCode,
		EntryFee:  entryFee,
		TotalPot:  totalPot,
		Won:       won,
		Payout:    payout,
		Net:       net,
		CreatedAt: time.Now(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TotalStaked[playerID] += entryFee
	if won && payout > 0 {
		s.TotalEarned[playerID] += payout
	}
	s.EarningList = append([]*MatchEarningRecord{rec}, s.EarningList...)
	s.saveEarningsLocked()
}

func (s *WalletStore) saveBalancesLocked() {
	balancesPath := filepath.Join(s.dataDir, "balances.json")
	if data, err := json.MarshalIndent(s.Balances, "", "  "); err == nil {
		_ = os.WriteFile(balancesPath, data, 0644)
	}
}

// GetBalance returns a player's current coin balance.
func (s *WalletStore) GetBalance(playerID string) int {
	if playerID == "" {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Balances[playerID]
}

func (s *WalletStore) RLockAndSnapshot(fn func(balances map[string]int, earned map[string]int)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.Balances, s.TotalEarned)
}

// Credit adds coins to a player's balance and persists it.
func (s *WalletStore) Credit(playerID string, amount int) int {
	if playerID == "" || amount <= 0 {
		return s.GetBalance(playerID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Balances[playerID] += amount
	s.saveBalancesLocked()
	return s.Balances[playerID]
}

// Debit subtracts coins from a player's balance if sufficient funds exist.
func (s *WalletStore) Debit(playerID string, amount int) (int, bool) {
	if amount <= 0 {
		return s.GetBalance(playerID), true
	}
	if playerID == "" {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.Balances[playerID]
	if cur < amount {
		return cur, false
	}
	s.Balances[playerID] = cur - amount
	s.saveBalancesLocked()
	return s.Balances[playerID], true
}

func (s *WalletStore) saveConfigLocked() {
	cfgPath := filepath.Join(s.dataDir, "payment_config.json")
	if data, err := json.MarshalIndent(s.Config, "", "  "); err == nil {
		_ = os.WriteFile(cfgPath, data, 0644)
	}
}

func (s *WalletStore) saveTopupsLocked() {
	topupsPath := filepath.Join(s.dataDir, "topups.json")
	if data, err := json.MarshalIndent(s.TopupList, "", "  "); err == nil {
		_ = os.WriteFile(topupsPath, data, 0644)
	}
}

func (s *WalletStore) saveWithdrawalsLocked() {
	withdrawsPath := filepath.Join(s.dataDir, "withdrawals.json")
	if data, err := json.MarshalIndent(s.WithdrawList, "", "  "); err == nil {
		_ = os.WriteFile(withdrawsPath, data, 0644)
	}
}

func generateID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}

// HTTP Handlers

func (s *WalletStore) HandleGetPaymentConfig(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.Config)
}

func (s *WalletStore) HandleUpdatePaymentConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var update PaymentConfig
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		http.Error(w, "Invalid body", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	if update.PaymentMethod != "" {
		s.Config.PaymentMethod = update.PaymentMethod
	}
	if update.AccountName != "" {
		s.Config.AccountName = update.AccountName
	}
	if update.AccountNumber != "" {
		s.Config.AccountNumber = update.AccountNumber
	}
	if update.Instructions != "" {
		s.Config.Instructions = update.Instructions
	}
	if update.QRImageBase64 != "" {
		s.Config.QRImageBase64 = update.QRImageBase64
	}
	if update.CoinRate > 0 {
		s.Config.CoinRate = update.CoinRate
	}
	s.saveConfigLocked()
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "config": s.Config})
}

func (s *WalletStore) HandleSubmitTopup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		PlayerID         string  `json:"playerId"`
		PlayerName       string  `json:"playerName"`
		AmountCoins      int     `json:"amountCoins"`
		AmountNPR        float64 `json:"amountNpr"`
		PaymentMethod    string  `json:"paymentMethod"`
		TxReference      string  `json:"txReference"`
		ScreenshotBase64 string  `json:"screenshotBase64"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	now := time.Now()
	rec := &TopupRecord{
		ID:               generateID("topup"),
		PlayerID:         req.PlayerID,
		PlayerName:       req.PlayerName,
		AmountCoins:      req.AmountCoins,
		AmountNPR:        req.AmountNPR,
		PaymentMethod:    req.PaymentMethod,
		TxReference:      req.TxReference,
		ScreenshotBase64: req.ScreenshotBase64,
		Status:           "pending",
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	s.mu.Lock()
	s.Topups[rec.ID] = rec
	s.TopupList = append([]*TopupRecord{rec}, s.TopupList...)
	s.saveTopupsLocked()
	s.mu.Unlock()

	log.Printf("[Wallet] New topup submitted: %s, player: %s, coins: %d", rec.ID, rec.PlayerName, rec.AmountCoins)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "record": rec})
}

func (s *WalletStore) HandleGetTopups(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.TopupList)
}

func (s *WalletStore) HandleApproveTopup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// URL format: /api/admin/topup/{id}/approve
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	id := parts[4]

	s.mu.Lock()
	rec, ok := s.Topups[id]
	if !ok {
		s.mu.Unlock()
		http.Error(w, "Topup record not found", http.StatusNotFound)
		return
	}

	alreadyApproved := rec.Status == "approved"
	rec.Status = "approved"
	rec.UpdatedAt = time.Now()
	if !alreadyApproved && rec.PlayerID != "" && rec.AmountCoins > 0 {
		s.Balances[rec.PlayerID] += rec.AmountCoins
		s.saveBalancesLocked()
	}
	newBalance := s.Balances[rec.PlayerID]
	s.saveTopupsLocked()
	s.mu.Unlock()

	log.Printf("[Wallet] Topup %s APPROVED for %s (+%d coins, balance: %d)", id, rec.PlayerName, rec.AmountCoins, newBalance)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "record": rec, "balance": newBalance})
}

func (s *WalletStore) HandleRejectTopup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	id := parts[4]

	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.Lock()
	rec, ok := s.Topups[id]
	if !ok {
		s.mu.Unlock()
		http.Error(w, "Topup record not found", http.StatusNotFound)
		return
	}

	rec.Status = "rejected"
	rec.RejectionReason = body.Reason
	rec.UpdatedAt = time.Now()
	s.saveTopupsLocked()
	s.mu.Unlock()

	log.Printf("[Wallet] Topup %s REJECTED for %s (reason: %s)", id, rec.PlayerName, body.Reason)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "record": rec})
}

func (s *WalletStore) HandleSubmitWithdraw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		PlayerID      string  `json:"playerId"`
		PlayerName    string  `json:"playerName"`
		AmountCoins   int     `json:"amountCoins"`
		FeeCoins      int     `json:"feeCoins"`
		NetNPR        float64 `json:"netNpr"`
		PaymentMethod string  `json:"paymentMethod"`
		AccountName   string  `json:"accountName"`
		AccountNumber string  `json:"accountNumber"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.AmountCoins < 100 {
		http.Error(w, "Minimum withdrawal is 100 coins", http.StatusBadRequest)
		return
	}

	now := time.Now()
	rec := &WithdrawRecord{
		ID:            generateID("wdraw"),
		PlayerID:      req.PlayerID,
		PlayerName:    req.PlayerName,
		AmountCoins:   req.AmountCoins,
		FeeCoins:      req.FeeCoins,
		NetNPR:        req.NetNPR,
		PaymentMethod: req.PaymentMethod,
		AccountName:   req.AccountName,
		AccountNumber: req.AccountNumber,
		Status:        "pending",
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	s.mu.Lock()
	if s.Balances[req.PlayerID] < req.AmountCoins {
		s.mu.Unlock()
		http.Error(w, "Insufficient coin balance", http.StatusBadRequest)
		return
	}
	s.Balances[req.PlayerID] -= req.AmountCoins
	s.saveBalancesLocked()
	s.Withdrawals[rec.ID] = rec
	s.WithdrawList = append([]*WithdrawRecord{rec}, s.WithdrawList...)
	s.saveWithdrawalsLocked()
	newBalance := s.Balances[req.PlayerID]
	s.mu.Unlock()

	log.Printf("[Wallet] New withdrawal requested: %s, player: %s, amount: %d coins (remaining: %d)", rec.ID, rec.PlayerName, rec.AmountCoins, newBalance)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "record": rec, "balance": newBalance})
}

func (s *WalletStore) HandleGetWithdrawals(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.WithdrawList)
}

func (s *WalletStore) HandleApproveWithdraw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	id := parts[4]

	var body struct {
		TxReference string `json:"txReference"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.Lock()
	rec, ok := s.Withdrawals[id]
	if !ok {
		s.mu.Unlock()
		http.Error(w, "Withdrawal record not found", http.StatusNotFound)
		return
	}

	rec.Status = "completed"
	rec.TxReference = body.TxReference
	rec.UpdatedAt = time.Now()
	s.saveWithdrawalsLocked()
	s.mu.Unlock()

	log.Printf("[Wallet] Withdrawal %s COMPLETED for %s (tx: %s)", id, rec.PlayerName, body.TxReference)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "record": rec})
}

func (s *WalletStore) HandleRejectWithdraw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 5 {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	id := parts[4]

	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	s.mu.Lock()
	rec, ok := s.Withdrawals[id]
	if !ok {
		s.mu.Unlock()
		http.Error(w, "Withdrawal record not found", http.StatusNotFound)
		return
	}

	wasPending := rec.Status == "pending"
	rec.Status = "rejected"
	rec.RejectionReason = body.Reason
	rec.UpdatedAt = time.Now()
	if wasPending && rec.PlayerID != "" && rec.AmountCoins > 0 {
		s.Balances[rec.PlayerID] += rec.AmountCoins
		s.saveBalancesLocked()
	}
	s.saveWithdrawalsLocked()
	s.mu.Unlock()

	log.Printf("[Wallet] Withdrawal %s REJECTED for %s (reason: %s)", id, rec.PlayerName, body.Reason)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "record": rec})
}

func (s *WalletStore) HandleGetPlayerTransactions(w http.ResponseWriter, r *http.Request) {
	playerID := r.URL.Query().Get("playerId")
	if playerID == "" {
		playerID = r.URL.Query().Get("player_id")
	}
	if playerID == "" {
		http.Error(w, "Missing playerId", http.StatusBadRequest)
		return
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var playerTopups []*TopupRecord
	for _, t := range s.TopupList {
		if t.PlayerID == playerID {
			playerTopups = append(playerTopups, t)
		}
	}

	var playerWithdrawals []*WithdrawRecord
	for _, w := range s.WithdrawList {
		if w.PlayerID == playerID {
			playerWithdrawals = append(playerWithdrawals, w)
		}
	}

	var playerEarnings []*MatchEarningRecord
	for _, e := range s.EarningList {
		if e.PlayerID == playerID {
			playerEarnings = append(playerEarnings, e)
		}
	}

	resp := map[string]interface{}{
		"balance":       s.Balances[playerID],
		"totalEarned":   s.TotalEarned[playerID],
		"totalStaked":   s.TotalStaked[playerID],
		"topups":        playerTopups,
		"withdrawals":   playerWithdrawals,
		"matchEarnings": playerEarnings,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *WalletStore) HandleGetPlayerBalance(w http.ResponseWriter, r *http.Request) {
	playerID := r.URL.Query().Get("playerId")
	if playerID == "" {
		playerID = r.URL.Query().Get("player_id")
	}
	if playerID == "" {
		http.Error(w, "Missing playerId", http.StatusBadRequest)
		return
	}

	s.mu.RLock()
	bal := s.Balances[playerID]
	earned := s.TotalEarned[playerID]
	staked := s.TotalStaked[playerID]
	onlineGames := 0
	onlineWins := 0
	for _, e := range s.EarningList {
		if e.PlayerID == playerID {
			onlineGames++
			if e.Won {
				onlineWins++
			}
		}
	}
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"playerId":    playerID,
		"balance":     bal,
		"totalEarned": earned,
		"totalStaked": staked,
		"onlineGames": onlineGames,
		"onlineWins":  onlineWins,
	})
}
