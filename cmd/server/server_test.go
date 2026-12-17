package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"callbreak_server_go/pkg/admin"
	"callbreak_server_go/pkg/ludo"
	"callbreak_server_go/pkg/room"
	"callbreak_server_go/pkg/twenty_nine"
	"callbreak_server_go/pkg/wallet"
)

func TestInProcessHTTPAndAPIs(t *testing.T) {
	cbRoomManager := room.NewRoomManager()
	tnRoomManager := twenty_nine.NewRoomManager()
	ldRoomManager := ludo.NewRoomManager()
	walletStore := wallet.NewWalletStore(t.TempDir())
	adminHandler := admin.NewAdminHandler(cbRoomManager, tnRoomManager, ldRoomManager, walletStore)

	// 1. Health
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
		_, _ = rw.Write([]byte("ok"))
	}).ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "ok" {
		t.Fatalf("expected 200 ok, got %d %s", w.Code, w.Body.String())
	}

	// 2. Admin Stats
	req = httptest.NewRequest("GET", "/api/admin/stats", nil)
	w = httptest.NewRecorder()
	adminHandler.GetStats(w, req)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var stats admin.ServerStats
	if err := json.Unmarshal(w.Body.Bytes(), &stats); err != nil {
		t.Fatalf("failed to decode stats: %v", err)
	}
	if stats.CallbreakRooms != 0 || stats.TwentyNineRooms != 0 || stats.LudoRooms != 0 {
		t.Fatalf("expected 0 rooms initially")
	}

	// 3. Admin Rooms
	req = httptest.NewRequest("GET", "/api/admin/rooms?game=all", nil)
	w = httptest.NewRecorder()
	adminHandler.GetRooms(w, req)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var roomsList []admin.RoomDetail
	if err := json.Unmarshal(w.Body.Bytes(), &roomsList); err != nil {
		t.Fatalf("failed to decode rooms list: %v", err)
	}

	// 4. Payment Config
	req = httptest.NewRequest("GET", "/api/payment-config", nil)
	w = httptest.NewRecorder()
	walletStore.HandleGetPaymentConfig(w, req)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var pConfig wallet.PaymentConfig
	if err := json.Unmarshal(w.Body.Bytes(), &pConfig); err != nil {
		t.Fatalf("failed to decode payment config: %v", err)
	}
	if pConfig.PaymentMethod == "" {
		t.Fatalf("expected default payment method")
	}
}

func TestMultiGameRoomManagers(t *testing.T) {
	cbRM := room.NewRoomManager()
	tnRM := twenty_nine.NewRoomManager()
	ldRM := ludo.NewRoomManager()

	// Callbreak room creation
	cbP := &room.ConnectedPlayer{ID: "cb1", DisplayName: "CB Player"}
	cbRoom := cbRM.CreatePrivateRoom(cbP, room.StakeFree)
	if len(cbRoom.Code) != 6 {
		t.Fatalf("expected 6 char code for callbreak room, got %s", cbRoom.Code)
	}

	// 29 Cards room creation
	tnP := &twenty_nine.ConnectedPlayer{ID: "tn1", DisplayName: "TN Player"}
	tnRoom := tnRM.CreatePrivateRoom(tnP, twenty_nine.StakeFree)
	if len(tnRoom.Code) != 6 {
		t.Fatalf("expected 6 char code for 29 cards room, got %s", tnRoom.Code)
	}

	// Ludo room creation
	ldP := &ludo.ConnectedPlayer{ID: "ld1", DisplayName: "Ludo Player"}
	ldRoom := ldRM.CreatePrivateRoom(ldP, ludo.StakeFree, 2)
	if len(ldRoom.Code) < 6 {
		t.Fatalf("expected code for ludo room, got %s", ldRoom.Code)
	}

	// Verify all 3 rooms are discoverable in AdminHandler
	wStore := wallet.NewWalletStore(t.TempDir())
	adminH := admin.NewAdminHandler(cbRM, tnRM, ldRM, wStore)

	req := httptest.NewRequest("GET", "/api/admin/rooms?game=all", nil)
	w := httptest.NewRecorder()
	adminH.GetRooms(w, req)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var allRooms []admin.RoomDetail
	if err := json.Unmarshal(w.Body.Bytes(), &allRooms); err != nil {
		t.Fatalf("failed to unmarshal rooms: %v", err)
	}
	if len(allRooms) != 3 {
		t.Fatalf("expected 3 active rooms across all 3 games, got %d", len(allRooms))
	}
}

func TestBotTakeoverAndTearDown(t *testing.T) {
	// 1. Callbreak
	cbRM := room.NewRoomManager()
	p0 := &room.ConnectedPlayer{ID: "cb_p0", DisplayName: "Player 0"}
	cbRoom := cbRM.CreatePrivateRoom(p0, room.StakeFree)
	p1 := &room.ConnectedPlayer{ID: "cb_p1", DisplayName: "Player 1"}
	p2 := &room.ConnectedPlayer{ID: "cb_p2", DisplayName: "Player 2"}
	p3 := &room.ConnectedPlayer{ID: "cb_p3", DisplayName: "Player 3"}
	_, _ = cbRM.JoinPrivateRoom(p1, cbRoom.Code)
	_, _ = cbRM.JoinPrivateRoom(p2, cbRoom.Code)
	_, _ = cbRM.JoinPrivateRoom(p3, cbRoom.Code)

	onCallbreakRoomReady(cbRoom)
	if !cbRoom.Started {
		t.Fatalf("expected callbreak room to be started")
	}

	// Disconnect p0 -> should be replaced by bot
	cbRM.HandleDisconnect(p0)
	if cbRoom.OccupiedCount() != 3 {
		t.Fatalf("expected 3 occupied seats, got %d", cbRoom.OccupiedCount())
	}
	// Disconnect remaining -> room should be destroyed
	cbRM.HandleDisconnect(p1)
	cbRM.HandleDisconnect(p2)
	cbRM.HandleDisconnect(p3)
	if len(cbRM.Rooms) != 0 {
		t.Fatalf("expected 0 rooms after all players disconnected, got %d", len(cbRM.Rooms))
	}

	// 2. 29 Cards
	tnRM := twenty_nine.NewRoomManager()
	tnP0 := &twenty_nine.ConnectedPlayer{ID: "tn_p0", DisplayName: "Player 0"}
	tnRoom := tnRM.CreatePrivateRoom(tnP0, twenty_nine.StakeFree)
	tnP1 := &twenty_nine.ConnectedPlayer{ID: "tn_p1", DisplayName: "Player 1"}
	tnP2 := &twenty_nine.ConnectedPlayer{ID: "tn_p2", DisplayName: "Player 2"}
	tnP3 := &twenty_nine.ConnectedPlayer{ID: "tn_p3", DisplayName: "Player 3"}
	_, _ = tnRM.JoinPrivateRoom(tnP1, tnRoom.Code)
	_, _ = tnRM.JoinPrivateRoom(tnP2, tnRoom.Code)
	_, _ = tnRM.JoinPrivateRoom(tnP3, tnRoom.Code)

	onTwentyNineRoomReady(tnRoom)
	if !tnRoom.Started {
		t.Fatalf("expected 29 cards room to be started")
	}

	// Disconnect p0 -> should be replaced by bot
	tnRM.HandleDisconnect(tnP0)
	if tnRoom.OccupiedCount() != 3 {
		t.Fatalf("expected 3 occupied seats, got %d", tnRoom.OccupiedCount())
	}
	// Disconnect remaining -> room should be destroyed
	tnRM.HandleDisconnect(tnP1)
	tnRM.HandleDisconnect(tnP2)
	tnRM.HandleDisconnect(tnP3)
	if len(tnRM.Rooms) != 0 {
		t.Fatalf("expected 0 rooms after all 29 players disconnected, got %d", len(tnRM.Rooms))
	}

	// 3. Ludo
	ldRM := ludo.NewRoomManager()
	ldP0 := &ludo.ConnectedPlayer{ID: "ld_p0", DisplayName: "Player 0"}
	ldRoom := ldRM.CreatePrivateRoom(ldP0, ludo.StakeFree, 2)
	ldP1 := &ludo.ConnectedPlayer{ID: "ld_p1", DisplayName: "Player 1"}
	_, _ = ldRM.JoinPrivateRoom(ldP1, ldRoom.Code)

	onLudoRoomReady(ldRoom)
	if !ldRoom.Started {
		t.Fatalf("expected ludo room to be started")
	}

	// Disconnect p0 -> should be replaced by bot
	ldRM.HandleDisconnect(ldP0)
	if ldRoom.OccupiedCount() != 1 {
		t.Fatalf("expected 1 occupied seat, got %d", ldRoom.OccupiedCount())
	}
	// Disconnect remaining -> room should be destroyed
	ldRM.HandleDisconnect(ldP1)
	if len(ldRM.Rooms) != 0 {
		t.Fatalf("expected 0 rooms after all ludo players disconnected, got %d", len(ldRM.Rooms))
	}
}
