package models

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"

	"github.com/golang-module/carbon/v2"
)

const (
	CurrencyUSD = "USD"
	CurrencyEUR = "EUR"

	NoConversionCoefficient = 1.0
)

type RootExchangeRate struct {
	XMLName xml.Name       `xml:"Envelope"`
	Cube    []ExchangeDate `xml:"Cube>Cube"`
}

type ExchangeDate struct {
	XMLName           xml.Name           `xml:"Cube"`
	Time              string             `xml:"time,attr"`
	ExchangeRateItems []ExchangeRateItem `xml:"Cube"`
}

type ExchangeRateItem struct {
	XMLName  xml.Name `xml:"Cube"`
	Currency string   `xml:"currency,attr"`
	Rate     string   `xml:"rate,attr"`
}

type ExchangeRates struct {
	byDate map[string]map[string]float64
	dates  []string
}

func NewExchangeRates(byDate map[string]map[string]float64) *ExchangeRates {
	dates := make([]string, 0, len(byDate))
	for date := range byDate {
		dates = append(dates, date)
	}
	sort.Strings(dates)

	return &ExchangeRates{byDate: byDate, dates: dates}
}

func EmptyExchangeRates() *ExchangeRates {
	return NewExchangeRates(nil)
}

func ParseExchangeRates(body []byte) (*ExchangeRates, error) {
	document := RootExchangeRate{}
	if err := xml.Unmarshal(body, &document); err != nil {
		return nil, fmt.Errorf("parse ecb exchange rates xml: %w", err)
	}

	byDate := make(map[string]map[string]float64, len(document.Cube))
	for _, day := range document.Cube {
		if day.Time == "" {
			continue
		}

		rates := make(map[string]float64, len(day.ExchangeRateItems))
		for _, item := range day.ExchangeRateItems {
			rate, err := strconv.ParseFloat(item.Rate, 64)
			if err != nil || rate <= 0 {
				continue
			}
			rates[item.Currency] = rate
		}

		if len(rates) > 0 {
			byDate[day.Time] = rates
		}
	}

	if len(byDate) == 0 {
		return nil, fmt.Errorf("ecb response contains no exchange rates")
	}

	return NewExchangeRates(byDate), nil
}

func (r *ExchangeRates) IsEmpty() bool {
	return r == nil || len(r.dates) == 0
}

func (r *ExchangeRates) Coefficient(currency string, date carbon.Carbon) (float64, error) {
	rates, rateDate, ok := r.ratesFor(date)
	if !ok {
		return NoConversionCoefficient, fmt.Errorf("no exchange rates for %s or earlier", date.ToDateString())
	}

	usdRate, ok := rates[CurrencyUSD]
	if !ok || usdRate <= 0 {
		return NoConversionCoefficient, fmt.Errorf("no %s rate for %s", CurrencyUSD, rateDate)
	}

	if currency == CurrencyEUR {
		return usdRate, nil
	}

	currencyRate, ok := rates[currency]
	if !ok || currencyRate <= 0 {
		return NoConversionCoefficient, fmt.Errorf("no %q rate for %s", currency, rateDate)
	}

	return usdRate / currencyRate, nil
}

func (r *ExchangeRates) ratesFor(date carbon.Carbon) (map[string]float64, string, bool) {
	if r.IsEmpty() {
		return nil, "", false
	}

	target := date.ToDateString()

	i := sort.SearchStrings(r.dates, target)
	if i < len(r.dates) && r.dates[i] == target {
		return r.byDate[target], target, true
	}

	if i == 0 {
		return nil, "", false
	}

	previous := r.dates[i-1]

	return r.byDate[previous], previous, true
}
