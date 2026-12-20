package managers

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/asibgatullin/ecb-client/internal/models"
	"github.com/asibgatullin/ecb-client/pkg/logging"
	"github.com/golang-module/carbon/v2"
	"github.com/stretchr/testify/assert"
)

type fakeEcbClient struct {
	mu    sync.Mutex
	calls int

	delay time.Duration
	rates *models.ExchangeRates
	err   error
}

func (c *fakeEcbClient) GetRates(_ context.Context) (*models.ExchangeRates, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()

	if c.delay > 0 {
		time.Sleep(c.delay)
	}

	if c.err != nil {
		return nil, c.err
	}

	return c.rates, nil
}

func (c *fakeEcbClient) callCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.calls
}

type missingRateNotification struct {
	currency string
	date     string
	reason   string
}

type fakeNotifier struct {
	mu            sync.Mutex
	notifications []missingRateNotification
	err           error
}

func (n *fakeNotifier) NotifyMissingExchangeRate(currency, date, reason string) error {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.notifications = append(n.notifications, missingRateNotification{currency, date, reason})

	return n.err
}

func (n *fakeNotifier) sent() []missingRateNotification {
	n.mu.Lock()
	defer n.mu.Unlock()

	return append([]missingRateNotification(nil), n.notifications...)
}

func ratesFixture() *models.ExchangeRates {
	return models.NewExchangeRates(map[string]map[string]float64{
		"2024-05-10": {"USD": 1.0772, "GBP": 0.85955},
	})
}

func newTestExchangeManager(client *fakeEcbClient, notifier *fakeNotifier, ttl time.Duration) *ExchangeManager {
	return NewExchangeManager(logging.GetLogger(), client, notifier, ttl)
}

func TestRatesFetchesOnceWithinTtl(t *testing.T) {
	client := &fakeEcbClient{rates: ratesFixture()}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Hour)

	first := manager.Rates(context.Background())
	second := manager.Rates(context.Background())

	assert.Equal(t, 1, client.callCount())
	assert.Same(t, first, second)
	assert.False(t, first.IsEmpty())
}

func TestRatesRefetchesAfterTtl(t *testing.T) {
	client := &fakeEcbClient{rates: ratesFixture()}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Millisecond)

	manager.Rates(context.Background())
	time.Sleep(5 * time.Millisecond)
	manager.Rates(context.Background())

	assert.Equal(t, 2, client.callCount())
}

func TestRatesReturnsEmptySnapshotWhenEcbUnavailable(t *testing.T) {
	client := &fakeEcbClient{err: errors.New("ecb is unavailable")}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Hour)

	rates := manager.Rates(context.Background())

	assert.NotNil(t, rates)
	assert.True(t, rates.IsEmpty())

	coefficient, err := rates.Coefficient("GBP", carbon.Parse("2024-05-10"))
	assert.Error(t, err)
	assert.Equal(t, models.NoConversionCoefficient, coefficient)
}

func TestRatesKeepsStaleSnapshotWhenRefreshFails(t *testing.T) {
	client := &fakeEcbClient{rates: ratesFixture()}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Millisecond)

	fresh := manager.Rates(context.Background())
	assert.False(t, fresh.IsEmpty())

	client.err = errors.New("ecb is unavailable")
	time.Sleep(5 * time.Millisecond)

	stale := manager.Rates(context.Background())

	assert.Same(t, fresh, stale)

	coefficient, err := stale.Coefficient("GBP", carbon.Parse("2024-05-10"))
	assert.NoError(t, err)
	assert.InDelta(t, 1.0772/0.85955, coefficient, 1e-9)
}

func TestRatesCollapsesConcurrentFetches(t *testing.T) {
	client := &fakeEcbClient{rates: ratesFixture(), delay: 20 * time.Millisecond}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Hour)

	const workers = 30
	results := make([]*models.ExchangeRates, workers)

	wg := &sync.WaitGroup{}
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			results[i] = manager.Rates(context.Background())
		}(i)
	}
	wg.Wait()

	assert.Equal(t, 1, client.callCount())
	for i := 0; i < workers; i++ {
		assert.Same(t, results[0], results[i])
	}
}

func TestRefreshUpdatesSnapshot(t *testing.T) {
	client := &fakeEcbClient{rates: ratesFixture()}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Hour)

	assert.NoError(t, manager.Refresh(context.Background()))
	assert.Equal(t, 1, client.callCount())

	rates := manager.Rates(context.Background())
	assert.Equal(t, 1, client.callCount())
	assert.False(t, rates.IsEmpty())
}

func TestRefreshReturnsError(t *testing.T) {
	client := &fakeEcbClient{err: errors.New("ecb is unavailable")}
	manager := newTestExchangeManager(client, &fakeNotifier{}, time.Hour)

	assert.Error(t, manager.Refresh(context.Background()))
}
