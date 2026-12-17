package ludo

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type ConnectedPlayer struct {
	ID          string
	Conn        *websocket.Conn
	writeMu     sync.Mutex
	DisplayName string
	AvatarPath  string
	Seat        int
	Color       LudoColor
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
	Mode      int // 2 or 4 players
	Seats     [4]*ConnectedPlayer
	Game      interface{} // *ServerGameLudo
	Started   bool
	CreatedAt time.Time
}

func (r *GameRoom) Capacity() int {
	if r.Mode == 2 {
		return 2
	}
	return 4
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
	return r.OccupiedCount() >= r.Capacity()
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
	cap := r.Capacity()
	seats := make([]SeatInfo, cap)

	colors := []LudoColor{ColorGreen, ColorYellow}
	if cap == 4 {
		colors = []LudoColor{ColorGreen, ColorYellow, ColorBlue, ColorRed}
	}

	for i := 0; i < cap; i++ {
		p := r.Seats[i]
		cStr := colors[i].String()
		if p == nil {
			seats[i] = SeatInfo{Seat: i, Color: cStr, Empty: true}
		} else {
			seats[i] = SeatInfo{
				Seat:   i,
				Color:  cStr,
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
	Queues2P            map[StakeLevel][]*ConnectedPlayer
	Queues4P            map[StakeLevel][]*ConnectedPlayer
	TotalMatchesStarted int64
	TotalConnections    int64
}

func NewRoomManager() *RoomManager {
	rm := &RoomManager{
		Rooms:       make(map[string]*GameRoom),
		PlayerRooms: make(map[string]*GameRoom),
		Queues2P:    make(map[StakeLevel][]*ConnectedPlayer),
		Queues4P:    make(map[StakeLevel][]*ConnectedPlayer),
	}
	for s := StakeFree; s <= StakePlatinum; s++ {
		rm.Queues2P[s] = make([]*ConnectedPlayer, 0)
		rm.Queues4P[s] = make([]*ConnectedPlayer, 0)
	}
	return rm
}

func (rm *RoomManager) GenerateRoomCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(9000))
	return fmt.Sprintf("LUDO-%04d", n.Int64()+1000)
}

func (rm *RoomManager) CreatePrivateRoom(player *ConnectedPlayer, stake StakeLevel, mode int) *GameRoom {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	if mode != 2 && mode != 4 {
		mode = 4
	}

	code := rm.GenerateRoomCode()
	room := &GameRoom{
		Code:      code,
		IsPrivate: true,
		Stake:     stake,
		Mode:      mode,
		Started:   false,
		CreatedAt: time.Now(),
	}
	player.Seat = 0
	player.Color = ColorGreen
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

	colors := []LudoColor{ColorGreen, ColorYellow, ColorBlue, ColorRed}
	for i := 0; i < room.Capacity(); i++ {
		if room.Seats[i] == nil {
			room.Seats[i] = player
			player.Seat = i
			player.Color = colors[i]
			rm.PlayerRooms[player.ID] = room
			return room, ""
		}
	}
	return nil, "Room is full"
}

func (rm *RoomManager) Enqueue(player *ConnectedPlayer, stake StakeLevel, mode int, onReady func(*GameRoom)) {
	rm.mu.Lock()
	if mode != 2 && mode != 4 {
		mode = 4
	}

	var queue []*ConnectedPlayer
	if mode == 2 {
		queue = append(rm.Queues2P[stake], player)
		rm.Queues2P[stake] = queue
	} else {
		queue = append(rm.Queues4P[stake], player)
		rm.Queues4P[stake] = queue
	}
	pos := len(queue)
	rm.mu.Unlock()

	queuedMsg, _ := EncodeQueued(pos)
	player.Send(queuedMsg)

	rm.mu.Lock()
	defer rm.mu.Unlock()

	targetLen := mode
	var currentQueue []*ConnectedPlayer
	if mode == 2 {
		currentQueue = rm.Queues2P[stake]
	} else {
		currentQueue = rm.Queues4P[stake]
	}

	if len(currentQueue) >= targetLen {
		matched := currentQueue[:targetLen]
		if mode == 2 {
			rm.Queues2P[stake] = currentQueue[targetLen:]
		} else {
			rm.Queues4P[stake] = currentQueue[targetLen:]
		}

		code := rm.GenerateRoomCode()
		room := &GameRoom{
			Code:      code,
			IsPrivate: false,
			Stake:     stake,
			Mode:      mode,
			Started:   false,
			CreatedAt: time.Now(),
		}
		colors := []LudoColor{ColorGreen, ColorYellow, ColorBlue, ColorRed}
		for i, p := range matched {
			p.Seat = i
			p.Color = colors[i]
			room.Seats[i] = p
			rm.PlayerRooms[p.ID] = room
		}
		rm.Rooms[code] = room
		rm.TotalMatchesStarted++

		go onReady(room)
	}
}

func (rm *RoomManager) HandleDisconnect(player *ConnectedPlayer) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	// Remove from queues
	for s, q := range rm.Queues2P {
		for i, p := range q {
			if p.ID == player.ID {
				rm.Queues2P[s] = append(q[:i], q[i+1:]...)
				break
			}
		}
	}
	for s, q := range rm.Queues4P {
		for i, p := range q {
			if p.ID == player.ID {
				rm.Queues4P[s] = append(q[:i], q[i+1:]...)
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
			if sg, ok := room.Game.(*ServerGameLudo); ok && sg != nil {
				sg.ReplaceWithBot(player.Seat)
			}
		}
		// If ALL humans left, tear down the room
		if room.OccupiedCount() == 0 {
			if room.Game != nil {
				if sg, ok := room.Game.(*ServerGameLudo); ok && sg != nil {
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
	for _, q := range rm.Queues2P {
		count += len(q)
	}
	for _, q := range rm.Queues4P {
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
		if sg, ok := room.Game.(*ServerGameLudo); ok && sg != nil {
			sg.Dispose()
		}
	}
	delete(rm.Rooms, code)
	return true
}

func (rm *RoomManager) BroadcastAnnouncement(message string) {
	annMsg, _ := EncodeReaction(-1, "📢 "+message)
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	for _, r := range rm.Rooms {
		r.Broadcast(annMsg)
	}
}
