package twenty_nine

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"
	"time"

	"callbreak_server_go/pkg/wallet"
	"github.com/gorilla/websocket"
)

type ConnectedPlayer struct {
	ID          string
	WalletID    string
	Conn        *websocket.Conn
	writeMu     sync.Mutex
	DisplayName string
	AvatarPath  string
	Seat        int
	Stake       StakeLevel
}

func (p *ConnectedPlayer) Send(data []byte) {
	if p == nil || p.Conn == nil {
		return
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_ = p.Conn.WriteMessage(websocket.TextMessage, data)
}

type GameRoom struct {
	mu        sync.RWMutex
	Code      string
	IsPrivate bool
	Stake     StakeLevel
	Pot       int
	Settled   bool
	Wallet    *wallet.WalletStore
	Seats     [4]*ConnectedPlayer
	Game      interface{} // *ServerGame29
	Started   bool
	CreatedAt time.Time
}

func (r *GameRoom) OccupiedCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	count := 0
	for _, p := range r.Seats {
		if p != nil {
			count++
		}
	}
	return count
}

func (r *GameRoom) IsFull() bool {
	return r.OccupiedCount() == 4
}

func (r *GameRoom) Broadcast(data []byte) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.Seats {
		if p != nil {
			p.Send(data)
		}
	}
}

func (r *GameRoom) PublicSeats() []SeatInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	seats := make([]SeatInfo, 4)
	for i := 0; i < 4; i++ {
		p := r.Seats[i]
		if p == nil {
			if r.Started {
				seats[i] = SeatInfo{
					Seat:   i,
					Empty:  false,
					Name:   fmt.Sprintf("Bot %d", i+1),
					Avatar: "",
				}
			} else {
				seats[i] = SeatInfo{Seat: i, Empty: true}
			}
		} else {
			seats[i] = SeatInfo{
				Seat:   i,
				Empty:  false,
				Name:   p.DisplayName,
				Avatar: p.AvatarPath,
			}
		}
	}
	return seats
}

type RoomManager struct {
	mu                  sync.RWMutex
	Rooms               map[string]*GameRoom
	PlayerRooms         map[string]*GameRoom
	Queues              map[StakeLevel][]*ConnectedPlayer
	queueTimers         map[StakeLevel]*time.Timer
	BotFillDelay        time.Duration
	Wallet              *wallet.WalletStore
	TotalMatchesStarted int64
	TotalConnections    int64
}

func NewRoomManager() *RoomManager {
	rm := &RoomManager{
		Rooms:        make(map[string]*GameRoom),
		PlayerRooms:  make(map[string]*GameRoom),
		Queues:       make(map[StakeLevel][]*ConnectedPlayer),
		queueTimers:  make(map[StakeLevel]*time.Timer),
		BotFillDelay: 6 * time.Second,
	}
	for s := StakeFree; s <= StakePlatinum; s++ {
		rm.Queues[s] = make([]*ConnectedPlayer, 0)
	}
	return rm
}

func (rm *RoomManager) SetWallet(w *wallet.WalletStore) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.Wallet = w
}

func (rm *RoomManager) GenerateRoomCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[idx.Int64()]
	}
	return string(b)
}

func (rm *RoomManager) CreatePrivateRoom(player *ConnectedPlayer, stake StakeLevel) *GameRoom {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	code := rm.GenerateRoomCode()
	room := &GameRoom{
		Code:      code,
		IsPrivate: true,
		Stake:     stake,
		Wallet:    rm.Wallet,
		Started:   false,
		CreatedAt: time.Now(),
	}
	player.Seat = 0
	room.Seats[0] = player

	rm.Rooms[code] = room
	rm.PlayerRooms[player.ID] = room
	return room
}

func (rm *RoomManager) JoinPrivateRoom(player *ConnectedPlayer, code string) (*GameRoom, string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	room, ok := rm.Rooms[code]
	if !ok {
		return nil, "Room not found"
	}
	if room.Started {
		return nil, "Game already started"
	}

	for i := 0; i < 4; i++ {
		if room.Seats[i] == nil {
			room.Seats[i] = player
			player.Seat = i
			rm.PlayerRooms[player.ID] = room
			return room, ""
		}
	}
	return nil, "Room is full"
}

func (rm *RoomManager) Enqueue(player *ConnectedPlayer, stake StakeLevel, onReady func(*GameRoom)) {
	rm.mu.Lock()
	queue := rm.Queues[stake]
	queue = append(queue, player)
	rm.Queues[stake] = queue
	pos := len(queue)
	rm.mu.Unlock()

	queuedMsg, _ := EncodeQueued(pos)
	player.Send(queuedMsg)

	rm.mu.Lock()
	defer rm.mu.Unlock()

	if len(rm.Queues[stake]) >= 4 {
		if t, ok := rm.queueTimers[stake]; ok && t != nil {
			t.Stop()
			delete(rm.queueTimers, stake)
		}
		matched := rm.Queues[stake][:4]
		rm.Queues[stake] = rm.Queues[stake][4:]

		room := rm.createMatchedRoomLocked(stake, matched)
		go onReady(room)
		return
	}

	// Start a backfill timer so solo/partial queues fill empty seats with bots
	if _, exists := rm.queueTimers[stake]; !exists {
		delay := rm.BotFillDelay
		if delay <= 0 {
			delay = 6 * time.Second
		}
		rm.queueTimers[stake] = time.AfterFunc(delay, func() {
			rm.mu.Lock()
			delete(rm.queueTimers, stake)
			q := rm.Queues[stake]
			if len(q) == 0 {
				rm.mu.Unlock()
				return
			}
			n := len(q)
			if n > 4 {
				n = 4
			}
			matched := q[:n]
			rm.Queues[stake] = q[n:]
			room := rm.createMatchedRoomLocked(stake, matched)
			rm.mu.Unlock()

			go onReady(room)
		})
	}
}

func (rm *RoomManager) createMatchedRoomLocked(stake StakeLevel, matched []*ConnectedPlayer) *GameRoom {
	code := rm.GenerateRoomCode()
	room := &GameRoom{
		Code:      code,
		IsPrivate: false,
		Stake:     stake,
		Wallet:    rm.Wallet,
		Started:   false,
		CreatedAt: time.Now(),
	}
	for i, p := range matched {
		p.Seat = i
		room.Seats[i] = p
		rm.PlayerRooms[p.ID] = room
	}
	rm.Rooms[code] = room
	rm.TotalMatchesStarted++
	return room
}

func (rm *RoomManager) HandleDisconnect(player *ConnectedPlayer) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	// Remove from queue
	for s, q := range rm.Queues {
		for i, p := range q {
			if p.ID == player.ID {
				rm.Queues[s] = append(q[:i], q[i+1:]...)
				break
			}
		}
	}

	room, ok := rm.PlayerRooms[player.ID]
	if !ok {
		return
	}
	delete(rm.PlayerRooms, player.ID)

	if !room.Started {
		if player.Seat >= 0 && player.Seat < 4 {
			room.Seats[player.Seat] = nil
		}
		if room.OccupiedCount() == 0 {
			delete(rm.Rooms, room.Code)
		} else {
			waitMsg, _ := EncodeWaiting(room.PublicSeats())
			room.Broadcast(waitMsg)
		}
	} else {
		// Game in progress: replace with bot so game continues seamlessly
		if player.Seat >= 0 && player.Seat < 4 {
			room.Seats[player.Seat] = nil
		}
		if room.Game != nil {
			if sg, ok := room.Game.(*ServerGame29); ok && sg != nil {
				sg.ReplaceWithBot(player.Seat)
			}
		}
		// If ALL humans left, tear down the room
		if room.OccupiedCount() == 0 {
			if room.Game != nil {
				if sg, ok := room.Game.(*ServerGame29); ok && sg != nil {
					sg.Dispose()
				}
			}
			delete(rm.Rooms, room.Code)
		}
	}
}

func (rm *RoomManager) RoomOf(playerID string) *GameRoom {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return rm.PlayerRooms[playerID]
}

type OpenRoomInfo struct {
	Code       string `json:"code"`
	HostName   string `json:"hostName"`
	Stake      int    `json:"stake"`
	StakeLabel string `json:"stakeLabel"`
	EntryFee   int    `json:"entryFee"`
	Players    int    `json:"players"`
	MaxPlayers int    `json:"maxPlayers"`
}

func (rm *RoomManager) GetOpenRooms() []OpenRoomInfo {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	list := make([]OpenRoomInfo, 0)
	for _, r := range rm.Rooms {
		r.mu.RLock()
		if !r.Started {
			count := 0
			hostName := "Player"
			for _, p := range r.Seats {
				if p != nil {
					if count == 0 && p.DisplayName != "" {
						hostName = p.DisplayName
					}
					count++
				}
			}
			if count > 0 && count < 4 {
				list = append(list, OpenRoomInfo{
					Code:       r.Code,
					HostName:   hostName,
					Stake:      int(r.Stake),
					StakeLabel: r.Stake.Label(),
					EntryFee:   r.Stake.EntryFee(),
					Players:    count,
					MaxPlayers: 4,
				})
			}
		}
		r.mu.RUnlock()
	}
	return list
}

func (rm *RoomManager) GetAllRooms() []*GameRoom {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	rooms := make([]*GameRoom, 0, len(rm.Rooms))
	for _, r := range rm.Rooms {
		rooms = append(rooms, r)
	}
	return rooms
}

func (rm *RoomManager) TotalQueueLength() int {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	count := 0
	for _, q := range rm.Queues {
		count += len(q)
	}
	return count
}

func (rm *RoomManager) CloseRoom(code string) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	room, ok := rm.Rooms[code]
	if !ok {
		return false
	}

	errMsg, _ := EncodeError("Room closed by server admin")
	for _, p := range room.Seats {
		if p != nil {
			p.Send(errMsg)
			delete(rm.PlayerRooms, p.ID)
		}
	}
	if room.Game != nil {
		if sg, ok := room.Game.(*ServerGame29); ok && sg != nil {
			sg.Dispose()
		}
	}
	delete(rm.Rooms, code)
	return true
}

func (rm *RoomManager) BroadcastAnnouncement(message string) {
	annMsg, _ := EncodeEmote(-1, "📢 "+message)
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	for _, r := range rm.Rooms {
		r.Broadcast(annMsg)
	}
}
