# Tri-Game Master Server (Go) & Admin Dashboard

High-performance, memory-efficient unified game server written in Go supporting **all three games**:
1. **Callbreak** (52-card trick-taking game)
2. **29 Cards** (32-card South Asian partnership trick-taking game)
3. **Ludo** (Classic 2-4 player board game with authoritative server physics & dice)

Also features an embedded real-time web Admin Dashboard (`/admin`), multi-game REST APIs, and an integrated Wallet/Payment manager for the Next.js admin panel and Flutter clients.

---

## 🎮 Supported Games & Features

### 1. ♠ Callbreak Engine (`/ws/callbreak`, `/ws`)
- **Full 52-Card Engine**: Fisher-Yates shuffle, Spades trump, strict suit-following rules, trick winner resolution.
- **Scoring**: Authentic Callbreak rules (`+bid + 0.1 * overtricks` or `-bid`).
- **5-Round autoritative match loop** with bot AI and stakeholder queues.

### 2. 🂡 29 Cards Engine (`/ws/twenty_nine`, `/ws/29`)
- **32-Card Engine**: J (3pts), 9 (2pts), A (1pt), 10 (1pt), K (0), Q (0), 8 (0), 7 (0). Total 28 card points + last trick bonus = 29.
- **Bidding Phase**: 16 to 28 bidding auction clockwise with Double and Redouble support.
- **Secret Trump Selection**: Winning bidder selects secret trump card/suit; hidden until revealed.
- **Mid-Game Trump Reveal**: Players unable to follow suit trigger trump reveal.
- **Royals (Marriage) Rule**: King + Queen of trump declarations (+4 or -4 points to target).
- **Set Scoring**: Red/Black pips (-6 to +6 game chips) with game over detection.
- **Smart Bot AI**: Evaluates 4-card hands, picks trump, and executes tactical card plays.

### 3. 🎲 Ludo Engine (`/ws/ludo`)
- **Authoritative Server Dice**: Prevents client dice manipulation (1-6 random).
- **Movement Validation**: 57-step coordinate paths for Green, Yellow, Blue, Red.
- **Rules**:
  - Roll 6 to exit base/yard to starting step 0.
  - Extra rolls on 6 and on kills. Triple 6 penalty passes turn.
  - 8 safe zones (starts & stars).
  - Kill / Capture mechanics sends victim pawns back to yard.
  - Exact roll to enter Home (step 56).
- **Turn Timers**: 15s turn timeout with intelligent auto-roll and auto-move.
- **Tactical Bot AI**: Evaluates kill priority, base exit, safety, and progress.

---

## 💰 Integrated Wallet & Payment Management
Compatible with the Next.js Admin Panel (`admin_panel`) and mobile Flutter clients:
- `GET /api/payment-config`
- `POST /api/admin/payment-config`
- `POST /api/topup/request`
- `GET /api/admin/topups`
- `POST /api/admin/topup/{id}/approve` & `POST /api/admin/topup/{id}/reject`
- `POST /api/withdraw/request`
- `GET /api/admin/withdrawals`
- `POST /api/admin/withdraw/{id}/approve` & `POST /api/admin/withdraw/{id}/reject`
- `GET /api/player/transactions`

---

## 🚀 Quick Start

### 1. Build and Run
```bash
cd Game_server
go build -o bin/server ./cmd/server
./bin/server
```

Or run directly:
```bash
go run ./cmd/server
```

### 2. Environment Variables
- `PORT`: Port to listen on (default: `8080`).

```bash
PORT=8080 ./bin/server
```

### 3. Endpoints
- **Callbreak WebSocket**: `ws://localhost:8080/ws/callbreak` (or `ws://localhost:8080/ws`)
- **29 Cards WebSocket**: `ws://localhost:8080/ws/twenty_nine` (or `ws://localhost:8080/ws/29`)
- **Ludo WebSocket**: `ws://localhost:8080/ws/ludo`
- **Health Check**: `http://localhost:8080/health`
- **Admin Dashboard UI**: `http://localhost:8080/admin`
- **Admin Stats API**: `http://localhost:8080/api/admin/stats`
- **Admin Rooms API**: `http://localhost:8080/api/admin/rooms?game=all|callbreak|twenty_nine|ludo`
- **Close Room API**: `POST http://localhost:8080/api/admin/rooms/{code}/close`
- **Broadcast Alert API**: `POST http://localhost:8080/api/admin/broadcast`

---

## 🧪 Running Tests

```bash
go test -v ./...
```
