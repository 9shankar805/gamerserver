package twenty_nine

import (
	"testing"
	"time"

	"callbreak_server_go/pkg/wallet"
)

func TestBotQueueBackfillAnd85PercentPartnershipPayout(t *testing.T) {
	ws := wallet.NewWalletStore(t.TempDir())
	ws.Credit("user_1", 100)

	rm := NewRoomManager()
	rm.SetWallet(ws)
	rm.BotFillDelay = 50 * time.Millisecond

	readyCh := make(chan *GameRoom, 1)
	p := &ConnectedPlayer{
		ID:          "conn_1",
		WalletID:    "user_1",
		DisplayName: "Alice",
	}

	rm.Enqueue(p, StakeBronze, func(r *GameRoom) {
		readyCh <- r
	})

	var room *GameRoom
	select {
	case room = <-readyCh:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for bot-backfilled room")
	}

	if room.Stake != StakeBronze {
		t.Fatalf("expected StakeBronze, got %v", room.Stake)
	}
	if room.Seats[0] != p || room.Seats[1] != nil || room.Seats[2] != nil || room.Seats[3] != nil {
		t.Fatalf("expected seat 0 human and seats 1..3 nil (bots)")
	}

	// Simulate onTwentyNineRoomReady debit + 4-seat pot
	fee := room.Stake.EntryFee()
	if _, ok := ws.Debit(p.WalletID, fee); !ok {
		t.Fatal("expected sufficient balance to debit")
	}
	room.Pot = fee * 4
	room.Started = true

	seats := room.PublicSeats()
	for i, s := range seats {
		if s.Empty {
			t.Fatalf("seat %d should not be empty once started with bots", i)
		}
	}

	// Simulate Team 0 (human seat 0 + bot seat 2) winning the set
	g := NewServerGame29(room)
	g.mu.Lock()
	g.SetScore.Team0Score = 6
	g.HighBid = BidInfo{Amount: 16, Bidder: 0, BidType: BidNormal}
	g.Team0Points = 18
	g.Team1Points = 10
	g.finishRoundLocked(0)
	g.mu.Unlock()

	// Initial 100 - 50 entry + 85 (half of 85% of 200) = 135
	got := ws.GetBalance("user_1")
	if got != 135 {
		t.Fatalf("expected balance 135 after 85%% partnership payout, got %d", got)
	}
}
