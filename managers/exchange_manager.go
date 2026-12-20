package managers

import (
	"context"
	"sync"
	"time"

	"github.com/asibgatullin/ecb-client/internal/clients"
	"github.com/asibgatullin/ecb-client/internal/models"
	"github.com/asibgatullin/ecb-client/pkg/logging"
	"github.com/golang-module/carbon/v2"
	"golang.org/x/sync/singleflight"
)

const (
	ExchangeRatesTtl = time.Hour

	missingRateReportInterval = time.Hour

	refreshRatesKey = "exchange-rates"
)

type ExchangeRateNotifier interface {
	NotifyMissingExchangeRate(currency, date, reason string) error
}

type ExchangeManager struct {
	logger              *logging.Logger
	client              clients.EcbClientInterface
	notificationManager ExchangeRateNotifier
	ttl                 time.Duration

	group singleflight.Group

	mu        sync.RWMutex
	rates     *models.ExchangeRates
	fetchedAt time.Time

	reportedMu sync.Mutex
	reported   map[string]time.Time
}

func NewExchangeManager(
	logger *logging.Logger,
	client clients.EcbClientInterface,
	notificationManager ExchangeRateNotifier,
	ttl time.Duration,
) *ExchangeManager {
	if ttl <= 0 {
		ttl = ExchangeRatesTtl
	}

	return &ExchangeManager{
		logger:              logger,
		client:              client,
		notificationManager: notificationManager,
		ttl:                 ttl,
		reported:            make(map[string]time.Time),
	}
}

func (ex *ExchangeManager) Rates(ctx context.Context) *models.ExchangeRates {
	if rates, fresh := ex.cached(); fresh {
		return rates
	}

	result, err, _ := ex.group.Do(refreshRatesKey, func() (interface{}, error) {
		if rates, fresh := ex.cached(); fresh {
			return rates, nil
		}

		return ex.fetch(ctx)
	})
	if err != nil {
		ex.logger.Errorf("could not get exchange rates: %s", err)

		rates, _ := ex.cached()
		if rates == nil {
			return models.EmptyExchangeRates()
		}

		return rates
	}

	return result.(*models.ExchangeRates)
}

func (ex *ExchangeManager) Refresh(ctx context.Context) error {
	_, err, _ := ex.group.Do(refreshRatesKey, func() (interface{}, error) {
		return ex.fetch(ctx)
	})

	return err
}

func (ex *ExchangeManager) RunRefreshLoop(ctx context.Context) {
	if err := ex.Refresh(ctx); err != nil {
		ex.logger.Errorf("initial exchange rates refresh failed: %s", err)
	}

	ticker := time.NewTicker(ex.ttl)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := ex.Refresh(ctx); err != nil {
				ex.logger.Errorf("exchange rates refresh failed: %s", err)
			}
		}
	}
}

func (ex *ExchangeManager) ReportMissingRate(currency string, date carbon.Carbon, cause error) {
	if cause == nil {
		return
	}

	if !ex.shouldReport(currency, date) {
		return
	}

	ex.logger.Errorf(
		"exchange rate not found, cost stored without conversion (currency %q, date %s): %s",
		currency, date.ToDateString(), cause,
	)

	if ex.notificationManager == nil {
		return
	}

	if err := ex.notificationManager.NotifyMissingExchangeRate(currency, date.ToDateString(), cause.Error()); err != nil {
		ex.logger.Errorf("could not send missing exchange rate notification: %s", err)
	}
}

func (ex *ExchangeManager) fetch(ctx context.Context) (*models.ExchangeRates, error) {
	rates, err := ex.client.GetRates(ctx)
	if err != nil {
		return nil, err
	}

	ex.mu.Lock()
	ex.rates = rates
	ex.fetchedAt = time.Now()
	ex.mu.Unlock()

	return rates, nil
}

func (ex *ExchangeManager) cached() (*models.ExchangeRates, bool) {
	ex.mu.RLock()
	defer ex.mu.RUnlock()

	if ex.rates == nil {
		return nil, false
	}

	return ex.rates, time.Since(ex.fetchedAt) < ex.ttl
}

func (ex *ExchangeManager) shouldReport(currency string, date carbon.Carbon) bool {
	key := currency + "|" + date.ToDateString()

	ex.reportedMu.Lock()
	defer ex.reportedMu.Unlock()

	if last, seen := ex.reported[key]; seen && time.Since(last) < missingRateReportInterval {
		return false
	}

	ex.reported[key] = time.Now()

	return true
}
