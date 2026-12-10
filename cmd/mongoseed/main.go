// mongoseed writes the JSONL files that mongoimport loads.
//
//	mongoseed -dir /var/tmp/jsonl -tickets 2000000 -payments 4000000 ...
//
// The documents are built here, not in the database, because a generator is far
// faster than 15 GB of inserts over the wire.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"time"
)

type doc = map[string]any

func main() {
	dir := flag.String("dir", "/var/tmp/jsonl", "output directory")
	nTickets := flag.Int("tickets", 2000000, "ticket documents")
	nEvents := flag.Int("events", 4, "embedded events per ticket")
	nPayments := flag.Int("payments", 4000000, "payment documents")
	nLedger := flag.Int("ledger", 8000000, "ledger documents")
	nLogs := flag.Int("logs", 12000000, "log documents")
	nOrders := flag.Int("orders", 8000000, "order documents (the warehouse facts)")
	nCustomers := flag.Int("customers", 1000000, "customer documents")
	nProducts := flag.Int("products", 200000, "product documents")
	flag.Parse()

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		panic(err)
	}
	r := rand.New(rand.NewSource(20261210))
	now := time.Now().UTC()
	start := time.Now()

	write(*dir, "customers.jsonl", *nCustomers, func(i int, w *json.Encoder) {
		_ = w.Encode(doc{
			"_id":         i + 1,
			"name":        fmt.Sprintf("Customer %d", i+1),
			"segment":     pick(r, []string{"smb", "enterprise", "consumer", "partner"}),
			"country":     pick(r, []string{"EG", "AE", "SA", "US", "DE", "IN", "GB"}),
			"signup_date": now.AddDate(0, 0, -(i % 1400)).Format("2006-01-02"),
		})
	})

	write(*dir, "products.jsonl", *nProducts, func(i int, w *json.Encoder) {
		_ = w.Encode(doc{
			"_id":      i + 1,
			"sku":      fmt.Sprintf("SKU-%07d", i+1),
			"name":     fmt.Sprintf("Product %d", i+1),
			"category": pick(r, []string{"hardware", "software", "service", "accessory", "support"}),
			"list_price": round(r.Float64()*900 + 9.99),
		})
	})

	write(*dir, "tickets.jsonl", *nTickets, func(i int, w *json.Encoder) {
		created := now.Add(-time.Duration(r.Intn(180*24)) * time.Hour)
		events := make([]doc, 0, *nEvents)
		for e := 0; e < *nEvents; e++ {
			events = append(events, doc{
				"ts":    created.Add(time.Duration(e+1) * time.Hour).Format(time.RFC3339),
				"actor": 1 + r.Intn(200),
				"kind":  pick(r, []string{"comment", "status", "note", "assign"}),
				"body":  sentence(r, 12),
			})
		}
		_ = w.Encode(doc{
			"_id":         i + 1,
			"key":         fmt.Sprintf("TCK-%08d", i+1),
			"subject":     sentence(r, 8),
			"body":        sentence(r, 60),
			"status":      pick(r, []string{"open", "pending", "closed", "closed", "closed"}),
			"priority":    pick(r, []string{"low", "normal", "high", "urgent"}),
			"requester":   1 + r.Intn(*nCustomers),
			"assignee":    1 + r.Intn(200),
			"tags":        []string{pick(r, []string{"billing", "login", "api", "export", "refund"})},
			"events":      events,
			"created_at":  created.Format(time.RFC3339),
			"updated_at":  created.Add(time.Duration(*nEvents) * time.Hour).Format(time.RFC3339),
		})
	})

	write(*dir, "payments.jsonl", *nPayments, func(i int, w *json.Encoder) {
		created := now.Add(-time.Duration(r.Intn(180*24)) * time.Hour)
		_ = w.Encode(doc{
			"_id":             i + 1,
			"idempotency_key": fmt.Sprintf("idem-%09d", i+1),
			"account":         1 + r.Intn(*nCustomers),
			"amount":          round(r.Float64()*9000 + 1),
			"currency":        pick(r, []string{"USD", "EUR", "EGP", "AED", "SAR"}),
			"status":          pick(r, []string{"captured", "captured", "captured", "refunded", "failed"}),
			"method": doc{
				"card": doc{
					"network": pick(r, []string{"visa", "mastercard", "amex", "meeza"}),
					"last4":   fmt.Sprintf("%04d", r.Intn(10000)),
				},
				"type": pick(r, []string{"card", "wallet", "bank"}),
			},
			"tags": []string{pick(r, []string{"retry", "first", "recurring"})},
			"splits": []doc{
				{"account": 1 + r.Intn(*nCustomers), "share": round(r.Float64() * 80)},
				{"account": 1 + r.Intn(*nCustomers), "share": round(r.Float64() * 20)},
			},
			"created_at": created.Format(time.RFC3339),
		})
	})

	write(*dir, "ledger.jsonl", *nLedger, func(i int, w *json.Encoder) {
		created := now.Add(-time.Duration(r.Intn(180*24)) * time.Hour)
		_ = w.Encode(doc{
			"_id":        i + 1,
			"payment_id": 1 + r.Intn(*nPayments),
			"entry":      pick(r, []string{"capture", "fee", "payout", "refund"}),
			"amount":     round(r.Float64() * 900),
			"created_at": created.Format(time.RFC3339),
		})
	})

	write(*dir, "logs.jsonl", *nLogs, func(i int, w *json.Encoder) {
		ts := now.Add(-time.Duration(r.Intn(720)) * time.Hour)
		_ = w.Encode(doc{
			"_id":      i + 1,
			"ts":       ts.Format(time.RFC3339),
			"level":    pick(r, []string{"ERROR", "WARN", "INFO", "INFO", "INFO", "DEBUG"}),
			"service":  pick(r, []string{"api", "worker", "billing", "auth", "gateway"}),
			"trace_id": fmt.Sprintf("%016x", r.Uint64()),
			"message":  sentence(r, 18),
			"ctx":      doc{"account": r.Intn(*nCustomers), "path": pick(r, []string{"/pay", "/login", "/orders", "/refund"}), "ms": r.Intn(2000)},
		})
	})

	write(*dir, "orders.jsonl", *nOrders, func(i int, w *json.Encoder) {
		created := now.Add(-time.Duration(r.Intn(180*24)) * time.Hour)
		lines := 1 + r.Intn(3)
		items := make([]doc, 0, lines)
		var amount float64
		for l := 0; l < lines; l++ {
			qty := 1 + r.Intn(4)
			price := round(r.Float64()*500 + 5)
			amount += price * float64(qty)
			items = append(items, doc{
				"product_id": 1 + r.Intn(*nProducts),
				"qty":        qty,
				"price":      price,
			})
		}
		_ = w.Encode(doc{
			"_id":         i + 1,
			"order_no":    fmt.Sprintf("ORD-%09d", i+1),
			"customer_id": 1 + r.Intn(*nCustomers),
			"channel":     pick(r, []string{"web", "mobile", "partner", "store"}),
			"items":       items,
			"amount":      round(amount),
			"discount":    round(r.Float64() * 20),
			"created_at":  created.Format(time.RFC3339),
			"day":         created.Format("2006-01-02"),
		})
	})

	fmt.Printf("done in %s\n", time.Since(start).Round(time.Second))
}

func write(dir, name string, n int, fn func(int, *json.Encoder)) {
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	enc := json.NewEncoder(bw)
	start := time.Now()
	for i := 0; i < n; i++ {
		fn(i, enc)
		if i > 0 && i%500000 == 0 {
			fmt.Printf("  %-16s %8d / %d (%s)\n", name, i, n, time.Since(start).Round(time.Second))
		}
	}
	if err := bw.Flush(); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
	var st os.FileInfo
	if st, err = os.Stat(path); err == nil {
		fmt.Printf("%-16s %d docs, %.2f GB in %s\n", name, n, float64(st.Size())/(1<<30), time.Since(start).Round(time.Second))
	}
}

func pick(r *rand.Rand, choices []string) string { return choices[r.Intn(len(choices))] }

func round(v float64) float64 { return float64(int(v*100+0.5)) / 100 }

var words = []string{"invoice", "payment", "retry", "gateway", "customer", "refund", "export",
	"session", "token", "queue", "worker", "cache", "index", "limit", "quota", "region"}

func sentence(r *rand.Rand, n int) string {
	b := make([]byte, 0, n*8)
	for i := 0; i < n; i++ {
		if i > 0 {
			b = append(b, ' ')
		}
		b = append(b, words[r.Intn(len(words))]...)
	}
	return string(b)
}
