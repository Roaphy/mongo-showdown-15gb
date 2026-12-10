// Package workload holds one function per scenario. Each scenario is a list of
// named operations with weights, and the runner picks between them.
package workload

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/Roaphy/mongo-showdown-15gb/internal/bench"
)

var errDupKey = errors.New("duplicate key (expected on replay)")

// For returns the workload for a scenario name.
func For(name string) (*bench.Workload, error) {
	switch name {
	case "ticket":
		return ticket(), nil
	case "payment":
		return payment(), nil
	case "log":
		return logW(), nil
	case "analytics":
		return analytics(), nil
	case "mixed":
		return mixed(), nil
	}
	return nil, fmt.Errorf("unknown scenario %q: use ticket, payment, log, analytics, mixed or list", name)
}

// Names lists the scenarios.
func Names() []string { return []string{"ticket", "payment", "log", "analytics", "mixed"} }

func rnd() *rand.Rand { return rand.New(rand.NewSource(time.Now().UnixNano())) }

// ---------------------------------------------------------------- ticketing

func ticket() *bench.Workload {
	r := rnd()
	const nCust = 1000000
	return &bench.Workload{
		Name:    "ticketing",
		Weights: []int{20, 25, 25, 15, 10, 5},
		Ops: []bench.Op{
			{Name: "ticket_open", Fn: func(ctx context.Context, db *bench.DB) error {
				now := time.Now().UTC()
				_, err := db.Database.Collection("tickets").InsertOne(ctx, bson.M{
					"key":        fmt.Sprintf("TCK-OPEN-%d", now.UnixNano()),
					"subject":    "New issue from the load test",
					"body":       "Opened by mongo-stress.",
					"status":     "open",
					"priority":   "normal",
					"requester":  1 + r.Intn(nCust),
					"assignee":   1 + r.Intn(200),
					"tags":       bson.A{"loadtest"},
					"events":     bson.A{},
					"created_at": now.Format(time.RFC3339),
				})
				return err
			}},
			{Name: "ticket_agent_queue", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := db.Database.Collection("tickets").Find(ctx,
					bson.M{"assignee": 1 + r.Intn(200), "status": bson.M{"$in": bson.A{"open", "pending"}}},
					options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(25))
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "ticket_comment", Fn: func(ctx context.Context, db *bench.DB) error {
				ev := bson.M{"ts": time.Now().UTC().Format(time.RFC3339), "actor": 1 + r.Intn(200),
					"kind": "comment", "body": "comment from the load test"}
				_, err := db.Database.Collection("tickets").UpdateOne(ctx,
					bson.M{"_id": int64(1 + r.Intn(2000000))},
					bson.M{"$push": bson.M{"events": ev}, "$set": bson.M{"updated_at": time.Now().UTC().Format(time.RFC3339)}})
				return err
			}},
			{Name: "ticket_close", Fn: func(ctx context.Context, db *bench.DB) error {
				_, err := db.Database.Collection("tickets").UpdateOne(ctx,
					bson.M{"_id": int64(1 + r.Intn(2000000))},
					bson.M{"$set": bson.M{"status": "closed"}})
				return err
			}},
			{Name: "ticket_text_search", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := db.Database.Collection("tickets").Find(ctx, bson.M{"$text": bson.M{"$search": "refund gateway"}},
					options.Find().SetLimit(20))
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "ticket_sla_report", Fn: func(ctx context.Context, db *bench.DB) error {
				since := time.Now().UTC().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
				cur, err := db.Database.Collection("tickets").Aggregate(ctx, bson.A{
					bson.M{"$match": bson.M{"created_at": bson.M{"$gte": since}}},
					bson.M{"$group": bson.M{"_id": bson.M{"day": bson.M{"$substrBytes": bson.A{"$created_at", 0, 10}},
						"status": "$status", "priority": "$priority"}, "n": bson.M{"$sum": 1}}},
					bson.M{"$sort": bson.M{"n": -1}},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
		},
	}
}

// ----------------------------------------------------------------- payments

func payment() *bench.Workload {
	r := rnd()
	const nPay = 4000000
	col := func(db *bench.DB) *mongo.Collection { return db.Database.Collection("payments") }
	return &bench.Workload{
		Name:    "payments",
		Weights: []int{25, 25, 10, 10, 10, 10, 10},
		Ops: []bench.Op{
			{Name: "payment_create_json", Fn: func(ctx context.Context, db *bench.DB) error {
				now := time.Now().UTC()
				_, err := col(db).InsertOne(ctx, bson.M{
					"idempotency_key": fmt.Sprintf("idem-live-%d", now.UnixNano()),
					"account":         1 + r.Intn(1000000),
					"amount":          12.5,
					"currency":        "USD",
					"status":          "captured",
					"method":          bson.M{"type": "card", "card": bson.M{"network": "visa", "last4": "4242"}},
					"tags":            bson.A{"loadtest"},
					"splits":          bson.A{bson.M{"account": 2, "share": 10.0}},
					"created_at":      now.Format(time.RFC3339),
				})
				return err
			}},
			{Name: "payment_lookup_indexed", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := col(db).Find(ctx, bson.M{"method.card.network": "visa", "status": "captured"},
					options.Find().SetLimit(20))
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "payment_path_scan", Fn: func(ctx context.Context, db *bench.DB) error {
				// No index on this expression on purpose: this is the cost of an
				// unplanned query.
				cur, err := col(db).Find(ctx, bson.M{"$expr": bson.M{"$gt": bson.A{"$amount", 8500}}},
					options.Find().SetLimit(20))
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "payment_idempotent_replay", Fn: func(ctx context.Context, db *bench.DB) error {
				_, err := col(db).InsertOne(ctx, bson.M{
					"_id":             int64(1 + r.Intn(nPay)),
					"idempotency_key": fmt.Sprintf("idem-%09d", 1+r.Intn(nPay)),
					"status":          "captured",
				})
				var we mongo.WriteException
				if errors.As(err, &we) && we.WriteErrors[0].Code == 11000 {
					return nil
				}
				var be mongo.BulkWriteException
				if errors.As(err, &be) {
					return nil
				}
				return err
			}},
			{Name: "payment_refund_tx", Fn: func(ctx context.Context, db *bench.DB) error {
				sess, err := db.Client.StartSession()
				if err != nil {
					return err
				}
				defer sess.EndSession(ctx)
				pay := int64(1 + r.Intn(nPay))
				_, err = sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
					if _, err := col(db).UpdateOne(sc, bson.M{"_id": pay},
						bson.M{"$set": bson.M{"status": "refunded"}}); err != nil {
						return nil, err
					}
					_, err := db.Database.Collection("ledger").InsertOne(sc, bson.M{
						"payment_id": pay, "entry": "refund", "amount": 10.0,
						"created_at": time.Now().UTC().Format(time.RFC3339),
					})
					return nil, err
				})
				return err
			}},
			{Name: "payment_settlement_report", Fn: func(ctx context.Context, db *bench.DB) error {
				since := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
				cur, err := col(db).Aggregate(ctx, bson.A{
					bson.M{"$match": bson.M{"created_at": bson.M{"$gte": since}}},
					bson.M{"$group": bson.M{"_id": bson.M{"cur": "$currency", "st": "$status"},
						"total": bson.M{"$sum": "$amount"}, "n": bson.M{"$sum": 1}}},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "payment_splits_unwind", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := col(db).Aggregate(ctx, bson.A{
					bson.M{"$unwind": "$splits"},
					bson.M{"$group": bson.M{"_id": "$splits.account", "n": bson.M{"$sum": 1}}},
					bson.M{"$sort": bson.M{"n": -1}},
					bson.M{"$limit": 100},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
		},
	}
}

// --------------------------------------------------------------------- logs

func logW() *bench.Workload {
	r := rnd()
	logs := func(db *bench.DB) *mongo.Collection { return db.Database.Collection("logs") }
	const nLogs = 12000000
	return &bench.Workload{
		Name:    "logs",
		Weights: []int{30, 25, 20, 15, 10},
		Ops: []bench.Op{
			{Name: "log_insert_batch_50", Fn: func(ctx context.Context, db *bench.DB) error {
				docs := make([]any, 0, 50)
				now := time.Now().UTC()
				for i := 0; i < 50; i++ {
					docs = append(docs, bson.M{
						"ts": now.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339),
						"level": "INFO", "service": "api",
						"trace_id": fmt.Sprintf("%016x", r.Uint64()),
						"message":  "batch line from the load test",
						"ctx":      bson.M{"path": "/pay", "ms": r.Intn(2000)},
					})
				}
				_, err := logs(db).InsertMany(ctx, docs)
				return err
			}},
			{Name: "log_recent_errors", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := logs(db).Find(ctx, bson.M{"level": "ERROR"},
					options.Find().SetSort(bson.D{{Key: "ts", Value: -1}}).SetLimit(50))
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "log_count_by_level_day", Fn: func(ctx context.Context, db *bench.DB) error {
				from := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
				cur, err := logs(db).Aggregate(ctx, bson.A{
					bson.M{"$match": bson.M{"ts": bson.M{"$gte": from}}},
					bson.M{"$group": bson.M{"_id": "$level", "n": bson.M{"$sum": 1}}},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "log_trace_prefix", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := logs(db).Find(ctx, bson.M{"trace_id": bson.M{"$regex": "^ab"}}, options.Find().SetLimit(20))
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "log_retention_delete", Fn: func(ctx context.Context, db *bench.DB) error {
				cut := time.Now().UTC().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
				_, err := logs(db).DeleteMany(ctx, bson.M{"ts": bson.M{"$lt": cut}, "_id": bson.M{"$gt": int64(nLogs)}})
				return err
			}},
		},
	}
}

// ---------------------------------------------------------------- warehouse

func analytics() *bench.Workload {
	r := rnd()
	orders := func(db *bench.DB) *mongo.Collection { return db.Database.Collection("orders") }
	return &bench.Workload{
		Name:    "analytics",
		Weights: []int{30, 25, 20, 25},
		Ops: []bench.Op{
			{Name: "order_insert", Fn: func(ctx context.Context, db *bench.DB) error {
				now := time.Now().UTC()
				_, err := orders(db).InsertOne(ctx, bson.M{
					"order_no":    fmt.Sprintf("ORD-LIVE-%d", now.UnixNano()),
					"customer_id": 1 + r.Intn(1000000),
					"channel":     "web",
					"items":       bson.A{bson.M{"product_id": 1 + r.Intn(200000), "qty": 2, "price": 19.99}},
					"amount":      39.98, "discount": 0.0,
					"created_at": now.Format(time.RFC3339), "day": now.Format("2006-01-02"),
				})
				return err
			}},
			{Name: "order_star_join_report", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := orders(db).Aggregate(ctx, bson.A{
					bson.M{"$match": bson.M{"day": bson.M{"$gte": time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02")}}},
					bson.M{"$lookup": bson.M{"from": "customers", "localField": "customer_id", "foreignField": "_id", "as": "c"}},
					bson.M{"$unwind": "$c"},
					bson.M{"$group": bson.M{"_id": bson.M{"seg": "$c.segment", "ch": "$channel"},
						"total": bson.M{"$sum": "$amount"}, "n": bson.M{"$sum": 1}}},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "order_rollup_report", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := orders(db).Aggregate(ctx, bson.A{
					bson.M{"$group": bson.M{"_id": bson.M{"day": "$day", "ch": "$channel"},
						"total": bson.M{"$sum": "$amount"}, "avg": bson.M{"$avg": "$amount"}}},
					bson.M{"$sort": bson.M{"total": -1}},
					bson.M{"$limit": 200},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
			{Name: "order_window_rank", Fn: func(ctx context.Context, db *bench.DB) error {
				cur, err := orders(db).Aggregate(ctx, bson.A{
					bson.M{"$match": bson.M{"channel": "web"}},
					bson.M{"$setWindowFields": bson.M{"partitionBy": "$day", "sortBy": bson.M{"amount": -1},
						"output": bson.M{"rank": bson.M{"$rank": bson.M{}}}}},
					bson.M{"$match": bson.M{"rank": bson.M{"$lte": 5}}},
					bson.M{"$limit": 50},
				})
				if err != nil {
					return err
				}
				return cur.All(ctx, &[]bson.M{})
			}},
		},
	}
}

// -------------------------------------------------------------------- mixed

func mixed() *bench.Workload {
	t, p, l, a := ticket(), payment(), logW(), analytics()
	w := &bench.Workload{Name: "mixed"}
	add := func(from *bench.Workload, weight int) {
		for _, op := range from.Ops {
			w.Ops = append(w.Ops, op)
			w.Weights = append(w.Weights, weight)
		}
	}
	add(t, 3)
	add(p, 3)
	add(l, 2)
	add(a, 2)
	return w
}
