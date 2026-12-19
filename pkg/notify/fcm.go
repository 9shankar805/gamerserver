package notify

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type TokenEntry struct {
	PlayerID  string `json:"playerId"`
	Token     string `json:"token"`
	Platform  string `json:"platform"`
	UpdatedAt string `json:"updatedAt"`
}

type ServiceAccount struct {
	ProjectID   string `json:"project_id"`
	PrivateKey  string `json:"private_key"`
	ClientEmail string `json:"client_email"`
	TokenURI    string `json:"token_uri"`
}

type FCMService struct {
	mu          sync.RWMutex
	dataDir     string
	tokens      map[string]TokenEntry // keyed by playerId
	client      *http.Client
	sa          *ServiceAccount
	accessToken string
	tokenExpiry time.Time
}

func NewFCMService(dataDir string) *FCMService {
	_ = os.MkdirAll(dataDir, 0755)
	s := &FCMService{
		dataDir: dataDir,
		tokens:  make(map[string]TokenEntry),
		client:  &http.Client{Timeout: 10 * time.Second},
	}
	s.loadTokens()
	s.loadServiceAccount()
	return s
}

func (s *FCMService) loadTokens() {
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "fcm_tokens.json")); err == nil {
		_ = json.Unmarshal(raw, &s.tokens)
	}
}

func (s *FCMService) saveTokensLocked() {
	raw, _ := json.MarshalIndent(s.tokens, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "fcm_tokens.json"), raw, 0644)
}

func (s *FCMService) loadServiceAccount() {
	saPath := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON")
	if saPath == "" {
		saPath = filepath.Join(s.dataDir, "firebase-service-account.json")
	}
	raw, err := os.ReadFile(saPath)
	if err != nil {
		return
	}
	var sa ServiceAccount
	if json.Unmarshal(raw, &sa) == nil && sa.ProjectID != "" && sa.PrivateKey != "" && sa.ClientEmail != "" {
		if sa.TokenURI == "" {
			sa.TokenURI = "https://oauth2.googleapis.com/token"
		}
		s.sa = &sa
	}
}

func (s *FCMService) HandleRegisterToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		PlayerID string `json:"playerId"`
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.PlayerID == "" || req.Token == "" {
		http.Error(w, "playerId and token required", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.tokens[req.PlayerID] = TokenEntry{
		PlayerID:  req.PlayerID,
		Token:     req.Token,
		Platform:  req.Platform,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	s.saveTokensLocked()
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *FCMService) getAccessToken() (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sa == nil {
		s.loadServiceAccount()
	}
	if s.sa == nil {
		return "", "", fmt.Errorf("firebase service account not configured")
	}
	if s.accessToken != "" && time.Now().Before(s.tokenExpiry.Add(-1*time.Minute)) {
		return s.accessToken, s.sa.ProjectID, nil
	}

	block, _ := pem.Decode([]byte(s.sa.PrivateKey))
	if block == nil {
		return "", "", fmt.Errorf("invalid private key PEM")
	}
	keyAny, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", "", err
	}
	rsaKey, ok := keyAny.(*rsa.PrivateKey)
	if !ok {
		return "", "", fmt.Errorf("not an RSA private key")
	}

	now := time.Now().Unix()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claimsJSON, _ := json.Marshal(map[string]any{
		"iss":   s.sa.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   s.sa.TokenURI,
		"iat":   now,
		"exp":   now + 3600,
	})
	claims := base64.RawURLEncoding.EncodeToString(claimsJSON)
	unsigned := header + "." + claims
	h := sha256.Sum256([]byte(unsigned))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, rsaKey, crypto.SHA256, h[:])
	if err != nil {
		return "", "", err
	}
	jwt := unsigned + "." + base64.RawURLEncoding.EncodeToString(sigBytes)

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", jwt)
	resp, err := s.client.PostForm(s.sa.TokenURI, form)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	var tokResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokResp); err != nil || tokResp.AccessToken == "" {
		return "", "", fmt.Errorf("oauth token exchange failed (%d)", resp.StatusCode)
	}
	s.accessToken = tokResp.AccessToken
	s.tokenExpiry = time.Now().Add(time.Duration(tokResp.ExpiresIn) * time.Second)
	return s.accessToken, s.sa.ProjectID, nil
}

func (s *FCMService) SendToPlayer(playerID, title, body string) {
	s.mu.RLock()
	entry, ok := s.tokens[playerID]
	s.mu.RUnlock()
	if !ok || entry.Token == "" {
		return
	}
	go s.sendRaw(entry.Token, title, body)
}

func (s *FCMService) BroadcastAll(title, body string) {
	s.mu.RLock()
	list := make([]string, 0, len(s.tokens))
	for _, entry := range s.tokens {
		if entry.Token != "" {
			list = append(list, entry.Token)
		}
	}
	s.mu.RUnlock()
	for _, tok := range list {
		go s.sendRaw(tok, title, body)
	}
}

func (s *FCMService) sendRaw(deviceToken, title, body string) {
	accessToken, projectID, err := s.getAccessToken()
	if err != nil {
		return
	}
	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", projectID)
	payload := map[string]any{
		"message": map[string]any{
			"token": deviceToken,
			"notification": map[string]string{
				"title": title,
				"body":  body,
			},
			"android": map[string]any{
				"priority": "high",
				"notification": map[string]any{
					"channel_id": "tnt_alerts",
					"sound":      "tnt_notify",
				},
			},
			"apns": map[string]any{
				"payload": map[string]any{
					"aps": map[string]any{
						"sound": "default",
					},
				},
			},
			"data": map[string]string{
				"title": title,
				"body":  body,
			},
		},
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := s.client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		_ = strings.TrimSpace(deviceToken)
	}
}
