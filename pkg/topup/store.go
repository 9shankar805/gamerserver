package topup

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"callbreak_server_go/pkg/wallet"
)

type EngagementHook interface {
	RedeemPointsForOrder(userID string, orderPrice float64) (int, float64)
	AwardOrderPoints(userID string, amountSpent float64)
}

type PushNotifier interface {
	SendToPlayer(playerID, title, body string)
}

type TopUpStore struct {
	mu         sync.RWMutex
	dataDir    string
	games      []Game
	orders     map[string]*TopUpOrder
	byIdemp    map[string]string
	router     *ProviderRouter
	wallet     *wallet.WalletStore
	engagement EngagementHook
	notifier   PushNotifier
}

func NewTopUpStore(dataDir string) *TopUpStore {
	s := &TopUpStore{
		dataDir: dataDir,
		orders:  make(map[string]*TopUpOrder),
		byIdemp: make(map[string]string),
		router:  NewProviderRouter(),
	}
	s.load()
	return s
}

func (s *TopUpStore) SetWallet(w *wallet.WalletStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wallet = w
}

func (s *TopUpStore) SetEngagement(e EngagementHook) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.engagement = e
}

func (s *TopUpStore) SetNotifier(n PushNotifier) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifier = n
}

func (s *TopUpStore) load() {
	_ = os.MkdirAll(s.dataDir, 0755)

	catalogPath := filepath.Join(s.dataDir, "topup_catalog.json")
	if data, err := os.ReadFile(catalogPath); err == nil {
		var games []Game
		if json.Unmarshal(data, &games) == nil && len(games) > 0 {
			s.games = games
		}
	}
	if len(s.games) == 0 {
		s.games = defaultGames()
		s.saveCatalogLocked()
	}

	ordersPath := filepath.Join(s.dataDir, "topup_orders.json")
	if data, err := os.ReadFile(ordersPath); err == nil {
		var list []*TopUpOrder
		if json.Unmarshal(data, &list) == nil {
			for _, o := range list {
				s.orders[o.ID] = o
				if o.IdempotencyKey != "" {
					s.byIdemp[o.IdempotencyKey] = o.ID
				}
			}
		}
	}
}

func (s *TopUpStore) saveCatalogLocked() {
	if data, err := json.MarshalIndent(s.games, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(s.dataDir, "topup_catalog.json"), data, 0644)
	}
}

func (s *TopUpStore) saveOrdersLocked() {
	list := make([]*TopUpOrder, 0, len(s.orders))
	for _, o := range s.orders {
		list = append(list, o)
	}
	if data, err := json.MarshalIndent(list, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(s.dataDir, "topup_orders.json"), data, 0644)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *TopUpStore) HandleGetGames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	active := make([]Game, 0, len(s.games))
	for _, g := range s.games {
		if g.Active {
			active = append(active, g)
		}
	}
	writeJSON(w, http.StatusOK, active)
}

func (s *TopUpStore) HandleGetPackages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// /api/topups/games/{id} or /api/topups/games/{id}/packages
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 || len(parts) > 5 || (len(parts) == 5 && parts[4] != "packages") {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	gameID := parts[3]

	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, g := range s.games {
		if g.ID == gameID {
			writeJSON(w, http.StatusOK, g.Packages)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "game not found")
}

func (s *TopUpStore) HandleGetProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": s.router.Status()})
}

func (s *TopUpStore) HandleVerifyPlayer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		GameID        string            `json:"gameId"`
		PackageID     string            `json:"packageId"`
		PlayerDetails map[string]string `json:"playerDetails"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.GameID == "" || len(req.PlayerDetails) == 0 {
		writeErr(w, http.StatusBadRequest, "gameId and playerDetails are required")
		return
	}

	s.mu.RLock()
	var foundGame *Game
	var foundPkg *TopUpPackage
	for i := range s.games {
		if s.games[i].ID == req.GameID {
			gCopy := s.games[i]
			foundGame = &gCopy
			for j := range s.games[i].Packages {
				if s.games[i].Packages[j].ID == req.PackageID {
					pCopy := s.games[i].Packages[j]
					foundPkg = &pCopy
					break
				}
			}
			break
		}
	}
	s.mu.RUnlock()

	if foundGame == nil {
		writeErr(w, http.StatusNotFound, "game not found")
		return
	}

	for _, field := range foundGame.RequiredPlayerFields {
		val := strings.TrimSpace(req.PlayerDetails[field.Key])
		if val == "" {
			writeJSON(w, http.StatusOK, VerifyPlayerResult{
				Verified: false,
				Source:   "format",
				Message:  fmt.Sprintf("%s is required", field.Label),
			})
			return
		}
		if field.Regex != "" {
			if matched, _ := regexp.MatchString(field.Regex, val); !matched {
				writeJSON(w, http.StatusOK, VerifyPlayerResult{
					Verified: false,
					Source:   "format",
					Message:  fmt.Sprintf("Invalid %s (%s)", field.Label, field.Hint),
				})
				return
			}
		}
	}

	result := s.router.VerifyPlayer(r.Context(), *foundGame, foundPkg, req.PlayerDetails)
	writeJSON(w, http.StatusOK, result)
}

func (s *TopUpStore) HandleCreateOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		userID := strings.TrimSpace(r.URL.Query().Get("userId"))
		if userID == "" {
			userID = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		s.mu.RLock()
		defer s.mu.RUnlock()
		list := make([]*TopUpOrder, 0)
		for _, o := range s.orders {
			if userID == "" || o.UserID == userID {
				list = append(list, o)
			}
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].CreatedAt > list[j].CreatedAt
		})
		writeJSON(w, http.StatusOK, list)
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Normalize()
	if req.GameID == "" || req.PackageID == "" || len(req.PlayerDetails) == 0 {
		writeErr(w, http.StatusBadRequest, "missing required order parameters")
		return
	}

	s.mu.Lock()
	if req.IdempotencyKey != "" {
		if existingID, ok := s.byIdemp[req.IdempotencyKey]; ok {
			if existing, exists := s.orders[existingID]; exists {
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, map[string]any{"order": existing, "isDuplicate": true})
				return
			}
		}
	}

	var foundGame *Game
	var foundPkg *TopUpPackage
	for i := range s.games {
		if s.games[i].ID == req.GameID {
			foundGame = &s.games[i]
			for j := range s.games[i].Packages {
				if s.games[i].Packages[j].ID == req.PackageID {
					foundPkg = &s.games[i].Packages[j]
					break
				}
			}
			break
		}
	}
	if foundGame == nil || foundPkg == nil {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, "game or package not found")
		return
	}

	for _, f := range foundGame.RequiredPlayerFields {
		val := req.PlayerDetails[f.Key]
		if val == "" {
			s.mu.Unlock()
			writeErr(w, http.StatusBadRequest, "field "+f.Label+" is required")
			return
		}
		if f.Regex != "" {
			if re, err := regexp.Compile(f.Regex); err == nil && !re.MatchString(val) {
				s.mu.Unlock()
				writeErr(w, http.StatusBadRequest, "invalid format for "+f.Label)
				return
			}
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	orderID := "ord_" + newRandHex(5)
	userID := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if userID == "" {
		userID = "usr_guest"
	}
	payMethod := strings.ToLower(req.PaymentMethod)
	if payMethod == "" {
		payMethod = "card"
	}
	payRef := strings.TrimSpace(req.PaymentReference)
	if payMethod == "esewa" || payMethod == "khalti" || payMethod == "fonepay" || payMethod == "imepay" {
		if len(payRef) < 4 {
			s.mu.Unlock()
			writeErr(w, http.StatusBadRequest, "Valid Transaction ID / Reference (min 4 characters) is required for "+payMethod)
			return
		}
		for _, existing := range s.orders {
			if existing.PaymentMethod == payMethod &&
				existing.PaymentReference != "" &&
				strings.EqualFold(existing.PaymentReference, payRef) &&
				existing.Status != "REJECTED" &&
				existing.Status != "FAILED" {
				s.mu.Unlock()
				writeErr(w, http.StatusConflict, "This Transaction ID / Reference has already been used for another order")
				return
			}
		}
	}

	finalAmount := foundPkg.Price
	ptsRedeemed := 0
	discountAmt := 0.0
	if req.UsePoints && s.engagement != nil {
		ptsRedeemed, discountAmt = s.engagement.RedeemPointsForOrder(userID, foundPkg.Price)
		if discountAmt > 0 {
			finalAmount = math.Round((foundPkg.Price-discountAmt)*100) / 100
			if finalAmount < 0.01 {
				finalAmount = 0.01
			}
		}
	}

	debitCoins := 0
	if payMethod == "wallet" {
		if userID == "" || userID == "usr_guest" {
			s.mu.Unlock()
			writeErr(w, http.StatusUnauthorized, "Please sign in to pay with Escrow Wallet")
			return
		}
		debitCoins = int(math.Ceil(finalAmount))
		if debitCoins < 1 {
			debitCoins = 1
		}
		if s.wallet != nil {
			if _, ok := s.wallet.Debit(userID, debitCoins); !ok {
				s.mu.Unlock()
				writeErr(w, http.StatusBadRequest, "Insufficient Escrow Wallet balance")
				return
			}
		}
	}

	order := &TopUpOrder{
		ID:               orderID,
		UserID:           userID,
		GameID:           foundGame.ID,
		PackageID:        foundPkg.ID,
		PlayerDetails:    req.PlayerDetails,
		Amount:           finalAmount,
		OriginalAmount:   foundPkg.Price,
		PointsRedeemed:   ptsRedeemed,
		DiscountAmount:   discountAmt,
		PaymentMethod:    payMethod,
		PaymentReference: payRef,
		Status:           "PENDING_PAYMENT",
		IdempotencyKey:   req.IdempotencyKey,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	gameCopy := *foundGame
	pkgCopy := *foundPkg
	walletRef := s.wallet
	s.orders[orderID] = order
	if req.IdempotencyKey != "" {
		s.byIdemp[req.IdempotencyKey] = orderID
	}
	s.saveOrdersLocked()
	s.mu.Unlock()

	if payMethod == "wallet" && gameCopy.DeliveryMethod == "auto_api" {
		res := s.router.Dispatch(r.Context(), DispatchInput{
			OrderID:       orderID,
			Game:          gameCopy,
			Package:       pkgCopy,
			PlayerDetails: req.PlayerDetails,
		})
		s.mu.Lock()
		order.Provider = res.Provider
		order.ProviderTxID = res.ProviderTxID
		order.Status = res.Status
		if res.Status == "FAILED" {
			order.DeliveryError = res.Message
			if walletRef != nil && debitCoins > 0 {
				walletRef.Credit(userID, debitCoins)
			}
		}
		order.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		s.saveOrdersLocked()
		s.mu.Unlock()
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"order":    order,
		"order_id": order.ID,
		"status":   order.Status,
		"game":     gameCopy,
		"package":  pkgCopy,
	})
}

func (s *TopUpStore) HandleGetOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}
	orderID := parts[3]

	s.mu.RLock()
	defer s.mu.RUnlock()
	order, ok := s.orders[orderID]
	if !ok {
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order})
}

func (s *TopUpStore) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var payload struct {
		OrderID      string `json:"orderId"`
		ProviderTxID string `json:"providerTxId"`
		Status       string `json:"status"`
		ErrorMessage string `json:"errorMessage"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var target *TopUpOrder
	if payload.OrderID != "" {
		target = s.orders[payload.OrderID]
	} else if payload.ProviderTxID != "" {
		for _, o := range s.orders {
			if o.ProviderTxID == payload.ProviderTxID {
				target = o
				break
			}
		}
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}

	switch strings.ToUpper(payload.Status) {
	case "DELIVERED", "COMPLETED", "SUCCESSFUL":
		target.Status = "DELIVERED"
	case "FAILED":
		target.Status = "FAILED"
		target.DeliveryError = payload.ErrorMessage
	default:
		target.Status = "PROCESSING"
	}
	if payload.ProviderTxID != "" {
		target.ProviderTxID = payload.ProviderTxID
	}
	target.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.saveOrdersLocked()

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "orderId": target.ID, "status": target.Status})
}

// ---------------------------------------------------------------------------
// Admin Handlers (for Games/admin_panel)
// ---------------------------------------------------------------------------

func (s *TopUpStore) HandleAdminGetOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]*TopUpOrder, 0, len(s.orders))
	for _, o := range s.orders {
		list = append(list, o)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt > list[j].CreatedAt
	})
	writeJSON(w, http.StatusOK, list)
}

func (s *TopUpStore) HandleAdminOrderAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// /api/admin/topups/orders/{id}/retry or /mark-delivered
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 6 {
		writeErr(w, http.StatusNotFound, "invalid order action path")
		return
	}
	orderID := parts[4]
	action := parts[5]

	s.mu.Lock()
	order, ok := s.orders[orderID]
	if !ok {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}

	if action == "mark-delivered" {
		order.Status = "DELIVERED"
		order.DeliveryError = ""
		if order.Provider == "" {
			order.Provider = "manual"
		}
		order.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		s.saveOrdersLocked()
		engRef := s.engagement
		notifRef := s.notifier
		uid := order.UserID
		amt := order.Amount
		s.mu.Unlock()
		if engRef != nil {
			engRef.AwardOrderPoints(uid, amt)
		}
		if notifRef != nil {
			notifRef.SendToPlayer(uid, "Top-Up Delivered!", fmt.Sprintf("Your order %s has been delivered. You also earned +1 Bonus Spin!", order.ID))
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "order": order})
		return
	}

	if action == "reject" {
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		reason := strings.TrimSpace(body.Reason)
		if reason == "" {
			reason = "Payment verification failed / invalid reference"
		}
		order.Status = "REJECTED"
		order.DeliveryError = reason
		order.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		s.saveOrdersLocked()
		notifRef := s.notifier
		uid := order.UserID
		s.mu.Unlock()
		if notifRef != nil {
			notifRef.SendToPlayer(uid, "Top-Up Order Rejected", fmt.Sprintf("Order %s: %s", order.ID, reason))
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "order": order})
		return
	}

	if action != "retry" {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, "unknown action")
		return
	}

	var gameCopy Game
	var pkgCopy TopUpPackage
	found := false
	for _, g := range s.games {
		if g.ID == order.GameID {
			for _, p := range g.Packages {
				if p.ID == order.PackageID {
					gameCopy = g
					pkgCopy = p
					found = true
					break
				}
			}
			break
		}
	}
	playerDetails := order.PlayerDetails
	s.mu.Unlock()

	if !found {
		writeErr(w, http.StatusNotFound, "game or package not found for order")
		return
	}

	res := s.router.Dispatch(r.Context(), DispatchInput{
		OrderID:       orderID,
		Game:          gameCopy,
		Package:       pkgCopy,
		PlayerDetails: playerDetails,
	})

	s.mu.Lock()
	order.Provider = res.Provider
	order.ProviderTxID = res.ProviderTxID
	order.Status = res.Status
	if res.Status == "FAILED" {
		order.DeliveryError = res.Message
	} else {
		order.DeliveryError = ""
	}
	order.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.saveOrdersLocked()
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "order": order})
}

func (s *TopUpStore) HandleAdminGetGames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	writeJSON(w, http.StatusOK, s.games)
}

func (s *TopUpStore) HandleAdminUpdatePackage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		GameID      string   `json:"gameId"`
		PackageID   string   `json:"packageId"`
		Provider    string   `json:"provider"`
		ProviderSKU string   `json:"providerSku"`
		Price       *float64 `json:"price"`
		Active      *bool    `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.GameID == "" || req.PackageID == "" {
		writeErr(w, http.StatusBadRequest, "gameId and packageId are required")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.games {
		if s.games[i].ID == req.GameID {
			for j := range s.games[i].Packages {
				if s.games[i].Packages[j].ID == req.PackageID {
					if req.Provider != "" {
						s.games[i].Packages[j].Provider = strings.ToLower(req.Provider)
					}
					s.games[i].Packages[j].ProviderSKU = strings.TrimSpace(req.ProviderSKU)
					if req.Price != nil && *req.Price > 0 {
						s.games[i].Packages[j].Price = *req.Price
					}
					if req.Active != nil {
						s.games[i].Packages[j].Active = *req.Active
					}
					s.saveCatalogLocked()
					writeJSON(w, http.StatusOK, map[string]any{"ok": true, "package": s.games[i].Packages[j]})
					return
				}
			}
		}
	}
	writeErr(w, http.StatusNotFound, "game or package not found")
}

func (s *TopUpStore) HandleAdminCreateGame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		ID                   string                   `json:"id"`
		Name                 string                   `json:"name"`
		Slug                 string                   `json:"slug"`
		Category             string                   `json:"category"`
		Icon                 string                   `json:"icon"`
		Banner               string                   `json:"banner"`
		DeliveryMethod       string                   `json:"deliveryMethod"`
		RequiredPlayerFields []PlayerFieldRequirement `json:"requiredPlayerFields"`
		InitialPackage       *struct {
			Name         string  `json:"name"`
			ItemQuantity string  `json:"itemQuantity"`
			Price        float64 `json:"price"`
			Badge        string  `json:"badge"`
			Provider     string  `json:"provider"`
			ProviderSKU  string  `json:"providerSku"`
		} `json:"initialPackage"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "game name is required")
		return
	}

	slug := strings.TrimSpace(req.Slug)
	if slug == "" {
		slug = strings.ToLower(regexp.MustCompile(`[^a-zA-Z0-9]+`).ReplaceAllString(name, "-"))
		slug = strings.Trim(slug, "-")
	}
	gameID := strings.TrimSpace(req.ID)
	if gameID == "" {
		gameID = "game_" + strings.ReplaceAll(slug, "-", "_")
	}
	if req.Category == "" {
		req.Category = "Battle Royale"
	}
	if req.Icon == "" {
		req.Icon = "🎮"
	}
	if req.Banner == "" {
		req.Banner = "assets/games/battleground.webp"
	}
	if req.DeliveryMethod == "" {
		req.DeliveryMethod = "auto_api"
	}
	if len(req.RequiredPlayerFields) == 0 {
		req.RequiredPlayerFields = []PlayerFieldRequirement{
			{Key: "player_id", Label: "Player UID", Regex: `^.+$`, Hint: "Enter Player ID"},
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.games {
		if g.ID == gameID {
			writeErr(w, http.StatusConflict, "game with this ID already exists")
			return
		}
	}

	var pkgs []TopUpPackage
	if req.InitialPackage != nil && strings.TrimSpace(req.InitialPackage.Name) != "" {
		prov := strings.ToLower(strings.TrimSpace(req.InitialPackage.Provider))
		if prov == "" {
			prov = "manual"
		}
		qty := strings.TrimSpace(req.InitialPackage.ItemQuantity)
		if qty == "" {
			qty = req.InitialPackage.Name
		}
		price := req.InitialPackage.Price
		if price <= 0 {
			price = 0.99
		}
		pkgs = append(pkgs, TopUpPackage{
			ID:           "pkg_" + newRandHex(4),
			GameID:       gameID,
			Name:         strings.TrimSpace(req.InitialPackage.Name),
			ItemQuantity: qty,
			Price:        price,
			Badge:        strings.TrimSpace(req.InitialPackage.Badge),
			SortOrder:    1,
			Active:       true,
			Provider:     prov,
			ProviderSKU:  strings.TrimSpace(req.InitialPackage.ProviderSKU),
		})
	}

	newGame := Game{
		ID:                   gameID,
		Name:                 name,
		Slug:                 slug,
		Category:             req.Category,
		Icon:                 req.Icon,
		Banner:               req.Banner,
		Active:               true,
		DeliveryMethod:       req.DeliveryMethod,
		RequiredPlayerFields: req.RequiredPlayerFields,
		Packages:             pkgs,
	}
	s.games = append(s.games, newGame)
	s.saveCatalogLocked()
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "game": newGame, "id": newGame.ID})
}

func (s *TopUpStore) MetricsSnapshot() (gamesCount int, ordersCount int, gmv float64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, g := range s.games {
		if g.Active {
			gamesCount++
		}
	}
	ordersCount = len(s.orders)
	for _, o := range s.orders {
		if o.Status == "DELIVERED" || o.Status == "PROCESSING" {
			gmv += o.Amount
		}
	}
	return gamesCount, ordersCount, gmv
}

func (s *TopUpStore) HandleAdminToggleGame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		GameID string `json:"gameId"`
		Active bool   `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.games {
		if s.games[i].ID == req.GameID {
			s.games[i].Active = req.Active
			s.saveCatalogLocked()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "game": s.games[i]})
			return
		}
	}
	writeErr(w, http.StatusNotFound, "game not found")
}

func (s *TopUpStore) HandleAdminCreatePackage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		GameID       string  `json:"gameId"`
		Name         string  `json:"name"`
		ItemQuantity string  `json:"itemQuantity"`
		Price        float64 `json:"price"`
		Badge        string  `json:"badge"`
		Provider     string  `json:"provider"`
		ProviderSKU  string  `json:"providerSku"`
		SortOrder    int     `json:"sortOrder"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.GameID == "" || strings.TrimSpace(req.Name) == "" || req.Price <= 0 {
		writeErr(w, http.StatusBadRequest, "gameId, name, and positive price are required")
		return
	}
	prov := strings.ToLower(strings.TrimSpace(req.Provider))
	if prov == "" {
		prov = "manual"
	}
	qty := strings.TrimSpace(req.ItemQuantity)
	if qty == "" {
		qty = strings.TrimSpace(req.Name)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.games {
		if s.games[i].ID == req.GameID {
			sortOrder := req.SortOrder
			if sortOrder <= 0 {
				sortOrder = len(s.games[i].Packages) + 1
			}
			pkg := TopUpPackage{
				ID:           "pkg_" + newRandHex(4),
				GameID:       req.GameID,
				Name:         strings.TrimSpace(req.Name),
				ItemQuantity: qty,
				Price:        req.Price,
				Badge:        strings.TrimSpace(req.Badge),
				SortOrder:    sortOrder,
				Active:       true,
				Provider:     prov,
				ProviderSKU:  strings.TrimSpace(req.ProviderSKU),
			}
			s.games[i].Packages = append(s.games[i].Packages, pkg)
			s.saveCatalogLocked()
			writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "package": pkg, "id": pkg.ID})
			return
		}
	}
	writeErr(w, http.StatusNotFound, "game not found")
}

func defaultGames() []Game {
	return []Game{
		{
			ID: "game_ff", Name: "Free Fire MAX", Slug: "free-fire", Category: "Battle Royale",
			Icon: "🔥", Banner: "assets/games/freefire.webp", Active: true, DeliveryMethod: "auto_api",
			RequiredPlayerFields: []PlayerFieldRequirement{
				{Key: "player_id", Label: "Player UID", Regex: `^[0-9]{8,12}$`, Hint: "8-12 numeric digits"},
			},
			Packages: []TopUpPackage{
				{ID: "pkg_ff_100", GameID: "game_ff", Name: "100+10 Diamonds", ItemQuantity: "110 💎", Price: 0.99, Badge: "Popular", SortOrder: 1, Active: true, Provider: "manual"},
				{ID: "pkg_ff_310", GameID: "game_ff", Name: "310+31 Diamonds", ItemQuantity: "341 💎", Price: 2.99, SortOrder: 2, Active: true, Provider: "manual"},
				{ID: "pkg_ff_520", GameID: "game_ff", Name: "520+52 Diamonds", ItemQuantity: "572 💎", Price: 4.89, Badge: "Best Value", SortOrder: 3, Active: true, Provider: "manual"},
			},
		},
		{
			ID: "game_pubg", Name: "PUBG Mobile", Slug: "pubg-mobile", Category: "Battle Royale",
			Icon: "🪖", Banner: "assets/games/battleground.webp", Active: true, DeliveryMethod: "auto_api",
			RequiredPlayerFields: []PlayerFieldRequirement{
				{Key: "player_id", Label: "Character ID", Regex: `^[0-9]{7,11}$`, Hint: "7-11 digits"},
			},
			Packages: []TopUpPackage{
				{ID: "pkg_pubg_60", GameID: "game_pubg", Name: "60 UC", ItemQuantity: "60 🟡", Price: 0.99, SortOrder: 1, Active: true, Provider: "manual"},
				{ID: "pkg_pubg_300", GameID: "game_pubg", Name: "300 + 25 Bonus UC", ItemQuantity: "325 🟡", Price: 4.89, Badge: "Popular", SortOrder: 2, Active: true, Provider: "manual"},
			},
		},
		{
			ID: "game_mlbb", Name: "Mobile Legends: Bang Bang", Slug: "mobile-legends", Category: "MOBA",
			Icon: "⚔️", Banner: "assets/games/mobilelegends.webp", Active: true, DeliveryMethod: "auto_api",
			RequiredPlayerFields: []PlayerFieldRequirement{
				{Key: "player_id", Label: "User ID", Regex: `^[0-9]{6,10}$`, Hint: "6-10 digits"},
				{Key: "server_id", Label: "Zone ID", Regex: `^[0-9]{4,5}$`, Hint: "4-5 digits"},
			},
			Packages: []TopUpPackage{
				{ID: "pkg_mlbb_86", GameID: "game_mlbb", Name: "86 Diamonds", ItemQuantity: "86 🔷", Price: 1.49, SortOrder: 1, Active: true, Provider: "manual"},
				{ID: "pkg_mlbb_172", GameID: "game_mlbb", Name: "172 Diamonds", ItemQuantity: "172 🔷", Price: 2.89, Badge: "Popular", SortOrder: 2, Active: true, Provider: "manual"},
			},
		},
		{
			ID: "game_roblox", Name: "Roblox", Slug: "roblox", Category: "Sandbox",
			Icon: "🧱", Banner: "assets/games/roblox.webp", Active: true, DeliveryMethod: "auto_api",
			RequiredPlayerFields: []PlayerFieldRequirement{
				{Key: "player_id", Label: "Roblox Username", Regex: `^.{3,20}$`, Hint: "Your Roblox handle"},
			},
			Packages: []TopUpPackage{
				{ID: "pkg_rbx_400", GameID: "game_roblox", Name: "400 Robux", ItemQuantity: "400 R$", Price: 4.89, Badge: "Popular", SortOrder: 1, Active: true, Provider: "manual"},
			},
		},
	}
}
