package models

import (
	"testing"

	"github.com/golang-module/carbon/v2"
	"github.com/stretchr/testify/assert"
)

func testRates() *ExchangeRates {
	return NewExchangeRates(map[string]map[string]float64{
		"2024-05-08": {"USD": 1.0745, "GBP": 0.85820, "PLN": 4.3210},
		"2024-05-09": {"USD": 1.0760, "GBP": 0.85900, "PLN": 4.3160},
		"2024-05-10": {"USD": 1.0772, "GBP": 0.85955, "PLN": 4.3105},
	})
}

func TestCoefficientUsdIsOne(t *testing.T) {
	coefficient, err := testRates().Coefficient(CurrencyUSD, carbon.Parse("2024-05-10"))

	assert.NoError(t, err)
	assert.Equal(t, 1.0, coefficient)
}

func TestCoefficientEurUsesUsdRate(t *testing.T) {
	coefficient, err := testRates().Coefficient(CurrencyEUR, carbon.Parse("2024-05-10"))

	assert.NoError(t, err)
	assert.InDelta(t, 1.0772, coefficient, 1e-9)
}

func TestCoefficientCrossRate(t *testing.T) {
	coefficient, err := testRates().Coefficient("GBP", carbon.Parse("2024-05-10"))

	assert.NoError(t, err)
	assert.InDelta(t, 1.0772/0.85955, coefficient, 1e-9)

	assert.InDelta(t, 125.32, 100*coefficient, 0.01)
}

func TestCoefficientPicksExactDate(t *testing.T) {
	coefficient, err := testRates().Coefficient("PLN", carbon.Parse("2024-05-08"))

	assert.NoError(t, err)
	assert.InDelta(t, 1.0745/4.3210, coefficient, 1e-9)
}

func TestCoefficientFallsBackToPreviousDate(t *testing.T) {
	expected := 1.0772 / 0.85955

	for _, date := range []string{"2024-05-11", "2024-05-12"} {
		coefficient, err := testRates().Coefficient("GBP", carbon.Parse(date))

		assert.NoError(t, err, date)
		assert.InDelta(t, expected, coefficient, 1e-9, date)
	}
}

func TestCoefficientAcceptsDateTime(t *testing.T) {
	coefficient, err := testRates().Coefficient("GBP", carbon.Parse("2024-05-10 23:59:59"))

	assert.NoError(t, err)
	assert.InDelta(t, 1.0772/0.85955, coefficient, 1e-9)
}

func TestCoefficientDateOlderThanHistory(t *testing.T) {
	coefficient, err := testRates().Coefficient("GBP", carbon.Parse("2024-01-15"))

	assert.Error(t, err)
	assert.Equal(t, NoConversionCoefficient, coefficient)
}

func TestCoefficientUnknownCurrency(t *testing.T) {
	coefficient, err := testRates().Coefficient("RUB", carbon.Parse("2024-05-10"))

	assert.Error(t, err)
	assert.Equal(t, NoConversionCoefficient, coefficient)
}

func TestCoefficientEmptyCurrency(t *testing.T) {
	coefficient, err := testRates().Coefficient("", carbon.Parse("2024-05-10"))

	assert.Error(t, err)
	assert.Equal(t, NoConversionCoefficient, coefficient)
}

func TestCoefficientEmptySnapshot(t *testing.T) {
	coefficient, err := EmptyExchangeRates().Coefficient("GBP", carbon.Parse("2024-05-10"))

	assert.Error(t, err)
	assert.Equal(t, NoConversionCoefficient, coefficient)
}

func TestCoefficientNilSnapshot(t *testing.T) {
	var rates *ExchangeRates

	coefficient, err := rates.Coefficient("GBP", carbon.Parse("2024-05-10"))

	assert.Error(t, err)
	assert.Equal(t, NoConversionCoefficient, coefficient)
}

func TestCoefficientWithoutUsdRate(t *testing.T) {
	rates := NewExchangeRates(map[string]map[string]float64{
		"2024-05-10": {"GBP": 0.85955},
	})

	coefficient, err := rates.Coefficient("GBP", carbon.Parse("2024-05-10"))

	assert.Error(t, err)
	assert.Equal(t, NoConversionCoefficient, coefficient)
}

func TestIsEmpty(t *testing.T) {
	var nilRates *ExchangeRates

	assert.True(t, nilRates.IsEmpty())
	assert.True(t, EmptyExchangeRates().IsEmpty())
	assert.False(t, testRates().IsEmpty())
}

const ecbResponse = `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
	<gesmes:subject>Reference rates</gesmes:subject>
	<gesmes:Sender><gesmes:name>European Central Bank</gesmes:name></gesmes:Sender>
	<Cube>
		<Cube time="2024-05-10">
			<Cube currency="USD" rate="1.0772"/>
			<Cube currency="GBP" rate="0.85955"/>
		</Cube>
		<Cube time="2024-05-09">
			<Cube currency="USD" rate="1.0760"/>
			<Cube currency="GBP" rate="0.85900"/>
		</Cube>
	</Cube>
</gesmes:Envelope>`

func TestParseExchangeRates(t *testing.T) {
	rates, err := ParseExchangeRates([]byte(ecbResponse))

	assert.NoError(t, err)
	assert.False(t, rates.IsEmpty())

	coefficient, err := rates.Coefficient("GBP", carbon.Parse("2024-05-10"))
	assert.NoError(t, err)
	assert.InDelta(t, 1.0772/0.85955, coefficient, 1e-9)

	coefficient, err = rates.Coefficient(CurrencyUSD, carbon.Parse("2024-05-12"))
	assert.NoError(t, err)
	assert.Equal(t, 1.0, coefficient)
}

func TestParseExchangeRatesSkipsBrokenRate(t *testing.T) {
	body := `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01">
	<Cube>
		<Cube time="2024-05-10">
			<Cube currency="USD" rate="1.0772"/>
			<Cube currency="GBP" rate="N/A"/>
			<Cube currency="PLN" rate="0"/>
		</Cube>
	</Cube>
</gesmes:Envelope>`

	rates, err := ParseExchangeRates([]byte(body))
	assert.NoError(t, err)

	coefficient, err := rates.Coefficient(CurrencyEUR, carbon.Parse("2024-05-10"))
	assert.NoError(t, err)
	assert.InDelta(t, 1.0772, coefficient, 1e-9)

	for _, currency := range []string{"GBP", "PLN"} {
		coefficient, err = rates.Coefficient(currency, carbon.Parse("2024-05-10"))
		assert.Error(t, err, currency)
		assert.Equal(t, NoConversionCoefficient, coefficient, currency)
	}
}

func TestParseExchangeRatesErrors(t *testing.T) {
	t.Run("invalid xml", func(t *testing.T) {
		_, err := ParseExchangeRates([]byte("<not-xml"))
		assert.Error(t, err)
	})

	t.Run("no rates at all", func(t *testing.T) {
		body := `<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01"><Cube></Cube></gesmes:Envelope>`
		_, err := ParseExchangeRates([]byte(body))
		assert.Error(t, err)
	})
}
