package market

import (
	"database/sql"
	"encoding/json"
	"log"

	_ "modernc.org/sqlite"
)

type Event struct {
	OrderID int64  `json:"order_id"`
	UserID  int64  `json:"user_id"`
	Amount  int64  `json:"amount"`
	Status  string `json:"status"`
}

const (
	New       = "NEW"
	Finished  = "FINISHED"
	Cancelled = "CANCELLED"
)

func Open(path, schema string) *sql.DB {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
CREATE TABLE IF NOT EXISTS outbox (
    order_id INTEGER PRIMARY KEY,
    body BLOB NOT NULL
);` + schema)
	if err != nil {
		log.Fatal(err)
	}
	return db
}

func Enqueue(tx *sql.Tx, event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO outbox(order_id,body) VALUES(?,?)", event.OrderID, data)
	return err
}
