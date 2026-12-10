// Package bench runs one workload with N workers and reports latency
// percentiles per operation. It has no database code in it: a workload only
// gets a *DB handle and must finish or fail inside the operation timeout.
package bench

import (
	"context"
	"math/rand"
	"sort"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
)

// DB is what a workload gets. Keeping it small makes a workload easy to read
// and lets the same runner serve every scenario.
type DB struct {
	Client   *mongo.Client
	Database *mongo.Database
}

// Op is one named operation inside a scenario.
type Op struct {
	Name string
	Fn   func(context.Context, *DB) error
}

// Workload is a scenario: a name, a weighted pick and its operations.
type Workload struct {
	Name string
	Ops  []Op
	// Weights is optional. When nil every operation has weight 1.
	Weights []int
}

// Pick returns the index of the next operation to run.
func (w *Workload) Pick(rnd *rand.Rand) int {
	if len(w.Ops) == 0 {
		return 0
	}
	if len(w.Weights) != len(w.Ops) {
		return rnd.Intn(len(w.Ops))
	}
	total := 0
	for _, v := range w.Weights {
		total += v
	}
	if total <= 0 {
		return rnd.Intn(len(w.Ops))
	}
	n := rnd.Intn(total)
	for i, v := range w.Weights {
		if n < v {
			return i
		}
		n -= v
	}
	return len(w.Ops) - 1
}

// OpResult is the measured result of one operation.
type OpResult struct {
	Name         string  `json:"name"`
	Count        int     `json:"count"`
	Errors       int     `json:"errors"`
	OpsPerSecond float64 `json:"ops_per_second"`
	P50ms        float64 `json:"p50_ms"`
	P95ms        float64 `json:"p95_ms"`
	P99ms        float64 `json:"p99_ms"`
	MaxMs        float64 `json:"max_ms"`
}

// Result is one scenario run, and the shape of the JSON written by -out.
type Result struct {
	Scenario        string         `json:"scenario"`
	Workers         int            `json:"workers"`
	DurationSeconds float64        `json:"duration_seconds"`
	TotalOps        int            `json:"total_ops"`
	TotalErrors     int            `json:"total_errors"`
	OpsPerSecond    float64        `json:"ops_per_second"`
	Ops             []OpResult     `json:"ops"`
	ErrorSamples    map[string]int `json:"error_samples,omitempty"`
}

// Runner holds the knobs for a run.
type Runner struct {
	Workers   int
	Think     time.Duration
	OpTimeout time.Duration
	Work      *Workload
}

type sample struct {
	dur time.Duration
	err bool
	msg string
}

// Run executes the workload until ctx is done, then closes and reports.
func (r *Runner) Run(ctx context.Context, db *DB) Result {
	workers := r.Workers
	if workers < 1 {
		workers = 1
	}
	timeout := r.OpTimeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ch := make(chan named, 4096)
	var wg sync.WaitGroup
	start := time.Now()

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(seed int64) {
			defer wg.Done()
			rnd := rand.New(rand.NewSource(seed))
			for ctx.Err() == nil {
				idx := r.Work.Pick(rnd)
				opCtx, cancel := context.WithTimeout(context.Background(), timeout)
				t0 := time.Now()
				err := r.Work.Ops[idx].Fn(opCtx, db)
				d := time.Since(t0)
				cancel()
				s := sample{dur: d, err: err != nil}
				if err != nil {
					s.msg = err.Error()
				}
				select {
				case ch <- sampleAndName(s, idx):
				case <-ctx.Done():
				}
				if r.Think > 0 {
					time.Sleep(time.Duration(rnd.Int63n(int64(r.Think))))
				}
			}
		}(time.Now().UnixNano() + int64(i))
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	type acc struct {
		durs   []float64
		count  int
		errors int
	}

	per := make([]acc, len(r.Work.Ops))
	errs := map[string]int{}
	total, totalErr := 0, 0

	for s := range ch {
		a := &per[s.op]
		a.count++
		total++
		a.durs = append(a.durs, float64(s.dur.Microseconds())/1000.0)
		if s.err {
			a.errors++
			totalErr++
			if s.msg != "" {
				errs[trimMsg(s.msg)]++
			}
		}
	}

	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		elapsed = 1e-9
	}

	res := Result{
		Scenario:        r.Work.Name,
		Workers:         workers,
		DurationSeconds: elapsed,
		TotalOps:        total,
		TotalErrors:     totalErr,
		OpsPerSecond:    float64(total) / elapsed,
		ErrorSamples:    errs,
	}
	for i, a := range per {
		sort.Float64s(a.durs)
		or := OpResult{
			Name:         r.Work.Ops[i].Name,
			Count:        a.count,
			Errors:       a.errors,
			OpsPerSecond: float64(a.count) / elapsed,
			MaxMs:        pct(a.durs, 100),
			P50ms:        pct(a.durs, 50),
			P95ms:        pct(a.durs, 95),
			P99ms:        pct(a.durs, 99),
		}
		res.Ops = append(res.Ops, or)
	}
	return res
}

type named struct {
	sample
	op int
}

func sampleAndName(s sample, op int) named { return named{sample: s, op: op} }

// pct returns the p-th percentile of a sorted slice, 0 when empty.
func pct(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if p >= 100 {
		return sorted[len(sorted)-1]
	}
	idx := int(float64(len(sorted)) * p / 100.0)
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func trimMsg(s string) string {
	if len(s) > 120 {
		return s[:120]
	}
	return s
}
