package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"callbreak_server_go/pkg/admin"
	"callbreak_server_go/pkg/game"
	"callbreak_server_go/pkg/ludo"
	"callbreak_server_go/pkg/models"
	"callbreak_server_go/pkg/notify"
	"callbreak_server_go/pkg/ops"
	"callbreak_server_go/pkg/platform"
	"callbreak_server_go/pkg/protocol"
	"callbreak_server_go/pkg/room"
	"callbreak_server_go/pkg/security"
	"callbreak_server_go/pkg/topup"
	"callbreak_server_go/pkg/twenty_nine"
	"callbreak_server_go/pkg/wallet"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for Flutter web, mobile & Next.js admin
	},
}

func loadDotEnv(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.Trim(strings.TrimSpace(line[eq+1:]), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func main() {
	loadDotEnv(".env")
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// 1. Initialize Managers
	cbRoomManager := room.NewRoomManager()
	tnRoomManager := twenty_nine.NewRoomManager()
	ldRoomManager := ludo.NewRoomManager()
	walletStore := wallet.NewWalletStore("data")
	tnRoomManager.SetWallet(walletStore)
	topupStore := topup.NewTopUpStore("data")
	topupStore.SetWallet(walletStore)
	fcmService := notify.NewFCMService("data")
	topupStore.SetNotifier(fcmService)
	platformStore := platform.NewPlatformStore("data", walletStore, topupStore)
	topupStore.SetEngagement(platformStore)
	opsStore := ops.NewOpsStore("data")
	opsStore.SetNotifier(fcmService)
	guard := security.NewGuard("data")
	adminHandler := admin.NewAdminHandler(cbRoomManager, tnRoomManager, ldRoomManager, walletStore)

	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// WebSockets: Dispatcher and Dedicated Endpoints
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		gameParam := strings.ToLower(r.URL.Query().Get("game"))
		if gameParam == "twenty_nine" || gameParam == "29" {
			handleTwentyNineWebSocket(w, r, tnRoomManager)
		} else if gameParam == "ludo" {
			handleLudoWebSocket(w, r, ldRoomManager)
		} else {
			handleCallbreakWebSocket(w, r, cbRoomManager)
		}
	})
	mux.HandleFunc("/ws/callbreak", func(w http.ResponseWriter, r *http.Request) {
		handleCallbreakWebSocket(w, r, cbRoomManager)
	})
	mux.HandleFunc("/ws/twenty_nine", func(w http.ResponseWriter, r *http.Request) {
		handleTwentyNineWebSocket(w, r, tnRoomManager)
	})
	mux.HandleFunc("/ws/29", func(w http.ResponseWriter, r *http.Request) {
		handleTwentyNineWebSocket(w, r, tnRoomManager)
	})
	mux.HandleFunc("/ws/ludo", func(w http.ResponseWriter, r *http.Request) {
		handleLudoWebSocket(w, r, ldRoomManager)
	})

	// Admin dashboard & REST APIs
	mux.HandleFunc("/admin", adminHandler.ServeAdminPage)
	mux.HandleFunc("/api/admin/stats", adminHandler.GetStats)
	mux.HandleFunc("/api/admin/rooms", adminHandler.GetRooms)
	mux.HandleFunc("/api/admin/rooms/", adminHandler.CloseRoom)
	mux.HandleFunc("/api/admin/broadcast", adminHandler.BroadcastAnnouncement)

	// Wallet & Payment APIs (For Admin Panel and Flutter Clients)
	mux.HandleFunc("/api/payment-config", walletStore.HandleGetPaymentConfig)
	mux.HandleFunc("/api/admin/payment-config", walletStore.HandleUpdatePaymentConfig)
	mux.HandleFunc("/api/topup/request", walletStore.HandleSubmitTopup)
	mux.HandleFunc("/api/admin/topups", walletStore.HandleGetTopups)
	mux.HandleFunc("/api/admin/topup/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/approve") {
			walletStore.HandleApproveTopup(w, r)
		} else if strings.HasSuffix(r.URL.Path, "/reject") {
			walletStore.HandleRejectTopup(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/withdraw/request", walletStore.HandleSubmitWithdraw)
	mux.HandleFunc("/api/admin/withdrawals", walletStore.HandleGetWithdrawals)
	mux.HandleFunc("/api/admin/withdraw/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/approve") {
			walletStore.HandleApproveWithdraw(w, r)
		} else if strings.HasSuffix(r.URL.Path, "/reject") {
			walletStore.HandleRejectWithdraw(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/player/transactions", walletStore.HandleGetPlayerTransactions)
	mux.HandleFunc("/api/player/balance", walletStore.HandleGetPlayerBalance)
	mux.HandleFunc("/api/twenty_nine/rooms", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"rooms": tnRoomManager.GetOpenRooms(),
		})
	})

	// Game Top-Up Catalog, Orders & Multi-Provider Adapter APIs
	mux.HandleFunc("/api/topups/games", topupStore.HandleGetGames)
	mux.HandleFunc("/api/topups/games/", topupStore.HandleGetPackages)
	mux.HandleFunc("/api/topups/providers", topupStore.HandleGetProviders)
	mux.HandleFunc("/api/topups/verify-player", topupStore.HandleVerifyPlayer)
	mux.HandleFunc("/api/topups/orders", topupStore.HandleCreateOrder)
	mux.HandleFunc("/api/topups/orders/", topupStore.HandleGetOrder)
	mux.HandleFunc("/api/webhooks/topup-provider", topupStore.HandleWebhook)

	// Admin Game Top-Up Management APIs (used by Games/admin_panel)
	mux.HandleFunc("/api/admin/topups/orders", topupStore.HandleAdminGetOrders)
	mux.HandleFunc("/api/admin/topups/orders/", topupStore.HandleAdminOrderAction)
	mux.HandleFunc("/api/admin/topups/games", topupStore.HandleAdminGetGames)
	mux.HandleFunc("/api/admin/topups/games/create", topupStore.HandleAdminCreateGame)
	mux.HandleFunc("/api/admin/topups/games/toggle", topupStore.HandleAdminToggleGame)
	mux.HandleFunc("/api/admin/topups/packages/create", topupStore.HandleAdminCreatePackage)
	mux.HandleFunc("/api/admin/topups/packages/update", topupStore.HandleAdminUpdatePackage)

	// Tournaments, Leaderboard, Metrics, Arcade Rewards, AI & Live Support Chat
	mux.HandleFunc("/api/tournaments", platformStore.HandleGetTournaments)
	mux.HandleFunc("/api/tournaments/", platformStore.HandleTournamentAction)
	mux.HandleFunc("/api/me/tournaments", platformStore.HandleMyTournaments)
	mux.HandleFunc("/api/admin/tournaments/create", platformStore.HandleAdminCreateTournament)
	mux.HandleFunc("/api/admin/tournaments/", platformStore.HandleAdminReleaseRoom)
	mux.HandleFunc("/api/leaderboard", platformStore.HandleLeaderboard)
	mux.HandleFunc("/api/platform/metrics", platformStore.HandlePlatformMetrics)
	mux.HandleFunc("/api/arcade/reward", platformStore.HandleArcadeReward)
	mux.HandleFunc("/api/ai/tools", platformStore.HandleAiTools)
	mux.HandleFunc("/api/ai/my-subscriptions", platformStore.HandleMyAiSubscriptions)
	mux.HandleFunc("/api/admin/ai/keys", platformStore.HandleAdminAiKeys)
	mux.HandleFunc("/api/admin/ai/keys/", platformStore.HandleAdminDeleteAiKey)
	mux.HandleFunc("/api/chat/unread-count", platformStore.HandleChatUnreadCount)
	mux.HandleFunc("/api/chat/threads", platformStore.HandleChatThreads)
	mux.HandleFunc("/api/chat/threads/", platformStore.HandleChatThreadMessages)
	mux.HandleFunc("/api/chat/send", platformStore.HandleChatSend)

	// Engagement: Daily Check-In Streak, Lucky Spin, TnT Points & VIP Tiers
	mux.HandleFunc("/api/engagement/status", platformStore.HandleEngagementStatus)
	mux.HandleFunc("/api/engagement/checkin", platformStore.HandleEngagementCheckIn)
	mux.HandleFunc("/api/engagement/spin", platformStore.HandleEngagementSpin)

	// Unified Multi-App Operations APIs (Players, Tournaments, Rewards, Coupons, Logs, Disputes, Staff, Audit)
	mux.HandleFunc("/api/admin/login", opsStore.HandleAdminLogin)
	mux.HandleFunc("/api/admin/ops", opsStore.HandleGetOps)
	mux.HandleFunc("/api/admin/ops/players/", opsStore.HandlePlayerAction)
	mux.HandleFunc("/api/admin/ops/tournaments", opsStore.HandleCreateTournament)
	mux.HandleFunc("/api/admin/ops/rewards", opsStore.HandleRewards)
	mux.HandleFunc("/api/admin/ops/rewards/", opsStore.HandleRewards)
	mux.HandleFunc("/api/admin/ops/coupons", opsStore.HandleCoupons)
	mux.HandleFunc("/api/admin/ops/coupons/", opsStore.HandleCoupons)
	mux.HandleFunc("/api/admin/ops/disputes/", opsStore.HandleDisputes)
	mux.HandleFunc("/api/admin/ops/notifications", opsStore.HandleNotifications)
	mux.HandleFunc("/api/admin/ops/staff", opsStore.HandleStaff)

	// Device & Player Ban Management APIs
	mux.HandleFunc("/api/admin/bans", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			guard.HandleGetBans(w, r)
		} else {
			guard.HandleCreateBan(w, r)
		}
	})
	mux.HandleFunc("/api/admin/bans/remove", guard.HandleRemoveBan)

	// App Client Ingestion Endpoints (for Callbreak, 29 Cards, Ludo, TopUp & Tourney, Blocky Quest)
	mux.HandleFunc("/api/player/register", opsStore.HandleRegisterPlayer)
	mux.HandleFunc("/api/player/fcm-token", fcmService.HandleRegisterToken)
	mux.HandleFunc("/api/disputes", opsStore.HandleDisputes)
	mux.HandleFunc("/api/match-history", opsStore.HandleRecordMatchHistory)
	mux.HandleFunc("/api/telemetry/crash", opsStore.HandleReportCrash)
	mux.HandleFunc("/api/telemetry/event", opsStore.HandleReportAnalyticsEvent)

	// Security + CORS Middleware
	handler := corsMiddleware(guard.Middleware(mux))

	log.Printf("=======================================================")
	log.Printf("🎮 Tri-Game Master Server listening on :%s", port)
	log.Printf("♠  Callbreak WebSocket:   ws://localhost:%s/ws/callbreak", port)
	log.Printf("🂡  29 Cards WebSocket:    ws://localhost:%s/ws/twenty_nine", port)
	log.Printf("🎲 Ludo WebSocket:        ws://localhost:%s/ws/ludo", port)
	log.Printf("📊 Admin Dashboard:       http://localhost:%s/admin", port)
	log.Printf("=======================================================")

	if err := http.ListenAndServe(":"+port, handler); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, X-Admin-Key, X-Device-Id, X-Player-Id, X-Firebase-AppCheck")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// 1. CALLBREAK WEBSOCKET HANDLER
// ─────────────────────────────────────────────────────────────────────────────

func handleCallbreakWebSocket(w http.ResponseWriter, r *http.Request, rm *room.RoomManager) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[Callbreak] WebSocket upgrade failed: %v", err)
		return
	}

	id := generateUUID()
	player := &room.ConnectedPlayer{
		ID:          id,
		Conn:        conn,
		DisplayName: "Player",
		AvatarPath:  "",
		Seat:        -1,
		Stake:       room.StakeFree,
	}

	rm.TotalConnections++
	log.Printf("[+] [Callbreak] Connected: %s", id[:8])

	done := make(chan struct{})
	pingTicker := time.NewTicker(25 * time.Second)
	defer func() {
		close(done)
		pingTicker.Stop()
		conn.Close()
		rm.HandleDisconnect(player)
		log.Printf("[-] [Callbreak] Disconnected: %s", id[:8])
	}()

	go func() {
		for {
			select {
			case <-pingTicker.C:
				pingMsg, _ := protocol.EncodePing()
				player.Send(pingMsg)
			case <-done:
				return
			}
		}
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var env protocol.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			errMsg, _ := protocol.EncodeError("Invalid JSON envelope")
			player.Send(errMsg)
			continue
		}

		switch env.Type {
		case protocol.TypePong:
			// keepalive

		case protocol.TypeJoinQueue:
			var msg protocol.JoinQueueMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				stake := room.StakeLevel(msg.Stake)
				if stake < room.StakeFree || stake > room.StakePlatinum {
					stake = room.StakeFree
				}
				rm.Enqueue(player, stake, onCallbreakRoomReady)
			}

		case protocol.TypeCreatePrivate:
			var msg protocol.CreatePrivateMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				stake := room.StakeLevel(msg.Stake)
				if stake < room.StakeFree || stake > room.StakePlatinum {
					stake = room.StakeFree
				}
				roomObj := rm.CreatePrivateRoom(player, stake)
				createdMsg, _ := protocol.EncodeRoomCreated(roomObj.Code)
				player.Send(createdMsg)
				waitMsg, _ := protocol.EncodeWaiting(roomObj.PublicSeats())
				roomObj.Broadcast(waitMsg)
			}

		case protocol.TypeJoinPrivate:
			var msg protocol.JoinPrivateMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				roomObj, errStr := rm.JoinPrivateRoom(player, msg.RoomCode)
				if errStr != "" {
					errData, _ := protocol.EncodeError(errStr)
					player.Send(errData)
					continue
				}
				waitMsg, _ := protocol.EncodeWaiting(roomObj.PublicSeats())
				roomObj.Broadcast(waitMsg)
				if roomObj.IsFull() {
					onCallbreakRoomReady(roomObj)
				}
			}

		case protocol.TypePlaceBid:
			var msg protocol.PlaceBidMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*game.ServerGame); ok {
						sg.AcceptHumanBid(player.Seat, msg.Bid)
					}
				}
			}

		case protocol.TypePlayCard:
			var msg protocol.PlayCardMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*game.ServerGame); ok {
						card, err := models.CardFromWire(msg.Card)
						if err == nil {
							sg.AcceptHumanCard(player.Seat, card)
						}
					}
				}
			}

		case protocol.TypeSendEmote:
			var msg protocol.SendEmoteMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*game.ServerGame); ok {
						sg.HandleEmote(player.Seat, msg.Emote)
					}
				}
			}

		default:
			errMsg, _ := protocol.EncodeError("Unknown message type: " + env.Type)
			player.Send(errMsg)
		}
	}
}

func onCallbreakRoomReady(r *room.GameRoom) {
	r.Started = true
	seats := r.PublicSeats()

	for i := 0; i < 4; i++ {
		p := r.Seats[i]
		if p != nil {
			startMsg, _ := protocol.EncodeGameStart(seats, 0, i)
			p.Send(startMsg)
		}
	}

	sg := game.NewServerGame(r)
	sg.StartGame()
}

// ─────────────────────────────────────────────────────────────────────────────
// 2. 29 CARDS WEBSOCKET HANDLER
// ─────────────────────────────────────────────────────────────────────────────

func handleTwentyNineWebSocket(w http.ResponseWriter, r *http.Request, rm *twenty_nine.RoomManager) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[29 Cards] WebSocket upgrade failed: %v", err)
		return
	}

	id := generateUUID()
	player := &twenty_nine.ConnectedPlayer{
		ID:          id,
		Conn:        conn,
		DisplayName: "Player",
		AvatarPath:  "",
		Seat:        -1,
		Stake:       twenty_nine.StakeFree,
	}

	rm.TotalConnections++
	log.Printf("[+] [29 Cards] Connected: %s", id[:8])

	done := make(chan struct{})
	pingTicker := time.NewTicker(25 * time.Second)
	defer func() {
		close(done)
		pingTicker.Stop()
		conn.Close()
		rm.HandleDisconnect(player)
		log.Printf("[-] [29 Cards] Disconnected: %s", id[:8])
	}()

	go func() {
		for {
			select {
			case <-pingTicker.C:
				pingMsg, _ := twenty_nine.EncodePing()
				player.Send(pingMsg)
			case <-done:
				return
			}
		}
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var env twenty_nine.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			errMsg, _ := twenty_nine.EncodeError("Invalid JSON envelope")
			player.Send(errMsg)
			continue
		}

		switch env.Type {
		case twenty_nine.TypePong:
			// keepalive

		case twenty_nine.TypeJoinQueue:
			var msg twenty_nine.JoinQueueMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.WalletID = msg.PlayerID
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				stake := twenty_nine.StakeLevel(msg.Stake)
				if stake < twenty_nine.StakeFree || stake > twenty_nine.StakePlatinum {
					stake = twenty_nine.StakeFree
				}
				if fee := stake.EntryFee(); fee > 0 {
					if rm.Wallet == nil || player.WalletID == "" || rm.Wallet.GetBalance(player.WalletID) < fee {
						errData, _ := twenty_nine.EncodeError(fmt.Sprintf("Insufficient coins: need %d coins to join", fee))
						player.Send(errData)
						continue
					}
				}
				rm.Enqueue(player, stake, onTwentyNineRoomReady)
			}

		case twenty_nine.TypeCreatePrivate:
			var msg twenty_nine.CreatePrivateMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.WalletID = msg.PlayerID
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				stake := twenty_nine.StakeLevel(msg.Stake)
				if stake < twenty_nine.StakeFree || stake > twenty_nine.StakePlatinum {
					stake = twenty_nine.StakeFree
				}
				if fee := stake.EntryFee(); fee > 0 {
					if rm.Wallet == nil || player.WalletID == "" || rm.Wallet.GetBalance(player.WalletID) < fee {
						errData, _ := twenty_nine.EncodeError(fmt.Sprintf("Insufficient coins: need %d coins to create this table", fee))
						player.Send(errData)
						continue
					}
				}
				roomObj := rm.CreatePrivateRoom(player, stake)
				createdMsg, _ := twenty_nine.EncodeRoomCreated(roomObj.Code)
				player.Send(createdMsg)
				waitMsg, _ := twenty_nine.EncodeWaiting(roomObj.PublicSeats())
				roomObj.Broadcast(waitMsg)
			}

		case twenty_nine.TypeJoinPrivate:
			var msg twenty_nine.JoinPrivateMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.WalletID = msg.PlayerID
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				if targetRoom := rm.Rooms[msg.RoomCode]; targetRoom != nil {
					if fee := targetRoom.Stake.EntryFee(); fee > 0 {
						if rm.Wallet == nil || player.WalletID == "" || rm.Wallet.GetBalance(player.WalletID) < fee {
							errData, _ := twenty_nine.EncodeError(fmt.Sprintf("Insufficient coins: need %d coins to join this table", fee))
							player.Send(errData)
							continue
						}
					}
				}
				roomObj, errStr := rm.JoinPrivateRoom(player, msg.RoomCode)
				if errStr != "" {
					errData, _ := twenty_nine.EncodeError(errStr)
					player.Send(errData)
					continue
				}
				waitMsg, _ := twenty_nine.EncodeWaiting(roomObj.PublicSeats())
				roomObj.Broadcast(waitMsg)
				if roomObj.IsFull() {
					onTwentyNineRoomReady(roomObj)
				}
			}

		case twenty_nine.TypeFillBots:
			r := rm.RoomOf(player.ID)
			if r != nil && !r.Started && r.Seats[0] != nil && r.Seats[0].ID == player.ID {
				go onTwentyNineRoomReady(r)
			}

		case twenty_nine.TypePlaceBid:
			var msg twenty_nine.PlaceBidMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
						sg.AcceptHumanBid(player.Seat, msg.Bid, msg.BidType)
					}
				}
			}

		case twenty_nine.TypePassBid:
			r := rm.RoomOf(player.ID)
			if r != nil && r.Game != nil {
				if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
					sg.AcceptHumanPass(player.Seat)
				}
			}

		case twenty_nine.TypeSelectTrump:
			var msg twenty_nine.SelectTrumpMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
						sg.AcceptHumanTrump(player.Seat, msg.Suit)
					}
				}
			}

		case twenty_nine.TypeRevealTrump:
			r := rm.RoomOf(player.ID)
			if r != nil && r.Game != nil {
				if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
					sg.AcceptHumanRevealTrump(player.Seat)
				}
			}

		case twenty_nine.TypeDeclareRoyals:
			r := rm.RoomOf(player.ID)
			if r != nil && r.Game != nil {
				if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
					sg.AcceptHumanDeclareRoyals(player.Seat)
				}
			}

		case twenty_nine.TypePlayCard:
			var msg twenty_nine.PlayCardMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
						card, err := parseCardGeneric(msg.Card)
						if err == nil {
							sg.AcceptHumanCard(player.Seat, card)
						}
					}
				}
			}

		case twenty_nine.TypeSendEmote:
			var msg twenty_nine.SendEmoteMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*twenty_nine.ServerGame29); ok {
						sg.HandleEmote(player.Seat, msg.Emote)
					}
				}
			}

		default:
			errMsg, _ := twenty_nine.EncodeError("Unknown message type: " + env.Type)
			player.Send(errMsg)
		}
	}
}

func parseCardGeneric(val interface{}) (twenty_nine.Card, error) {
	if str, ok := val.(string); ok {
		return twenty_nine.ParseCard(str)
	}
	if m, ok := val.(map[string]interface{}); ok {
		suitVal, sOk := m["suit"].(float64)
		rankVal, rOk := m["rank"].(float64)
		if sOk && rOk {
			return twenty_nine.Card{
				Suit: twenty_nine.CardSuit(int(suitVal)),
				Rank: twenty_nine.CardRank(int(rankVal)),
			}, nil
		}
	}
	return twenty_nine.Card{}, fmt.Errorf("invalid card representation")
}

func onTwentyNineRoomReady(r *twenty_nine.GameRoom) {
	if fee := r.Stake.EntryFee(); fee > 0 && r.Wallet != nil {
		var debited []*twenty_nine.ConnectedPlayer
		for i := 0; i < 4; i++ {
			p := r.Seats[i]
			if p == nil {
				continue
			}
			if p.WalletID == "" {
				for _, prev := range debited {
					r.Wallet.Credit(prev.WalletID, fee)
				}
				errMsg, _ := twenty_nine.EncodeError("Authentication required for staked tables")
				r.Broadcast(errMsg)
				return
			}
			if _, ok := r.Wallet.Debit(p.WalletID, fee); !ok {
				for _, prev := range debited {
					r.Wallet.Credit(prev.WalletID, fee)
				}
				errMsg, _ := twenty_nine.EncodeError("A player has insufficient coins. Match cancelled.")
				r.Broadcast(errMsg)
				return
			}
			debited = append(debited, p)
		}
		r.Pot = fee * 4
	}

	r.Started = true
	seats := r.PublicSeats()

	for i := 0; i < 4; i++ {
		p := r.Seats[i]
		if p != nil {
			startMsg, _ := twenty_nine.EncodeGameStart(seats, 0, i)
			p.Send(startMsg)
		}
	}

	sg := twenty_nine.NewServerGame29(r)
	sg.StartGame()
}

// ─────────────────────────────────────────────────────────────────────────────
// 3. LUDO WEBSOCKET HANDLER
// ─────────────────────────────────────────────────────────────────────────────

func handleLudoWebSocket(w http.ResponseWriter, r *http.Request, rm *ludo.RoomManager) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[Ludo] WebSocket upgrade failed: %v", err)
		return
	}

	id := generateUUID()
	player := &ludo.ConnectedPlayer{
		ID:          id,
		Conn:        conn,
		DisplayName: "Player",
		AvatarPath:  "",
		Seat:        -1,
		Color:       ludo.ColorGreen,
		Stake:       ludo.StakeFree,
	}

	rm.TotalConnections++
	log.Printf("[+] [Ludo] Connected: %s", id[:8])

	done := make(chan struct{})
	pingTicker := time.NewTicker(25 * time.Second)
	defer func() {
		close(done)
		pingTicker.Stop()
		conn.Close()
		rm.HandleDisconnect(player)
		log.Printf("[-] [Ludo] Disconnected: %s", id[:8])
	}()

	go func() {
		for {
			select {
			case <-pingTicker.C:
				pingMsg, _ := ludo.EncodePing()
				player.Send(pingMsg)
			case <-done:
				return
			}
		}
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var env ludo.Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			errMsg, _ := ludo.EncodeError("Invalid JSON envelope")
			player.Send(errMsg)
			continue
		}

		switch env.Type {
		case ludo.TypePong:
			// keepalive

		case ludo.TypeJoinQueue:
			var msg ludo.JoinQueueMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				stake := ludo.StakeLevel(msg.Stake)
				if stake < ludo.StakeFree || stake > ludo.StakePlatinum {
					stake = ludo.StakeFree
				}
				mode := msg.Mode
				if mode != 2 && mode != 4 {
					mode = 4
				}
				rm.Enqueue(player, stake, mode, onLudoRoomReady)
			}

		case ludo.TypeCreatePrivate:
			var msg ludo.CreatePrivateMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				stake := ludo.StakeLevel(msg.Stake)
				if stake < ludo.StakeFree || stake > ludo.StakePlatinum {
					stake = ludo.StakeFree
				}
				mode := msg.Mode
				if mode != 2 && mode != 4 {
					mode = 4
				}
				roomObj := rm.CreatePrivateRoom(player, stake, mode)
				createdMsg, _ := ludo.EncodeRoomCreated(roomObj.Code)
				player.Send(createdMsg)
				waitMsg, _ := ludo.EncodeWaiting(roomObj.PublicSeats())
				roomObj.Broadcast(waitMsg)
			}

		case ludo.TypeJoinPrivate:
			var msg ludo.JoinPrivateMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				player.DisplayName = msg.DisplayName
				player.AvatarPath = msg.AvatarPath
				roomObj, errStr := rm.JoinPrivateRoom(player, msg.RoomCode)
				if errStr != "" {
					errData, _ := ludo.EncodeError(errStr)
					player.Send(errData)
					continue
				}
				waitMsg, _ := ludo.EncodeWaiting(roomObj.PublicSeats())
				roomObj.Broadcast(waitMsg)
				if roomObj.IsFull() {
					onLudoRoomReady(roomObj)
				}
			}

		case ludo.TypeStartGame:
			r := rm.RoomOf(player.ID)
			if r != nil && !r.Started && r.Seats[0] == player {
				onLudoRoomReady(r)
			}

		case ludo.TypeRollDice:
			r := rm.RoomOf(player.ID)
			if r != nil && r.Game != nil {
				if sg, ok := r.Game.(*ludo.ServerGameLudo); ok {
					sg.AcceptRollDice(player.Seat)
				}
			}

		case ludo.TypeMovePawn:
			var msg ludo.MovePawnMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*ludo.ServerGameLudo); ok {
						sg.AcceptMovePawn(player.Seat, msg.PawnIndex)
					}
				}
			}

		case ludo.TypeSendReaction:
			var msg ludo.SendReactionMsg
			if err := json.Unmarshal(raw, &msg); err == nil {
				r := rm.RoomOf(player.ID)
				if r != nil && r.Game != nil {
					if sg, ok := r.Game.(*ludo.ServerGameLudo); ok {
						sg.HandleReaction(player.Seat, msg.Reaction)
					}
				}
			}

		default:
			errMsg, _ := ludo.EncodeError("Unknown message type: " + env.Type)
			player.Send(errMsg)
		}
	}
}

func onLudoRoomReady(r *ludo.GameRoom) {
	r.Started = true
	sg := ludo.NewServerGameLudo(r)
	sg.StartGame()
}

func generateUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]))
}
