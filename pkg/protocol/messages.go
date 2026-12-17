package protocol

import (
	"encoding/json"
	"callbreak_server_go/pkg/models"
)

// Wire protocol message type constants
const (
	// Client -> Server
	TypeJoinQueue     = "join_queue"
	TypeCreatePrivate = "create_private"
	TypeJoinPrivate   = "join_private"
	TypePlaceBid      = "place_bid"
	TypePlayCard      = "play_card"
	TypeSendEmote     = "send_emote"
	TypePong          = "pong"

	// Server -> Client
	TypeQueued        = "queued"
	TypeRoomCreated   = "room_created"
	TypeWaiting       = "waiting"
	TypeGameStart     = "game_start"
	TypeDealHand      = "deal_hand"
	TypeBidPlaced     = "bid_placed"
	TypeYourTurnBid   = "your_turn_bid"
	TypeCardPlayed    = "card_played"
	TypeYourTurnPlay  = "your_turn_play"
	TypeTrickComplete = "trick_complete"
	TypeRoundEnd      = "round_end"
	TypeGameOver      = "game_over"
	TypeEmote         = "emote"
	TypeError         = "error"
	TypePing          = "ping"
)

// Base incoming envelope
type Envelope struct {
	Type string `json:"type"`
}

// Client -> Server
type JoinQueueMsg struct {
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	Stake       int    `json:"stake"`
}

type CreatePrivateMsg struct {
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	Stake       int    `json:"stake"`
}

type JoinPrivateMsg struct {
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	RoomCode    string `json:"roomCode"`
}

type PlaceBidMsg struct {
	Bid int `json:"bid"`
}

type PlayCardMsg struct {
	Card string `json:"card"`
}

type SendEmoteMsg struct {
	Emote string `json:"emote"`
}

// Seat representation for lobby and game_start
type SeatInfo struct {
	Seat   int    `json:"seat"`
	Empty  bool   `json:"empty"`
	Name   string `json:"name,omitempty"`
	Avatar string `json:"avatar,omitempty"`
}

// Server -> Client encoders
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

func EncodeGameStart(seats []SeatInfo, dealer int, yourSeat int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":     TypeGameStart,
		"seats":    seats,
		"dealer":   dealer,
		"yourSeat": yourSeat,
	})
}

func EncodeDealHand(hand []models.PlayingCard, dealer int, round int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":   TypeDealHand,
		"hand":   hand,
		"dealer": dealer,
		"round":  round,
	})
}

func EncodeBidPlaced(seat int, bid int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypeBidPlaced,
		"seat": seat,
		"bid":  bid,
	})
}

func EncodeYourTurnBid(suggestedBid int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":         TypeYourTurnBid,
		"suggestedBid": suggestedBid,
	})
}

func EncodeCardPlayed(seat int, cardWire string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypeCardPlayed,
		"seat": seat,
		"card": cardWire,
	})
}

func EncodeYourTurnPlay(legalMoves []string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":       TypeYourTurnPlay,
		"legalMoves": legalMoves,
	})
}

type TrickPlayWire struct {
	Seat int    `json:"seat"`
	Card string `json:"card"`
}

func EncodeTrickComplete(plays []TrickPlayWire, winnerSeat int, tricksWon []int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":       TypeTrickComplete,
		"plays":      plays,
		"winnerSeat": winnerSeat,
		"tricksWon":  tricksWon,
	})
}

func EncodeRoundEnd(result models.RoundResult) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":   TypeRoundEnd,
		"result": result,
	})
}

func EncodeGameOver(result models.RoundResult, winnerSeat int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":       TypeGameOver,
		"result":     result,
		"winnerSeat": winnerSeat,
	})
}

func EncodeEmote(seat int, emote string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":  TypeEmote,
		"seat":  seat,
		"emote": emote,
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
