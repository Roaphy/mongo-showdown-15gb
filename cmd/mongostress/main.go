// mongostress drives a MongoDB deployment with realistic document load:
// ticketing, payments, logs and an analytics collection.
//
//	mongostress -uri mongodb://127.0.0.1:27017 -scenario mixed -workers 16 -duration 60s
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"

	"github.com/Roaphy/mongo-showdown-15gb/internal/bench"
	"github.com/Roaphy/mongo-showdown-15gb/internal/workload"
)

func main() {
	uri := flag.String("uri", "mongodb://127.0.0.1:27017", "MongoDB URI")
	dbName := flag.String("db", "stressdb", "database name")
	scenario := flag.String("scenario", "mixed", "ticket, payment, log, analytics, mixed or list")
	workers := flag.Int("workers", 16, "concurrent workers")
	duration := flag.Duration("duration", 60*time.Second, "run time")
	think := flag.Duration("think", 0, "maximum pause between operations of one worker")
	opTO := flag.Duration("op-timeout", 2*time.Minute, "give up on one operation after this long")
	out := flag.String("out", "", "write the result as JSON to this file")
	flag.Parse()

	if *scenario == "list" {
		for _, n := range workload.Names() {
			fmt.Println(n)
		}
		return
	}

	work, err := workload.For(*scenario)
	if err != nil {
		fail(err)
	}

	cctx, cancelConnect := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelConnect()
	client, err := mongo.Connect(cctx, options.Client().ApplyURI(*uri).SetMaxPoolSize(uint64(*workers+8)))
	if err != nil {
		fail(err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	if err := client.Ping(cctx, readpref.Primary()); err != nil {
		fail(fmt.Errorf("cannot reach MongoDB at %s: %w", *uri, err))
	}

	var bi struct {
		Version string `bson:"version"`
	}
	if err := client.Database("admin").RunCommand(context.Background(), bson.D{{Key: "buildInfo", Value: 1}}).Decode(&bi); err == nil {
		fmt.Printf("mongodb %s   database %s\n", bi.Version, *dbName)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runCtx, cancelRun := context.WithTimeout(ctx, *duration)
	defer cancelRun()

	fmt.Printf("scenario %s   workers %d   duration %s\n\n", work.Name, *workers, duration.Round(time.Second))

	runner := bench.Runner{Workers: *workers, Think: *think, OpTimeout: *opTO, Work: work}
	res := runner.Run(runCtx, &bench.DB{Client: client, Database: client.Database(*dbName)})
	printResult(res)

	if *out != "" {
		blob, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*out, append(blob, '\n'), 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("\nwrote %s\n", *out)
	}
}

func printResult(res bench.Result) {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "operation\tcount\terrors\tops/s\tp50\tp95\tp99\tmax")
	for _, op := range res.Ops {
		fmt.Fprintf(w, "%s\t%d\t%d\t%.1f\t%.2fms\t%.2fms\t%.2fms\t%.2fms\n",
			op.Name, op.Count, op.Errors, op.OpsPerSecond,
			op.P50ms, op.P95ms, op.P99ms, op.MaxMs)
	}
	w.Flush()
	fmt.Printf("\ntotal %d operations in %.1fs = %.1f ops/s, %d errors\n",
		res.TotalOps, res.DurationSeconds, res.OpsPerSecond, res.TotalErrors)
	for msg, n := range res.ErrorSamples {
		fmt.Printf("  error x%d: %s\n", n, msg)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mongostress:", err)
	os.Exit(2)
}
