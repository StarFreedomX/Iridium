package store

import (
	"context"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// quotaReadingsSchema: a row each time a window's reading differs from the one before it. account
// is the login the agent reports, login the mark of the one it was logged in to here (AccountMark);
// either may be "". percent is as read: one that went back down is a row too.
const quotaReadingsSchema = `CREATE TABLE quota_readings (
		at INTEGER NOT NULL,
		agent TEXT NOT NULL,
		provider TEXT NOT NULL,
		account TEXT NOT NULL,
		login TEXT NOT NULL,
		plan TEXT NOT NULL,
		span TEXT NOT NULL,
		model TEXT NOT NULL,
		percent REAL NOT NULL,
		resets_at INTEGER NOT NULL
	);
	CREATE INDEX quota_readings_window ON quota_readings(agent, provider, account, login, span, model, at);`

// quotaReadingsKeep is how long they are kept (AutoMaintain).
const quotaReadingsKeep = 90 * 24 * time.Hour

// sameReset: reset times this close are one reset's, told a little apart from read to read.
const sameReset = 10 * time.Minute

// AddQuotaReadings records the windows of q, an account's quota just read under login, that differ
// from their last reading. Not one kept from an earlier read, of an unknown time, or whose reset
// has passed (its percent is then not as read). An unused window's reset time moves with the clock:
// at 0% it is not compared.
func (s *Store) AddQuotaReadings(q api.AgentQuota, login string) error {
	plan := q.PlanType
	if plan == "" {
		plan = q.Plan
	}
	for _, w := range q.Windows {
		if w.Cached || w.At == 0 || w.ResetsAt != 0 && w.ResetsAt <= q.At {
			continue
		}
		if _, err := s.db.Exec(`INSERT INTO quota_readings (at, agent, provider, account, login, plan, span, model, percent, resets_at)
			SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10 WHERE NOT EXISTS (
				SELECT 1 FROM (SELECT at, plan, percent, resets_at FROM quota_readings
					WHERE agent = ?2 AND provider = ?3 AND account = ?4 AND login = ?5 AND span = ?7 AND model = ?8 ORDER BY at DESC LIMIT 1)
				WHERE at >= ?1 OR plan = ?6 AND percent = ?9 AND (percent = 0 OR abs(resets_at - ?10) <= ?11))`,
			w.At, string(q.Agent), q.Provider, q.Account, login, plan, w.Group, w.Model, w.Percent, w.ResetsAt, sameReset.Milliseconds()); err != nil {
			return err
		}
	}
	return nil
}

// QuotaUsage holds the tokens and cost consumed on this executor in one minute bucket by one source and model.
type QuotaUsage struct {
	At                                      int64
	Terminal, Via, Agent, Model             string
	Input, Output, CacheRead, CacheWrite    int64
	Tokens                                  int64
	CostUSD                                 float64
}

// QuotaUsageBetween groups one bounded read into 1-minute buckets aligned to start so exact
// ResetsAt - span window boundaries never bleed pre-reset usage from earlier in the same hour.
func (s *Store) QuotaUsageBetween(ctx context.Context, start, end int64) ([]QuotaUsage, error) {
	step := time.Minute.Milliseconds()
	rows, err := s.db.QueryContext(ctx, `SELECT (at - ?) / ? AS bucket, terminal, via, agent, model,
		SUM(input), SUM(output), SUM(cache_read), SUM(cache_write), SUM(IFNULL(cost_usd, 0)) FROM usage
		WHERE at >= ? AND at <= ? AND IFNULL(machine, '') = ''
		GROUP BY bucket, terminal, via, agent, model`, start, step, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QuotaUsage
	for rows.Next() {
		var bucket int64
		var r QuotaUsage
		if err := rows.Scan(&bucket, &r.Terminal, &r.Via, &r.Agent, &r.Model, &r.Input, &r.Output, &r.CacheRead, &r.CacheWrite, &r.CostUSD); err != nil {
			return nil, err
		}
		r.Tokens = r.Input + r.Output + r.CacheRead + r.CacheWrite
		r.At = start + bucket*step
		out = append(out, r)
	}
	return out, rows.Err()
}
