package clients

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/asibgatullin/ecb-client/internal/models"
	"github.com/asibgatullin/ecb-client/pkg/logging"
)

const (
	EcbHistoricalRatesUrl = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-hist-90d.xml"

	ecbRequestTimeout = 30 * time.Second
)

type EcbClientInterface interface {
	GetRates(ctx context.Context) (*models.ExchangeRates, error)
}

type EcbClient struct {
	httpClient *http.Client
	logger     *logging.Logger
	url        string
}

func NewEcbClient(logger *logging.Logger) *EcbClient {
	return &EcbClient{
		httpClient: &http.Client{Timeout: ecbRequestTimeout},
		logger:     logger,
		url:        EcbHistoricalRatesUrl,
	}
}

func (c *EcbClient) GetRates(ctx context.Context) (*models.ExchangeRates, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, fmt.Errorf("build ecb exchange rates request: %w", err)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("get ecb exchange rates: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get ecb exchange rates: unexpected response status %d", response.StatusCode)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read ecb exchange rates response: %w", err)
	}

	return models.ParseExchangeRates(body)
}
