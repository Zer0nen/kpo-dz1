package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"vyshmarket/internal/api"
	"vyshmarket/internal/market"
)

const schema = `
CREATE TABLE IF NOT EXISTS orders (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL,
    amount INTEGER NOT NULL CHECK(amount > 0),
    description TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('NEW','FINISHED','CANCELLED'))
);
CREATE INDEX IF NOT EXISTS by_user ON orders(user_id);
`

type order struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"user_id"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type orders struct{ db *sql.DB }

func main() {
	service := orders{market.Open(api.Env("DB_PATH", "orders.db"), schema)}
	go market.Exchange(service.db, market.Results, market.Requests, service.finish)
	api.Serve(":8081", service.routes())
}

func (s orders) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", api.WithUser(s.create))
	mux.HandleFunc("GET /orders", api.WithUser(s.list))
	mux.HandleFunc("GET /orders/{id}", api.WithUser(s.get))
	return mux
}

func (s orders) create(w http.ResponseWriter, r *http.Request, userID int64) {
	var input struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}
	if !api.ReadJSON(w, r, &input) {
		return
	}
	input.Description = strings.TrimSpace(input.Description)
	if input.Amount <= 0 || input.Description == "" {
		api.Error(w, 400, "нужны положительная сумма и описание заказа")
		return
	}
	o := order{UserID: userID, Amount: input.Amount, Description: input.Description, Status: market.New}
	if err := s.save(&o); err != nil {
		api.Internal(w, err)
		return
	}
	api.JSON(w, http.StatusAccepted, o)
}

func (s orders) save(o *order) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = tx.QueryRow("INSERT INTO orders(user_id, amount, description, status) VALUES(?,?,?,?) RETURNING id",
		o.UserID, o.Amount, o.Description, o.Status).Scan(&o.ID)
	if err != nil {
		return err
	}
	request := market.Event{OrderID: o.ID, UserID: o.UserID, Amount: o.Amount, Status: o.Status}
	if err := market.Enqueue(tx, request); err != nil {
		return err
	}
	return tx.Commit()
}

func (s orders) finish(e market.Event) error {
	_, err := s.db.Exec(`UPDATE orders SET status=?
		WHERE id=? AND user_id=? AND amount=? AND status='NEW'`, e.Status, e.OrderID, e.UserID, e.Amount)
	return err
}

const selectOrders = "SELECT id, user_id, amount, description, status FROM orders WHERE user_id=?"

func (s orders) get(w http.ResponseWriter, r *http.Request, userID int64) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		api.Error(w, 400, "некорректный номер заказа")
		return
	}
	var o order
	err = s.db.QueryRow(selectOrders+" AND id=?", userID, id).
		Scan(&o.ID, &o.UserID, &o.Amount, &o.Description, &o.Status)
	if err == sql.ErrNoRows {
		api.Error(w, 404, "заказ не найден")
		return
	}
	if err != nil {
		api.Internal(w, err)
		return
	}
	api.JSON(w, 200, o)
}

func (s orders) list(w http.ResponseWriter, r *http.Request, userID int64) {
	rows, err := s.db.Query(selectOrders+" ORDER BY id", userID)
	if err != nil {
		api.Internal(w, err)
		return
	}
	defer rows.Close()
	result := []order{}
	for rows.Next() {
		var o order
		if err := rows.Scan(&o.ID, &o.UserID, &o.Amount, &o.Description, &o.Status); err != nil {
			api.Internal(w, err)
			return
		}
		result = append(result, o)
	}
	if err := rows.Err(); err != nil {
		api.Internal(w, err)
		return
	}
	api.JSON(w, 200, result)
}
