package shop

import "time"

const (
	ReturnDays         = 7
	EMIMinCart         = 3000
	MaxQuantity        = 10
	LowStockLimit      = 10
	dispatchCutoffHour = 14
	handlingDays       = 1
	transitDaysMin     = 2
	transitDaysMax     = 4
)

var storeZone = time.FixedZone("IST", 5*60*60+30*60)

type Product struct {
	ProductID   string  `json:"product_id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Price       int     `json:"price"`
	Description string  `json:"description"`
	Rating      float64 `json:"rating"`
	Stock       int     `json:"stock"`
}

type ProductFilter struct {
	Query    string
	Category string
	Sort     string
	IDs      []string
}

type Category struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type StoreSettings struct {
	Currency              string   `json:"currency"`
	FreeShippingThreshold int      `json:"free_shipping_threshold"`
	ShippingFee           int      `json:"shipping_fee"`
	ReturnDays            int      `json:"return_days"`
	EMIMinCart            int      `json:"emi_min_cart"`
	PaymentMethods        []string `json:"payment_methods"`
	PricesIncludeTax      bool     `json:"prices_include_tax"`
}

func NewStoreSettings(freeShippingThreshold, shippingFee int) StoreSettings {
	return StoreSettings{
		Currency:              "INR",
		FreeShippingThreshold: freeShippingThreshold,
		ShippingFee:           shippingFee,
		ReturnDays:            ReturnDays,
		EMIMinCart:            EMIMinCart,
		PaymentMethods:        []string{"cod", "upi", "card", "emi"},
		PricesIncludeTax:      true,
	}
}

func (s StoreSettings) TrustLine() string {
	return "Pay by cash on delivery, UPI or card. Returns are free within " + pluralize(s.ReturnDays, "day") +
		" and all prices include GST."
}

func (s StoreSettings) Shipping(subtotal int) int {
	if subtotal == 0 || subtotal >= s.FreeShippingThreshold {
		return 0
	}
	return s.ShippingFee
}

type CartLine struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

type LineItem struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Price     int    `json:"price"`
	Stock     int    `json:"stock"`
	Quantity  int    `json:"quantity" db:"-"`
}

type Coupon struct {
	Code        string    `json:"code"`
	Percent     int       `json:"percent"`
	MaxDiscount int       `json:"max_discount"`
	MinCart     int       `json:"min_cart"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type Order struct {
	OrderID       string     `json:"order_id"`
	Items         []LineItem `json:"items"`
	Subtotal      int        `json:"subtotal"`
	Shipping      int        `json:"shipping"`
	Discount      int        `json:"discount"`
	Total         int        `json:"total"`
	PaymentMethod string     `json:"payment_method"`
	CouponCode    string     `json:"coupon_code"`
	CreatedAt     time.Time  `json:"created_at"`
}

type SavedCart struct {
	Token     string     `json:"token"`
	Items     []LineItem `json:"items"`
	CartValue int        `json:"cart_value"`
	ExpiresAt time.Time  `json:"expires_at"`
}

type Shopper struct {
	SiteID          string
	SessionID       string
	AnonymousUserID string
}
