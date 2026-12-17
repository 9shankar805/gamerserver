package ludo

import "encoding/json"

// Message Type constants
const (
	// Client -> Server
	TypeJoinQueue     = "join_queue"
	TypeCreatePrivate = "create_private"
	TypeJoinPrivate   = "join_private"
	TypeStartGame     = "start_game"
	TypeRollDice      = "roll_dice"
	TypeMovePawn      = "move_pawn"
	TypeSendReaction  = "send_reaction"
	TypePong          = "pong"

	// Server -> Client
	TypeQueued        = "queued"
	TypeRoomCreated   = "room_created"
	TypeWaiting       = "waiting"
	TypeGameStart     = "game_start"
	TypeYourTurnRoll  = "your_turn_roll"
	TypeDiceRolled    = "dice_rolled"
	TypeMovablePawns  = "movable_pawns"
	TypeYourTurnMove  = "your_turn_move"
	TypePawnMoved     = "pawn_moved"
	TypePawnCaptured  = "pawn_captured"
	TypeExtraTurn     = "extra_turn"
	TypeTurnChanged   = "turn_changed"
	TypePlayerWon     = "player_won"
	TypeGameOver      = "game_over"
	TypeReaction      = "reaction"
	TypeError         = "error"
	TypePing          = "ping"
)

type Envelope struct {
	Type string `json:"type"`
}

type JoinQueueMsg struct {
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	Stake       int    `json:"stake"`
	Mode        int    `json:"mode"` // 2 or 4 players
}

type CreatePrivateMsg struct {
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	Stake       int    `json:"stake"`
	Mode        int    `json:"mode"`
}

type JoinPrivateMsg struct {
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	RoomCode    string `json:"roomCode"`
}

type MovePawnMsg struct {
	PawnIndex int `json:"pawnIndex"`
}

type SendReactionMsg struct {
	Reaction string `json:"reaction"`
}

type SeatInfo struct {
	Seat   int    `json:"seat"`
	Color  string `json:"color"`
	Empty  bool   `json:"empty"`
	Name   string `json:"name,omitempty"`
	Avatar string `json:"avatar,omitempty"`
}

type PawnSync struct {
	Index int `json:"index"`
	Step  int `json:"step"`
}

func EncodeQueued(position int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":     TypeQueued,
		"position": position,
	})
}

func EncodeRoomCreated(roomCode string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":     TypeRoomCreated,
		"roomCode": roomCode,
	})
}

func EncodeWaiting(seats []SeatInfo) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":  TypeWaiting,
		"seats": seats,
	})
}

func EncodeGameStart(seats []SeatInfo, yourSeat int, activeColors []string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":         TypeGameStart,
		"seats":        seats,
		"yourSeat":     yourSeat,
		"activeColors": activeColors,
	})
}

func EncodeYourTurnRoll(turnSeat int, turnColor string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":      TypeYourTurnRoll,
		"turnSeat":  turnSeat,
		"turnColor": turnColor,
	})
}

func EncodeDiceRolled(turnSeat int, turnColor string, diceResult int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":       TypeDiceRolled,
		"turnSeat":   turnSeat,
		"turnColor":  turnColor,
		"diceResult": diceResult,
	})
}

func EncodeMovablePawns(turnSeat int, turnColor string, movableIndices []int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":           TypeMovablePawns,
		"turnSeat":       turnSeat,
		"turnColor":      turnColor,
		"movableIndices": movableIndices,
	})
}

func EncodeYourTurnMove(movableIndices []int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":           TypeYourTurnMove,
		"movableIndices": movableIndices,
	})
}

func EncodePawnMoved(seat int, color string, pawnIndex int, fromStep int, toStep int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":      TypePawnMoved,
		"seat":      seat,
		"color":     color,
		"pawnIndex": pawnIndex,
		"fromStep":  fromStep,
		"toStep":    toStep,
	})
}

func EncodePawnCaptured(killerSeat int, killerColor string, victimSeat int, victimColor string, victimPawnIndex int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":            TypePawnCaptured,
		"killerSeat":      killerSeat,
		"killerColor":     killerColor,
		"victimSeat":      victimSeat,
		"victimColor":     victimColor,
		"victimPawnIndex": victimPawnIndex,
	})
}

func EncodeExtraTurn(reason string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":   TypeExtraTurn,
		"reason": reason,
	})
}

func EncodeTurnChanged(turnSeat int, turnColor string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":      TypeTurnChanged,
		"turnSeat":  turnSeat,
		"turnColor": turnColor,
	})
}

func EncodePlayerWon(seat int, color string, rank int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":  TypePlayerWon,
		"seat":  seat,
		"color": color,
		"rank":  rank,
	})
}

type WinnerInfo struct {
	Seat  int    `json:"seat"`
	Color string `json:"color"`
	Name  string `json:"name"`
	Rank  int    `json:"rank"`
}

func EncodeGameOver(winners []WinnerInfo) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":    TypeGameOver,
		"winners": winners,
	})
}

func EncodeReaction(seat int, reaction string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":     TypeReaction,
		"seat":     seat,
		"reaction": reaction,
	})
}

func EncodeError(message string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":    TypeError,
		"message": message,
	})
}

func EncodePing() ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypePing,
	})
}
