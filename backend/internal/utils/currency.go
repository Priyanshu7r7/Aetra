package utils

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

type CurrencyService struct {
	mu          sync.RWMutex
	rates       map[string]float64 // Rates anchored to 1 USD
	lastUpdated time.Time
	client      *http.Client
}

var (
	globalCurrencyService *CurrencyService
	currencyOnce          sync.Once
)

type openERResponse struct {
	Result   string             `json:"result"`
	BaseCode string             `json:"base_code"`
	Rates    map[string]float64 `json:"rates"`
}

// Fallback rates against 1 USD for major trading economies (ensures 100% offline uptime)
var defaultFallbackRates = map[string]float64{
	"USD": 1.0000,
	"INR": 84.5000,
	"EUR": 0.9200,
	"GBP": 0.7900,
	"AED": 3.6725,
	"SAR": 3.7500,
	"KWD": 0.3080,
	"QAR": 3.6400,
	"OMR": 0.3850,
	"BHD": 0.3760,
	"CAD": 1.3900,
	"AUD": 1.5400,
	"JPY": 154.5000,
	"CNY": 7.2400,
	"SGD": 1.3400,
	"CHF": 0.8850,
	"HKD": 7.7800,
	"BRL": 5.7500,
	"ZAR": 18.1000,
	"EGP": 49.3000,
	"RUB": 99.5000,
	"TRY": 34.5000,
	"MXN": 20.3000,
	"IDR": 15850.00,
	"THB": 34.8000,
	"MYR": 4.4500,
	"KRW": 1395.000,
	"VND": 25400.00,
	"NGN": 1680.000,
	"KES": 129.5000,
	"BDT": 119.5000,
	"PKR": 278.5000,
}

func NewCurrencyService() *CurrencyService {
	initialRates := make(map[string]float64)
	for k, v := range defaultFallbackRates {
		initialRates[k] = v
	}

	cs := &CurrencyService{
		rates:       initialRates,
		lastUpdated: time.Now(),
		client:      &http.Client{Timeout: 10 * time.Second},
	}

	// Trigger asynchronous initial sync from Open Exchange API
	go cs.syncRates()

	// Launch background cron routine syncing every 12 hours
	go func() {
		ticker := time.NewTicker(12 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			cs.syncRates()
		}
	}()

	return cs
}

func GetGlobalCurrencyService() *CurrencyService {
	currencyOnce.Do(func() {
		globalCurrencyService = NewCurrencyService()
	})
	return globalCurrencyService
}

func (s *CurrencyService) syncRates() {
	resp, err := s.client.Get("https://open.er-api.com/v6/latest/USD")
	if err != nil {
		log.Printf("[CurrencyService] Warning: live rate fetch failed, preserving cached/fallback rates: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("[CurrencyService] Warning: open.er-api.com returned non-200 status: %d", resp.StatusCode)
		return
	}

	var data openERResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		log.Printf("[CurrencyService] Error decoding FX payload: %v", err)
		return
	}

	if data.Result == "success" && len(data.Rates) > 0 {
		s.mu.Lock()
		for k, v := range data.Rates {
			s.rates[strings.ToUpper(k)] = v
		}
		s.lastUpdated = time.Now()
		s.mu.Unlock()
		log.Printf("[CurrencyService] Successfully synchronized %d live world currency rates against USD at %s", len(data.Rates), s.lastUpdated.Format(time.RFC3339))
	}
}

// GetRate computes the cross-exchange rate from fromCur to toCur in O(1) time complexity.
// Formula: Rate(From -> To) = Rate(USD -> To) / Rate(USD -> From)
func (s *CurrencyService) GetRate(fromCur, toCur string) float64 {
	from := strings.ToUpper(strings.TrimSpace(fromCur))
	to := strings.ToUpper(strings.TrimSpace(toCur))

	if from == "" {
		from = "USD"
	}
	if to == "" {
		to = "USD"
	}
	if from == to {
		return 1.0000
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	rateFrom, okFrom := s.rates[from]
	if !okFrom || rateFrom <= 0 {
		if fb, exists := defaultFallbackRates[from]; exists {
			rateFrom = fb
		} else {
			rateFrom = 1.0
		}
	}

	rateTo, okTo := s.rates[to]
	if !okTo || rateTo <= 0 {
		if fb, exists := defaultFallbackRates[to]; exists {
			rateTo = fb
		} else {
			rateTo = 1.0
		}
	}

	return rateTo / rateFrom
}

// Convert evaluates foreign currency amount into target currency and produces audit metadata.
func (s *CurrencyService) Convert(fromCur, toCur string, amount float64) (float64, float64, string) {
	rate := s.GetRate(fromCur, toCur)
	converted := amount * rate
	from := strings.ToUpper(strings.TrimSpace(fromCur))
	to := strings.ToUpper(strings.TrimSpace(toCur))

	label := fmt.Sprintf("1 %s = %.4f %s", from, rate, to)
	return converted, rate, label
}

