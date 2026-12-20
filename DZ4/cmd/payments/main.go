package main

import (
	"database/sql"
	"math"
	"net/http"

	"vyshmarket/internal/api"
	"vyshmarket/internal/market"
)

const schema = `
CREATE TABLE IF NOT EXISTS accounts (
    user_id INTEGER PRIMARY KEY,
    balance INTEGER NOT NULL DEFAULT 0 CHECK(balance >= 0)
) STRICT;
CREATE TABLE IF NOT EXISTS inbox (
    order_id INTEGER PRIMARY KEY
);
`

type account struct {
	UserID  int64 `json:"user_id"`
	Balance int64 `json:"balance"`
}

type payments struct{ db *sql.DB }

func main() {
	service := payments{market.Open(api.Env("DB_PATH", "payments.db"), schema)}
	go market.Exchange(service.db, market.Requests, market.Results, service.pay)
	api.Serve(":8082", service.routes())
}

func (s payments) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", api.WithUser(s.create))
	mux.HandleFunc("GET /accounts/balance", api.WithUser(s.balance))
	mux.HandleFunc("POST /accounts/top-up", api.WithUser(s.topUp))
	return mux
}

func (s payments) create(w http.ResponseWriter, r *http.Request, userID int64) {
	var a account
	err := s.db.QueryRow(`INSERT INTO accounts(user_id) VALUES(?)
		ON CONFLICT DO NOTHING RETURNING user_id, balance`, userID).Scan(&a.UserID, &a.Balance)
	if err == sql.ErrNoRows {
		api.Error(w, 409, "счёт уже открыт")
		return
	}
	if err != nil {
		api.Internal(w, err)
		return
	}
	api.JSON(w, 201, a)
}

func (s payments) balance(w http.ResponseWriter, r *http.Request, userID int64) {
	var a account
	err := s.db.QueryRow("SELECT user_id, balance FROM accounts WHERE user_id=?", userID).
		Scan(&a.UserID, &a.Balance)
	if err == sql.ErrNoRows {
		api.Error(w, 404, "счёт не найден")
		return
	}
	if err != nil {
		api.Internal(w, err)
		return
	}
	api.JSON(w, 200, a)
}

func (s payments) topUp(w http.ResponseWriter, r *http.Request, userID int64) {
	var input struct {
		Amount int64 `json:"amount"`
	}
	if !api.ReadJSON(w, r, &input) {
		return
	}
	if input.Amount <= 0 {
		api.Error(w, 400, "сумма должна быть положительной")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		api.Internal(w, err)
		return
	}
	defer tx.Rollback()

	var a account
	err = tx.QueryRow(`UPDATE accounts SET balance=balance+?
		WHERE user_id=? AND balance<=? RETURNING user_id, balance`,
		input.Amount, userID, math.MaxInt64-input.Amount).Scan(&a.UserID, &a.Balance)
	if err == sql.ErrNoRows {
		var exists bool
		err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=?)", userID).Scan(&exists)
		if err != nil {
			api.Internal(w, err)
			return
		}
		if !exists {
			api.Error(w, 404, "счёт не найден")
			return
		}
		api.Error(w, 400, "слишком большая сумма")
		return
	}
	if err != nil {
		api.Internal(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		api.Internal(w, err)
		return
	}
	api.JSON(w, 200, a)
}

func (s payments) pay(e market.Event) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	insert, err := tx.Exec("INSERT INTO inbox(order_id) VALUES(?) ON CONFLICT DO NOTHING", e.OrderID)
	if err != nil {
		return err
	}
	n, err := insert.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}

	debit, err := tx.Exec(`UPDATE accounts SET balance=balance-?
		WHERE user_id=? AND balance>=?`, e.Amount, e.UserID, e.Amount)
	if err != nil {
		return err
	}
	n, err = debit.RowsAffected()
	if err != nil {
		return err
	}
	e.Status = market.Cancelled
	if n == 1 {
		e.Status = market.Finished
	}
	if err := market.Enqueue(tx, e); err != nil {
		return err
	}
	return tx.Commit()
}
