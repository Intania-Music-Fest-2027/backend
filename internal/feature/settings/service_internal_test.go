package settings

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

type counter struct {
	mu  sync.Mutex
	n   int
	row db.SiteSetting
	err error
}

func TestGet_CachesWithinTTL(t *testing.T) {
	svc, clk, loads := newTestService(db.SiteSetting{ID: 1, RoundEngOpen: true})
	for range 2 {
		row, err := svc.Get(context.Background())
		if err != nil || !row.RoundEngOpen {
			t.Fatalf("get: %+v, %v", row, err)
		}
	}
	clk.now = clk.now.Add(TTL - time.Millisecond)
	if _, err := svc.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := loads.count(); n != 1 {
		t.Errorf("%d loads within the TTL, want 1", n)
	}
}

func TestGet_ReloadsAfterTTL(t *testing.T) {
	svc, clk, loads := newTestService(db.SiteSetting{ID: 1})
	if _, err := svc.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	clk.now = clk.now.Add(TTL)
	loads.set(db.SiteSetting{ID: 1, RewardPageOpen: true})
	row, err := svc.Get(context.Background())
	if err != nil || !row.RewardPageOpen {
		t.Fatalf("get after TTL: %+v, %v", row, err)
	}
	if n := loads.count(); n != 2 {
		t.Errorf("%d loads, want 2", n)
	}
}

func TestInvalidate_ForcesReload(t *testing.T) {
	svc, _, loads := newTestService(db.SiteSetting{ID: 1})
	if _, err := svc.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	loads.set(db.SiteSetting{ID: 1, RoundChulaOpen: true})
	svc.Invalidate()
	row, err := svc.Get(context.Background())
	if err != nil || !row.RoundChulaOpen {
		t.Fatalf("get after invalidate: %+v, %v", row, err)
	}
	if n := loads.count(); n != 2 {
		t.Errorf("%d loads, want 2", n)
	}
}

func TestGet_LoadStartedBeforeInvalidateIsNotCached(t *testing.T) {
	svc, _, loads := newTestService(db.SiteSetting{ID: 1})
	inner := svc.load
	svc.load = func(ctx context.Context) (db.SiteSetting, error) {
		row, err := inner(ctx)
		svc.Invalidate()
		return row, err
	}
	if _, err := svc.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc.load = inner
	if _, err := svc.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := loads.count(); n != 2 {
		t.Errorf("%d loads, want 2: a row read before Invalidate was cached", n)
	}
}

func TestGet_ConcurrentWithInvalidate(t *testing.T) {
	svc, _, _ := newTestService(db.SiteSetting{ID: 1, RoundEngOpen: true})
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			if i%5 == 0 {
				svc.Invalidate()
				return
			}
			if row, err := svc.Get(context.Background()); err != nil || !row.RoundEngOpen {
				t.Errorf("get: %+v, %v", row, err)
			}
		})
	}
	wg.Wait()
}

func TestGet_MissingRow(t *testing.T) {
	svc, _, loads := newTestService(db.SiteSetting{})
	loads.fail(pgx.ErrNoRows)
	_, err := svc.Get(context.Background())
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("err %v, want a wrapped pgx.ErrNoRows", err)
	}
	var p *apierr.Problem
	if errors.As(err, &p) {
		t.Errorf("missing row returned client error %v, want a 500", p.Code)
	}
	if _, err := svc.Get(context.Background()); err == nil || loads.count() != 2 {
		t.Errorf("a failed load was cached: err %v, loads %d", err, loads.count())
	}
}

func TestRequire(t *testing.T) {
	svc, _, _ := newTestService(db.SiteSetting{ID: 1, RewardPageOpen: true})
	if err := svc.Require(context.Background(), func(s db.SiteSetting) bool { return s.RewardPageOpen }); err != nil {
		t.Errorf("open: %v, want nil", err)
	}
	err := svc.Require(context.Background(), func(s db.SiteSetting) bool { return s.GroupRankPageOpen })
	var p *apierr.Problem
	if !errors.As(err, &p) || p.Code != apierr.CodeFeatureClosed || p.Status != 403 || p.Detail != ClosedDetail {
		t.Errorf("closed: %v, want 403 FEATURE_CLOSED", err)
	}
}

func TestRequire_LoadError(t *testing.T) {
	svc, _, loads := newTestService(db.SiteSetting{})
	loads.fail(errors.New("db down"))
	if err := svc.Require(context.Background(), func(db.SiteSetting) bool { return true }); err == nil {
		t.Error("load error swallowed")
	}
}

func TestToggles_Empty(t *testing.T) {
	on := true
	if !(Toggles{}).Empty() {
		t.Error("zero Toggles is not empty")
	}
	for name, tg := range map[string]Toggles{
		"roundEngOpen":      {RoundEngOpen: &on},
		"roundChulaOpen":    {RoundChulaOpen: &on},
		"roundExternalOpen": {RoundExternalOpen: &on},
		"groupRankPageOpen": {GroupRankPageOpen: &on},
		"rewardPageOpen":    {RewardPageOpen: &on},
	} {
		if tg.Empty() {
			t.Errorf("%s set but Empty() is true", name)
		}
	}
}

func TestChanges_OnlyChangedFields(t *testing.T) {
	old := db.SiteSetting{RoundEngOpen: true, RewardPageOpen: true}
	cur := db.SiteSetting{RoundEngOpen: false, RewardPageOpen: true, GroupRankPageOpen: true}
	if got := changes(old, cur); len(got) != 2 {
		t.Errorf("changes %v, want round_eng_open and group_rank_page_open", got)
	}
	if got := changes(old, old); len(got) != 0 {
		t.Errorf("changes %v, want none", got)
	}
}

func newTestService(row db.SiteSetting) (*Service, *fakeClock, *counter) {
	clk := &fakeClock{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	c := &counter{row: row}
	return &Service{clock: clk, load: c.load}, clk, c
}

func (c *counter) load(context.Context) (db.SiteSetting, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return c.row, c.err
}

func (c *counter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

func (c *counter) set(row db.SiteSetting) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.row = row
}

func (c *counter) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}
