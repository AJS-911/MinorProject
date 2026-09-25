package shop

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
	Currency              string `json:"currency"`
	FreeShippingThreshold int    `json:"free_shipping_threshold"`
	ShippingFee           int    `json:"shipping_fee"`
}
