package topup

import "context"

type PlayerFieldRequirement struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Regex string `json:"regex"`
	Hint  string `json:"hint"`
}

type TopUpPackage struct {
	ID           string  `json:"id"`
	GameID       string  `json:"game_id"`
	Name         string  `json:"name"`
	ItemQuantity string  `json:"item_quantity"`
	Price        float64 `json:"price"`
	Badge        string  `json:"badge,omitempty"`
	SortOrder    int     `json:"sort_order"`
	Active       bool    `json:"active"`
	Provider     string  `json:"provider"`
	ProviderSKU  string  `json:"provider_sku,omitempty"`
}

type Game struct {
	ID                   string                   `json:"id"`
	Name                 string                   `json:"name"`
	Slug                 string                   `json:"slug"`
	Category             string                   `json:"category"`
	Icon                 string                   `json:"icon"`
	Banner               string                   `json:"banner"`
	Active               bool                     `json:"active"`
	DeliveryMethod       string                   `json:"delivery_method"`
	RequiredPlayerFields []PlayerFieldRequirement `json:"required_player_fields"`
	Packages             []TopUpPackage           `json:"packages"`
}

type TopUpOrder struct {
	ID             string            `json:"id"`
	UserID         string            `json:"user_id"`
	GameID         string            `json:"game_id"`
	PackageID      string            `json:"package_id"`
	PlayerDetails  map[string]string `json:"player_details"`
	Amount           float64           `json:"amount"`
	OriginalAmount   float64           `json:"original_amount,omitempty"`
	PointsRedeemed   int               `json:"points_redeemed,omitempty"`
	DiscountAmount   float64           `json:"discount_amount,omitempty"`
	PaymentMethod    string            `json:"payment_method"`
	PaymentReference string            `json:"payment_reference,omitempty"`
	Status           string            `json:"status"`
	Provider       string            `json:"provider,omitempty"`
	ProviderTxID   string            `json:"provider_tx_id,omitempty"`
	DeliveryError  string            `json:"delivery_error,omitempty"`
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	CreatedAt      string            `json:"created_at"`
	UpdatedAt      string            `json:"updated_at"`
}

type CreateOrderRequest struct {
	GameID         string            `json:"gameId"`
	GameIDSnake    string            `json:"game_id"`
	PackageID      string            `json:"packageId"`
	PackageIDSnake string            `json:"package_id"`
	PlayerDetails  map[string]string `json:"playerDetails"`
	PlayerDetSnake map[string]string `json:"player_details"`
	PaymentMethod    string            `json:"paymentMethod"`
	PayMethodSnake   string            `json:"payment_method"`
	PaymentReference string            `json:"paymentReference"`
	PaymentRefSnake  string            `json:"payment_reference"`
	IdempotencyKey   string            `json:"idempotencyKey"`
	IdempKeySnake    string            `json:"idempotency_key"`
	UsePoints        bool              `json:"usePoints"`
	UsePointsSnake   bool              `json:"use_points"`
}

func (r *CreateOrderRequest) Normalize() {
	if r.GameID == "" {
		r.GameID = r.GameIDSnake
	}
	if r.PackageID == "" {
		r.PackageID = r.PackageIDSnake
	}
	if r.PlayerDetails == nil {
		r.PlayerDetails = r.PlayerDetSnake
	}
	if r.PaymentMethod == "" {
		r.PaymentMethod = r.PayMethodSnake
	}
	if r.PaymentReference == "" {
		r.PaymentReference = r.PaymentRefSnake
	}
	if r.IdempotencyKey == "" {
		r.IdempotencyKey = r.IdempKeySnake
	}
	if !r.UsePoints {
		r.UsePoints = r.UsePointsSnake
	}
}

type DispatchInput struct {
	OrderID       string
	Game          Game
	Package       TopUpPackage
	PlayerDetails map[string]string
}

type ProviderResult struct {
	Provider     string `json:"provider"`
	ProviderTxID string `json:"providerTxId,omitempty"`
	Status       string `json:"status"`
	Message      string `json:"message"`
}

type ProviderAdapter interface {
	Name() string
	IsConfigured() bool
	Fulfill(ctx context.Context, in DispatchInput) ProviderResult
}
