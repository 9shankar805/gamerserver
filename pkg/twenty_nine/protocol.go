package twenty_nine

import "encoding/json"

// Message Types
const (
	// Client -> Server
	TypeJoinQueue          = "join_queue"
	TypeCreatePrivate      = "create_private"
	TypeJoinPrivate        = "join_private"
	TypeFillBots           = "fill_bots"
	TypePlaceBid           = "place_bid"
	TypePassBid            = "pass_bid"
	TypeSelectTrump        = "select_trump"
	TypeRevealTrump        = "reveal_trump"
	TypeDeclareRoyals      = "declare_royals"
	TypePlayCard           = "play_card"
	TypeSendEmote          = "send_emote"
	TypePong               = "pong"

	// Server -> Client
	TypeQueued             = "queued"
	TypeRoomCreated        = "room_created"
	TypeWaiting            = "waiting"
	TypeGameStart          = "game_start"
	TypeDealFirstHand      = "deal_first_hand"
	TypeYourTurnBid        = "your_turn_bid"
	TypeBidPlaced          = "bid_placed"
	TypePassPlaced         = "pass_placed"
	TypeBiddingComplete    = "bidding_complete"
	TypeYourTurnTrumpSelect = "your_turn_trump_select"
	TypeTrumpSelected      = "trump_selected"
	TypeDealSecondHand     = "deal_second_hand"
	TypeYourTurnPlay       = "your_turn_play"
	TypeCardPlayed         = "card_played"
	TypeTrumpRevealed      = "trump_revealed"
	TypeRoyalsDeclared     = "royals_declared"
	TypeTrickComplete      = "trick_complete"
	TypeRoundEnd           = "round_end"
	TypeGameOver           = "game_over"
	TypeEmote              = "emote"
	TypeTurnChanged        = "turn_changed"
	TypeError              = "error"
	TypePing               = "ping"
)

type Envelope struct {
	Type string `json:"type"`
}

type JoinQueueMsg struct {
	PlayerID    string `json:"playerId"`
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	Stake       int    `json:"stake"`
}

type CreatePrivateMsg struct {
	PlayerID    string `json:"playerId"`
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	Stake       int    `json:"stake"`
}

type JoinPrivateMsg struct {
	PlayerID    string `json:"playerId"`
	DisplayName string `json:"displayName"`
	AvatarPath  string `json:"avatarPath"`
	RoomCode    string `json:"roomCode"`
}

type PlaceBidMsg struct {
	Bid     int `json:"bid"`
	BidType int `json:"bidType"` // 0=normal, 1=double, 2=redouble
}

type SelectTrumpMsg struct {
	Suit int `json:"suit"` // 0=Spades, 1=Hearts, 2=Diamonds, 3=Clubs
}

type PlayCardMsg struct {
	Card interface{} `json:"card"` // can be string "J♠" or {"suit": 0, "rank": 7}
}

type SendEmoteMsg struct {
	Emote string `json:"emote"`
}

type SeatInfo struct {
	Seat   int    `json:"seat"`
	Empty  bool   `json:"empty"`
	Name   string `json:"name,omitempty"`
	Avatar string `json:"avatar,omitempty"`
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

func EncodeGameStart(seats []SeatInfo, dealer int, yourSeat int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":     TypeGameStart,
		"seats":    seats,
		"dealer":   dealer,
		"yourSeat": yourSeat,
	})
}

func EncodeDealFirstHand(hand []Card, dealer int, round int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":   TypeDealFirstHand,
		"hand":   hand,
		"dealer": dealer,
		"round":  round,
	})
}

func EncodeYourTurnBid(currentHighBid int, minBid int, suggestedBid int, turnSeconds int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":           TypeYourTurnBid,
		"currentHighBid": currentHighBid,
		"minBid":         minBid,
		"suggestedBid":   suggestedBid,
		"turnSeconds":    turnSeconds,
	})
}

func EncodeBidPlaced(seat int, bid int, bidType int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":    TypeBidPlaced,
		"seat":    seat,
		"bid":     bid,
		"bidType": bidType,
	})
}

func EncodePassPlaced(seat int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypePassPlaced,
		"seat": seat,
	})
}

func EncodeBiddingComplete(winningBidder int, bid int, bidType int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":          TypeBiddingComplete,
		"winningBidder": winningBidder,
		"bid":           bid,
		"bidType":       bidType,
	})
}

func EncodeYourTurnTrumpSelect(turnSeconds int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":        TypeYourTurnTrumpSelect,
		"turnSeconds": turnSeconds,
	})
}

func EncodeTrumpSelected(bidderSeat int, trumpSuit *CardSuit) ([]byte, error) {
	resp := map[string]interface{}{
		"type":       TypeTrumpSelected,
		"bidderSeat": bidderSeat,
		"isSecret":   trumpSuit == nil,
	}
	if trumpSuit != nil {
		resp["trumpSuit"] = *trumpSuit
	}
	return json.Marshal(resp)
}

func EncodeDealSecondHand(fullHand []Card) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypeDealSecondHand,
		"hand": fullHand,
	})
}

func EncodeYourTurnPlay(legalMoves []Card, canRevealTrump bool, canDeclareRoyals bool, turnSeconds int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":             TypeYourTurnPlay,
		"legalMoves":       legalMoves,
		"canRevealTrump":   canRevealTrump,
		"canDeclareRoyals": canDeclareRoyals,
		"turnSeconds":      turnSeconds,
	})
}

func EncodeCardPlayed(seat int, card Card) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypeCardPlayed,
		"seat": seat,
		"card": card,
	})
}

func EncodeTrumpRevealed(revealedBySeat int, trumpSuit CardSuit) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":           TypeTrumpRevealed,
		"revealedBySeat": revealedBySeat,
		"trumpSuit":      trumpSuit,
	})
}

func EncodeRoyalsDeclared(seat int, adjustedBid int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":        TypeRoyalsDeclared,
		"seat":        seat,
		"adjustedBid": adjustedBid,
	})
}

func EncodeTrickComplete(plays []TrickPlay, winnerSeat int, pts int, team0Points int, team1Points int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":        TypeTrickComplete,
		"plays":       plays,
		"winnerSeat":  winnerSeat,
		"points":      pts,
		"team0Points": team0Points,
		"team1Points": team1Points,
	})
}

func EncodeRoundEnd(result RoundResult, setScore SetScore) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":     TypeRoundEnd,
		"result":   result,
		"setScore": setScore,
	})
}

func EncodeGameOver(winnerTeam int, setScore SetScore, totalPot int, partnershipPayout int, payoutPerWinner int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":              TypeGameOver,
		"winnerTeam":        winnerTeam,
		"setScore":          setScore,
		"totalPot":          totalPot,
		"partnershipPayout": partnershipPayout,
		"payoutPerWinner":   payoutPerWinner,
	})
}

func EncodeEmote(seat int, emote string) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":  TypeEmote,
		"seat":  seat,
		"emote": emote,
	})
}

func EncodeTurnChanged(seat int, phase string, turnSeconds int) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":        TypeTurnChanged,
		"seat":        seat,
		"phase":       phase,
		"turnSeconds": turnSeconds,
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
