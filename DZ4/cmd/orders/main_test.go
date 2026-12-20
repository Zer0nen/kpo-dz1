package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshmarket/internal/market"
)

func TestOrderLifecycle(t *testing.T) {
	s := orders{market.Open(":memory:", schema)}
	defer s.db.Close()
	api := s.routes()
	create := httptest.NewRecorder()
	api.ServeHTTP(create, httptest.NewRequest("POST", "/orders?user_id=7", strings.NewReader(`{"amount":3500,"description":"Ручка"}`)))
	var o order
	if create.Code != 202 || json.Unmarshal(create.Body.Bytes(), &o) != nil || o.ID != 1 || o.Status != market.New {
		t.Fatal(create.Code, create.Body)
	}
	var data []byte
	if err := s.db.QueryRow("SELECT body FROM outbox WHERE order_id=1").Scan(&data); err != nil {
		t.Fatal(err)
	}
	var e market.Event
	if json.Unmarshal(data, &e) != nil || e != (market.Event{OrderID: 1, UserID: 7, Amount: 3500, Status: market.New}) {
		t.Fatal(string(data))
	}
	for _, status := range []string{market.Finished, market.Finished, market.Cancelled} {
		e.Status = status
		if err := s.finish(e); err != nil {
			t.Fatal(err)
		}
	}
	own := httptest.NewRecorder()
	api.ServeHTTP(own, httptest.NewRequest("GET", "/orders/1?user_id=7", nil))
	if own.Code != 200 || json.Unmarshal(own.Body.Bytes(), &o) != nil || o.Status != market.Finished {
		t.Fatal(own.Code, own.Body)
	}
	other := httptest.NewRecorder()
	api.ServeHTTP(other, httptest.NewRequest("GET", "/orders/1?user_id=8", nil))
	if other.Code != 404 {
		t.Fatal("доступен чужой заказ")
	}
}

func TestOrderRollsBackWithoutOutbox(t *testing.T) {
	s := orders{market.Open(":memory:", schema)}
	defer s.db.Close()
	if _, err := s.db.Exec("DROP TABLE outbox"); err != nil {
		t.Fatal(err)
	}
	if err := s.save(&order{UserID: 1, Amount: 50, Description: "Чай", Status: market.New}); err == nil {
		t.Fatal("ожидалась ошибка outbox")
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM orders").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
