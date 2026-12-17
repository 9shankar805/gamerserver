package security

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BanRecord represents a banned device or player entry persisted on disk.
type BanRecord struct {
	ID        string `json:"id"`
	DeviceID  string `json:"deviceId,omitempty"`
	PlayerID  string `json:"playerId,omitempty"`
	Reason    string `json:"reason"`
	BannedBy  string `json:"bannedBy"`
	CreatedAt string `json:"createdAt"`
}

type banStoreFile struct {
	Bans []BanRecord `json:"bans"`
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

// Guard enforces security headers, per-IP rate limits, device/player bans,
// and optional ADMIN_API_KEY authentication for /api/admin/* endpoints.
type Guard struct {
	mu          sync.RWMutex
	filePath    string
	bans        []BanRecord
	adminAPIKey string

	rlMu      sync.Mutex
	rateMap   map[string]*rateEntry
	rateLimit int
	rateWin   time.Duration
}

// NewGuard creates a security guard backed by dataDir/bans.json.
func NewGuard(dataDir string) *Guard {
	_ = os.MkdirAll(dataDir, 0o755)
	g := &Guard{
		filePath:    filepath.Join(dataDir, "bans.json"),
		adminAPIKey: strings.TrimSpace(os.Getenv("ADMIN_API_KEY")),
		rateMap:     make(map[string]*rateEntry),
		rateLimit:   240,
		rateWin:     time.Minute,
	}
	g.load()
	return g
}

func (g *Guard) load() {
	raw, err := os.ReadFile(g.filePath)
	if err != nil {
		return
	}
	var parsed banStoreFile
	if err := json.Unmarshal(raw, &parsed); err == nil {
		g.bans = parsed.Bans
	}
}

func (g *Guard) saveLocked() {
	payload, err := json.MarshalIndent(banStoreFile{Bans: g.bans}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(g.filePath, payload, 0o644)
}

// IsBanned checks if the given deviceID or playerID matches any active ban.
func (g *Guard) IsBanned(deviceID, playerID string) (bool, BanRecord) {
	dev := strings.TrimSpace(deviceID)
	ply := strings.TrimSpace(playerID)
	if dev == "" && ply == "" {
		return false, BanRecord{}
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	for _, b := range g.bans {
		if dev != "" && b.DeviceID != "" && strings.EqualFold(b.DeviceID, dev) {
			return true, b
		}
		if ply != "" && b.PlayerID != "" && strings.EqualFold(b.PlayerID, ply) {
			return true, b
		}
	}
	return false, BanRecord{}
}

// Ban adds or updates a device/player ban record.
func (g *Guard) Ban(deviceID, playerID, reason, bannedBy string) BanRecord {
	dev := strings.TrimSpace(deviceID)
	ply := strings.TrimSpace(playerID)
	if strings.TrimSpace(reason) == "" {
		reason = "Blocked by administrator"
	}
	if strings.TrimSpace(bannedBy) == "" {
		bannedBy = "Admin"
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	for i, b := range g.bans {
		if (dev != "" && strings.EqualFold(b.DeviceID, dev)) ||
			(ply != "" && strings.EqualFold(b.PlayerID, ply)) {
			g.bans[i].Reason = reason
			g.bans[i].BannedBy = bannedBy
			g.saveLocked()
			return g.bans[i]
		}
	}

	rec := BanRecord{
		ID:        "ban_" + time.Now().UTC().Format("20060102150405"),
		DeviceID:  dev,
		PlayerID:  ply,
		Reason:    reason,
		BannedBy:  bannedBy,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	g.bans = append([]BanRecord{rec}, g.bans...)
	g.saveLocked()
	return rec
}

// Unban removes any ban matching deviceID, playerID, or ban ID.
func (g *Guard) Unban(id, deviceID, playerID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	filtered := make([]BanRecord, 0, len(g.bans))
	removed := false
	for _, b := range g.bans {
		match := (id != "" && b.ID == id) ||
			(deviceID != "" && strings.EqualFold(b.DeviceID, deviceID)) ||
			(playerID != "" && strings.EqualFold(b.PlayerID, playerID))
		if match {
			removed = true
			continue
		}
		filtered = append(filtered, b)
	}
	if removed {
		g.bans = filtered
		g.saveLocked()
	}
	return removed
}

// List returns all active ban records.
func (g *Guard) List() []BanRecord {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]BanRecord, len(g.bans))
	copy(out, g.bans)
	return out
}

func (g *Guard) allowIP(ip string) bool {
	now := time.Now()
	g.rlMu.Lock()
	defer g.rlMu.Unlock()

	e, ok := g.rateMap[ip]
	if !ok || now.After(e.resetAt) {
		g.rateMap[ip] = &rateEntry{count: 1, resetAt: now.Add(g.rateWin)}
		return true
	}
	e.count++
	return e.count <= g.rateLimit
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func (g *Guard) authorizeAdmin(r *http.Request) bool {
	if g.adminAPIKey == "" {
		return true
	}
	provided := strings.TrimSpace(r.Header.Get("X-Admin-Key"))
	if provided == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			provided = strings.TrimSpace(auth[7:])
		}
	}
	if len(provided) != len(g.adminAPIKey) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(g.adminAPIKey)) == 1
}

// Middleware wraps an HTTP handler with security headers, rate limiting,
// device/player ban enforcement, and optional admin key verification.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		ip := clientIP(r)
		if !g.allowIP(ip) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "rate limit exceeded, please retry shortly",
			})
			return
		}

		if strings.HasPrefix(r.URL.Path, "/api/admin/") {
			if !g.authorizeAdmin(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{
					"error": "unauthorized: invalid or missing X-Admin-Key",
				})
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		deviceID := r.Header.Get("X-Device-Id")
		if deviceID == "" {
			deviceID = r.URL.Query().Get("deviceId")
		}
		playerID := r.Header.Get("X-Player-Id")
		if playerID == "" {
			playerID = r.URL.Query().Get("playerId")
			if playerID == "" {
				playerID = r.URL.Query().Get("player_id")
			}
		}

		if banned, rec := g.IsBanned(deviceID, playerID); banned {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error":  "device or player is banned",
				"reason": rec.Reason,
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// HandleGetBans returns all active device and player bans.
func (g *Guard) HandleGetBans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"bans":             g.List(),
		"adminKeyRequired": g.adminAPIKey != "",
	})
}

// HandleCreateBan bans a deviceId and/or playerId.
func (g *Guard) HandleCreateBan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		DeviceID string `json:"deviceId"`
		PlayerID string `json:"playerId"`
		Reason   string `json:"reason"`
		BannedBy string `json:"bannedBy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if strings.TrimSpace(body.DeviceID) == "" && strings.TrimSpace(body.PlayerID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "deviceId or playerId is required"})
		return
	}
	rec := g.Ban(body.DeviceID, body.PlayerID, body.Reason, body.BannedBy)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "ban": rec})
}

// HandleRemoveBan removes a ban by id, deviceId, or playerId.
func (g *Guard) HandleRemoveBan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		ID       string `json:"id"`
		DeviceID string `json:"deviceId"`
		PlayerID string `json:"playerId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	removed := g.Unban(body.ID, body.DeviceID, body.PlayerID)
	writeJSON(w, http.StatusOK, map[string]any{"success": removed})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
