// Indexes for the 15 GB dataset. Run after the documents are loaded.
// Every index here is used by an operation in internal/workload.

// Ticketing
db.tickets.createIndex({ assignee: 1, status: 1, created_at: -1 });
db.tickets.createIndex({ created_at: -1 });
db.tickets.createIndex({ subject: "text", body: "text" });

// Payments
db.payments.createIndex({ idempotency_key: 1 }, { unique: true });
db.payments.createIndex({ "method.card.network": 1, status: 1 });
db.payments.createIndex({ created_at: -1 });
db.ledger.createIndex({ payment_id: 1 });
db.ledger.createIndex({ created_at: -1 });

// Logs
db.logs.createIndex({ ts: -1 });
db.logs.createIndex({ level: 1, ts: -1 });
db.logs.createIndex({ trace_id: 1 });

// Analytics
db.orders.createIndex({ day: 1, channel: 1 });
db.orders.createIndex({ customer_id: 1 });
db.orders.createIndex({ created_at: -1 });

print("indexes ready");
