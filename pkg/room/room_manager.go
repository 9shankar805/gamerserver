package room

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"callbreak_server_go/pkg/protocol"
)

type StakeLevel int

const (
	StakeFree StakeLevel = iota
	StakeBronze
	StakeSilver
	StakeGold
	StakePlatinum
)

func (s StakeLevel) EntryFee() int {
	switch s {
	case StakeFree:
		return 0
	case StakeBronze:
		return 50
	case StakeSilver:
		return 200
	case StakeGold:
		return 500
	case StakePlatinum:
		return 2000
	default:
		return 0
	}
}

func (s StakeLevel) Label() string {
	switch s {
	case StakeFree:
		return "Free"
	case StakeBronze:
		return "Bronze"
	case StakeSilver:
		return "Silver"
	case StakeGold:
		return "Gold"
	case StakePlatinum:
		return "Platinum"
	default:
		return "Unknown"
	}
}

type ConnectedPlayer struct {
	ID          string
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

type RoomGameInstance interface {
	ReplaceWithBot(seat int)
	Dispose()
}

type GameRoom struct {
	mu         sync.RWMutex
	Code       string
	IsPrivate  bool
	Stake      StakeLevel
	Seats      [4]*ConnectedPlayer
	Game       interface{} // RoomGameInstance (*ServerGame)
	Started    bool
	CreatedAt  time.Time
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

func (r *GameRoom) NextEmptySeat() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i, p := range r.Seats {
		if p == nil {
			return i
		}
	}
	return -1
}

func (r *GameRoom) RemoveByCID(cid string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, p := range r.Seats {
		if p != nil && p.ID == cid {
			r.Seats[i] = nil
			return i
		}
	}
	return -1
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

func (r *GameRoom) BroadcastExcept(exceptSeat int, data []byte) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i, p := range r.Seats {
		if i != exceptSeat && p != nil {
			p.Send(data)
		}
	}
}

func (r *GameRoom) PublicSeats() []protocol.SeatInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	seats := make([]protocol.SeatInfo, 4)
	for i := 0; i < 4; i++ {
		p := r.Seats[i]
		if p == nil {
			seats[i] = protocol.SeatInfo{Seat: i, Empty: true}
		} else {
			seats[i] = protocol.SeatInfo{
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
	mu                sync.RWMutex
	Rooms             map[string]*GameRoom
	Queue             []*ConnectedPlayer
	PlayerRoom        map[string]string // player ID -> room code
	TotalMatchesStarted int64
	TotalConnections    int64
}

func NewRoomManager() *RoomManager {
	return &RoomManager{
		Rooms:      make(map[string]*GameRoom),
		Queue:      make([]*ConnectedPlayer, 0),
		PlayerRoom: make(map[string]string),
	}
}

func (rm *RoomManager) Enqueue(player *ConnectedPlayer, stake StakeLevel, onRoomReady func(*GameRoom)) {
	rm.mu.Lock()
	player.Stake = stake
	rm.Queue = append(rm.Queue, player)

	// Send queue position
	qPos := len(rm.Queue)
	data, _ := protocol.EncodeQueued(qPos)
	player.Send(data)

	// Notify others in queue
	for i, p := range rm.Queue {
		d, _ := protocol.EncodeQueued(i + 1)
		p.Send(d)
	}

	// Match players with identical stake level
	var matched []*ConnectedPlayer
	for _, p := range rm.Queue {
		if p.Stake == stake {
			matched = append(matched, p)
		}
	}

	var roomToStart *GameRoom
	if len(matched) >= 4 {
		four := matched[:4]
		// Remove four from queue
		newQueue := make([]*ConnectedPlayer, 0, len(rm.Queue)-4)
		for _, p := range rm.Queue {
			found := false
			for _, m := range four {
				if p.ID == m.ID {
					found = true
					break
				}
			}
			if !found {
				newQueue = append(newQueue, p)
			}
		}
		rm.Queue = newQueue

		roomToStart = rm.createRoomLocked(false, stake)
		for i, p := range four {
			roomToStart.Seats[i] = p
			p.Seat = i
			rm.PlayerRoom[p.ID] = roomToStart.Code
		}
		rm.TotalMatchesStarted++
	}
	rm.mu.Unlock()

	if roomToStart != nil {
		onRoomReady(roomToStart)
	}
}

func (rm *RoomManager) CreatePrivateRoom(host *ConnectedPlayer, stake StakeLevel) *GameRoom {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	room := rm.createRoomLocked(true, stake)
	room.Seats[0] = host
	host.Seat = 0
	rm.PlayerRoom[host.ID] = room.Code
	return room
}

func (rm *RoomManager) JoinPrivateRoom(player *ConnectedPlayer, code string) (*GameRoom, string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	room, exists := rm.Rooms[code]
	if !exists {
		return nil, fmt.Sprintf("Room %s not found.", code)
	}
	if !room.IsPrivate {
		return nil, "Not a private room."
	}
	if room.IsFull() {
		return nil, "Room is full."
	}
	if room.Started {
		return nil, "Game already in progress."
	}

	seat := room.NextEmptySeat()
	room.Seats[seat] = player
	player.Seat = seat
	rm.PlayerRoom[player.ID] = room.Code
	return room, ""
}

func (rm *RoomManager) RoomOf(playerID string) *GameRoom {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	code, exists := rm.PlayerRoom[playerID]
	if !exists {
		return nil
	}
	return rm.Rooms[code]
}

func (rm *RoomManager) HandleDisconnect(player *ConnectedPlayer) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	// Remove from queue if waiting
	newQueue := make([]*ConnectedPlayer, 0, len(rm.Queue))
	for _, p := range rm.Queue {
		if p.ID != player.ID {
			newQueue = append(newQueue, p)
		}
	}
	rm.Queue = newQueue

	code, exists := rm.PlayerRoom[player.ID]
	if !exists {
		return
	}
	delete(rm.PlayerRoom, player.ID)

	room, hasRoom := rm.Rooms[code]
	if !hasRoom {
		return
	}

	seat := room.RemoveByCID(player.ID)
	if room.Started && seat >= 0 {
		// Game in progress: replace with bot so game continues seamlessly
		if gi, ok := room.Game.(RoomGameInstance); ok && gi != nil {
			gi.ReplaceWithBot(seat)
		}
		// If ALL humans left, tear down the room
		if room.OccupiedCount() == 0 {
			if gi, ok := room.Game.(RoomGameInstance); ok && gi != nil {
				gi.Dispose()
			}
			delete(rm.Rooms, code)
		}
	} else if room.OccupiedCount() == 0 {
		delete(rm.Rooms, code)
	} else {
		// Broadcast updated seats to remaining players
		waitingMsg, _ := protocol.EncodeWaiting(room.PublicSeats())
		room.Broadcast(waitingMsg)
	}
}

func (rm *RoomManager) CloseRoom(code string) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	room, exists := rm.Rooms[code]
	if !exists {
		return false
	}

	errMsg, _ := protocol.EncodeError("Room has been closed by the server administrator.")
	room.Broadcast(errMsg)

	if gi, ok := room.Game.(RoomGameInstance); ok && gi != nil {
		gi.Dispose()
	}

	for _, p := range room.Seats {
		if p != nil {
			delete(rm.PlayerRoom, p.ID)
		}
	}
	delete(rm.Rooms, code)
	return true
}

func (rm *RoomManager) GetAllRooms() []*GameRoom {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	list := make([]*GameRoom, 0, len(rm.Rooms))
	for _, r := range rm.Rooms {
		list = append(list, r)
	}
	return list
}

func (rm *RoomManager) BroadcastAll(msg []byte) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	for _, r := range rm.Rooms {
		r.Broadcast(msg)
	}
	for _, p := range rm.Queue {
		p.Send(msg)
	}
}

func (rm *RoomManager) createRoomLocked(isPrivate bool, stake StakeLevel) *GameRoom {
	code := rm.generateCodeLocked()
	room := &GameRoom{
		Code:      code,
		IsPrivate: isPrivate,
		Stake:     stake,
		CreatedAt: time.Now(),
	}
	rm.Rooms[code] = room
	return room
}

func (rm *RoomManager) generateCodeLocked() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	for {
		b := make([]byte, 6)
		for i := range b {
			idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
			b[i] = chars[idx.Int64()]
		}
		code := string(b)
		if _, exists := rm.Rooms[code]; !exists {
			return code
		}
	}
}
