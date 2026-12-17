package topup

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func newRandHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// 1. Sandbox Provider (default for local dev/testing)
// ---------------------------------------------------------------------------

type SandboxProvider struct{}

func (s *SandboxProvider) Name() string       { return "sandbox" }
func (s *SandboxProvider) IsConfigured() bool { return true }
func (s *SandboxProvider) Fulfill(_ context.Context, in DispatchInput) ProviderResult {
	return ProviderResult{
		Provider:     "sandbox",
		ProviderTxID: "sbx_" + newRandHex(6),
		Status:       "DELIVERED",
		Message:      fmt.Sprintf("[Sandbox] Delivered %s for %s", in.Package.Name, in.Game.Name),
	}
}

// ---------------------------------------------------------------------------
// 2. MooGold Provider (direct game UID top-ups)
// ---------------------------------------------------------------------------

type MooGoldProvider struct {
	client *http.Client
}

func (m *MooGoldProvider) Name() string { return "moogold" }
func (m *MooGoldProvider) IsConfigured() bool {
	return os.Getenv("MOOGOLD_PARTNER_ID") != "" && os.Getenv("MOOGOLD_SECRET_KEY") != ""
}

func (m *MooGoldProvider) Fulfill(ctx context.Context, in DispatchInput) ProviderResult {
	partnerID := os.Getenv("MOOGOLD_PARTNER_ID")
	secretKey := os.Getenv("MOOGOLD_SECRET_KEY")
	baseURL := os.Getenv("MOOGOLD_BASE_URL")
	if baseURL == "" {
		baseURL = "https://moogold.com/wp-json/v1/api"
	}

	sku := in.Package.ProviderSKU
	if sku == "" {
		sku = in.Package.ID
	}

	path := "order/create_order"
	payload := map[string]any{
		"path": path,
		"data": map[string]string{
			"category":   "1",
			"product-id": sku,
			"quantity":   "1",
			"User ID":    in.PlayerDetails["player_id"],
			"Server ID":  in.PlayerDetails["server_id"],
		},
		"partnerOrderId": in.OrderID,
	}
	rawBody, _ := json.Marshal(payload)
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write(rawBody)
	mac.Write([]byte(ts + path))
	sig := hex.EncodeToString(mac.Sum(nil))
	basic := base64.StdEncoding.EncodeToString([]byte(partnerID + ":" + secretKey))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/"+path, bytes.NewReader(rawBody))
	if err != nil {
		return ProviderResult{Provider: "moogold", Status: "FAILED", Message: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("timestamp", ts)
	req.Header.Set("auth", sig)

	resp, err := m.client.Do(req)
	if err != nil {
		return ProviderResult{Provider: "moogold", Status: "FAILED", Message: err.Error()}
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	var data map[string]any
	_ = json.Unmarshal(bodyBytes, &data)

	if resp.StatusCode >= 400 || data["err_code"] != nil {
		msg, _ := data["err_message"].(string)
		if msg == "" {
			msg = fmt.Sprintf("MooGold HTTP %d", resp.StatusCode)
		}
		return ProviderResult{Provider: "moogold", Status: "FAILED", Message: msg}
	}

	txID := fmt.Sprintf("%v", data["order_id"])
	if txID == "" || txID == "<nil>" {
		txID = in.OrderID
	}
	status := "PROCESSING"
	if strings.EqualFold(fmt.Sprintf("%v", data["status"]), "completed") {
		status = "DELIVERED"
	}
	return ProviderResult{
		Provider:     "moogold",
		ProviderTxID: txID,
		Status:       status,
		Message:      fmt.Sprintf("MooGold order accepted for %s", in.Game.Name),
	}
}

// ---------------------------------------------------------------------------
// 3. Reloadly Provider (gift cards & vouchers, sandbox supported)
// ---------------------------------------------------------------------------

type ReloadlyProvider struct {
	client   *http.Client
	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

func (r *ReloadlyProvider) Name() string { return "reloadly" }
func (r *ReloadlyProvider) IsConfigured() bool {
	return os.Getenv("RELOADLY_CLIENT_ID") != "" && os.Getenv("RELOADLY_CLIENT_SECRET") != ""
}

func (r *ReloadlyProvider) audience() string {
	if os.Getenv("RELOADLY_SANDBOX") == "false" {
		return "https://giftcards.reloadly.com"
	}
	return "https://giftcards-sandbox.reloadly.com"
}

func (r *ReloadlyProvider) getToken(ctx context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.token != "" && time.Now().Before(r.tokenExp.Add(-30*time.Second)) {
		return r.token, nil
	}
	body, _ := json.Marshal(map[string]string{
		"client_id":     os.Getenv("RELOADLY_CLIENT_ID"),
		"client_secret": os.Getenv("RELOADLY_CLIENT_SECRET"),
		"grant_type":    "client_credentials",
		"audience":      r.audience(),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://auth.reloadly.com/oauth/token", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var data struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Message     string `json:"message"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&data)
	if resp.StatusCode >= 400 || data.AccessToken == "" {
		if data.Message != "" {
			return "", fmt.Errorf("reloadly auth: %s", data.Message)
		}
		return "", fmt.Errorf("reloadly auth HTTP %d", resp.StatusCode)
	}
	r.token = data.AccessToken
	r.tokenExp = time.Now().Add(time.Duration(data.ExpiresIn) * time.Second)
	return r.token, nil
}

func (r *ReloadlyProvider) Fulfill(ctx context.Context, in DispatchInput) ProviderResult {
	tok, err := r.getToken(ctx)
	if err != nil {
		return ProviderResult{Provider: "reloadly", Status: "FAILED", Message: err.Error()}
	}
	productID, _ := strconv.Atoi(in.Package.ProviderSKU)
	if productID == 0 {
		return ProviderResult{Provider: "reloadly", Status: "FAILED", Message: "missing Reloadly productId (provider_sku)"}
	}
	body, _ := json.Marshal(map[string]any{
		"productId":        productID,
		"quantity":         1,
		"unitPrice":        in.Package.Price,
		"customIdentifier": in.OrderID,
		"senderName":       "TNT TopUp",
		"recipientEmail":   in.PlayerDetails["email"],
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.audience()+"/orders", bytes.NewReader(body))
	if err != nil {
		return ProviderResult{Provider: "reloadly", Status: "FAILED", Message: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/com.reloadly.giftcards-v1+json")
	req.Header.Set("Authorization", "Bearer "+tok)

	resp, err := r.client.Do(req)
	if err != nil {
		return ProviderResult{Provider: "reloadly", Status: "FAILED", Message: err.Error()}
	}
	defer resp.Body.Close()

	var data map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&data)
	if resp.StatusCode >= 400 {
		msg, _ := data["message"].(string)
		if msg == "" {
			msg = fmt.Sprintf("Reloadly HTTP %d", resp.StatusCode)
		}
		return ProviderResult{Provider: "reloadly", Status: "FAILED", Message: msg}
	}

	txID := fmt.Sprintf("%v", data["transactionId"])
	if txID == "" || txID == "<nil>" {
		txID = in.OrderID
	}
	status := "PROCESSING"
	if strings.EqualFold(fmt.Sprintf("%v", data["status"]), "SUCCESSFUL") {
		status = "DELIVERED"
	}
	return ProviderResult{
		Provider:     "reloadly",
		ProviderTxID: txID,
		Status:       status,
		Message:      "Reloadly order submitted",
	}
}

// ---------------------------------------------------------------------------
// 4. Smile One Provider (MLBB / Free Fire direct top-ups)
// ---------------------------------------------------------------------------

type SmileOneProvider struct {
	client *http.Client
}

func (s *SmileOneProvider) Name() string { return "smileone" }
func (s *SmileOneProvider) IsConfigured() bool {
	return os.Getenv("SMILEONE_UID") != "" && os.Getenv("SMILEONE_EMAIL") != "" && os.Getenv("SMILEONE_KEY") != ""
}

func (s *SmileOneProvider) Fulfill(ctx context.Context, in DispatchInput) ProviderResult {
	baseURL := os.Getenv("SMILEONE_BASE_URL")
	if baseURL == "" {
		baseURL = "https://www.smile.one/smilecoin/api/createorder"
	}
	sku := in.Package.ProviderSKU
	if sku == "" {
		sku = in.Package.ID
	}

	params := map[string]string{
		"uid":       os.Getenv("SMILEONE_UID"),
		"email":     os.Getenv("SMILEONE_EMAIL"),
		"userid":    in.PlayerDetails["player_id"],
		"zoneid":    in.PlayerDetails["server_id"],
		"product":   in.Game.Slug,
		"productid": sku,
		"time":      strconv.FormatInt(time.Now().Unix(), 10),
	}

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	rawSign := strings.Join(parts, "&") + "&" + os.Getenv("SMILEONE_KEY")
	h1 := md5.Sum([]byte(rawSign))
	h2 := md5.Sum([]byte(hex.EncodeToString(h1[:])))
	params["sign"] = hex.EncodeToString(h2[:])

	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, strings.NewReader(form.Encode()))
	if err != nil {
		return ProviderResult{Provider: "smileone", Status: "FAILED", Message: err.Error()}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.client.Do(req)
	if err != nil {
		return ProviderResult{Provider: "smileone", Status: "FAILED", Message: err.Error()}
	}
	defer resp.Body.Close()

	var data map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&data)
	statusCode, _ := data["status"].(float64)
	if resp.StatusCode >= 400 || int(statusCode) != 200 {
		msg, _ := data["message"].(string)
		if msg == "" {
			msg = fmt.Sprintf("Smile One HTTP %d", resp.StatusCode)
		}
		return ProviderResult{Provider: "smileone", Status: "FAILED", Message: msg}
	}

	txID := fmt.Sprintf("%v", data["order_id"])
	if txID == "" || txID == "<nil>" {
		txID = in.OrderID
	}
	return ProviderResult{
		Provider:     "smileone",
		ProviderTxID: txID,
		Status:       "DELIVERED",
		Message:      fmt.Sprintf("Smile One delivered %s", in.Package.Name),
	}
}

// ---------------------------------------------------------------------------
// Provider Router
// ---------------------------------------------------------------------------

type ProviderRouter struct {
	adapters map[string]ProviderAdapter
	sandbox  ProviderAdapter
}

func NewProviderRouter() *ProviderRouter {
	client := &http.Client{Timeout: 15 * time.Second}
	sbx := &SandboxProvider{}
	return &ProviderRouter{
		sandbox: sbx,
		adapters: map[string]ProviderAdapter{
			"sandbox":  sbx,
			"moogold":  &MooGoldProvider{client: client},
			"reloadly": &ReloadlyProvider{client: client},
			"smileone": &SmileOneProvider{client: client},
		},
	}
}

func (pr *ProviderRouter) Dispatch(ctx context.Context, in DispatchInput) ProviderResult {
	name := strings.ToLower(in.Package.Provider)
	if name == "" {
		name = strings.ToLower(os.Getenv("DEFAULT_TOPUP_PROVIDER"))
	}
	if name == "" {
		name = "sandbox"
	}

	adapter, ok := pr.adapters[name]
	if !ok {
		adapter = pr.sandbox
	}

	if !adapter.IsConfigured() {
		if os.Getenv("STRICT_PROVIDERS") == "true" {
			return ProviderResult{
				Provider: adapter.Name(),
				Status:   "FAILED",
				Message:  fmt.Sprintf("Provider %q is not configured", adapter.Name()),
			}
		}
		return pr.sandbox.Fulfill(ctx, in)
	}

	return adapter.Fulfill(ctx, in)
}

func (pr *ProviderRouter) Status() map[string]map[string]any {
	out := make(map[string]map[string]any)
	for k, v := range pr.adapters {
		entry := map[string]any{"configured": v.IsConfigured()}
		if k == "reloadly" {
			entry["sandboxMode"] = os.Getenv("RELOADLY_SANDBOX") != "false"
		}
		out[k] = entry
	}
	return out
}
