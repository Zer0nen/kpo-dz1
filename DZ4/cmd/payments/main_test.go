package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"vyshmarket/internal/market"
)

func setup(t *testing.T) payments {
	s := payments{market.Open(":memory:", schema)}
	t.Cleanup(func() { s.db.Close() })
	if _, err := s.db.Exec("INSERT INTO accounts VALUES(1,1000)"); err != nil {
		t.Fatal(err)
	}
	return s
}

func checkBalance(t *testing.T, s payments, want int64) {
	t.Helper()
	var got int64
	if err := s.db.QueryRow("SELECT balance FROM accounts WHERE user_id=1").Scan(&got); err != nil || got != want {
		t.Fatalf("баланс %d, ожидали %d, ошибка %v", got, want, err)
	}
}

func TestDuplicateAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "payments.db")
	s := payments{market.Open(path, schema)}
	if _, err := s.db.Exec("INSERT INTO accounts VALUES(1,1000)"); err != nil {
		t.Fatal(err)
	}
	e := market.Event{OrderID: 7, UserID: 1, Amount: 400, Status: market.New}
	if err := s.pay(e); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DELETE FROM outbox"); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	s = payments{market.Open(path, schema)}
	defer s.db.Close()
	if err := s.pay(e); err != nil {
		t.Fatal(err)
	}
	checkBalance(t, s, 600)
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM outbox").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestPaymentRollback(t *testing.T) {
	s := setup(t)
	if _, err := s.db.Exec("DROP TABLE outbox"); err != nil {
		t.Fatal(err)
	}
	if err := s.pay(market.Event{OrderID: 1, UserID: 1, Amount: 100}); err == nil {
		t.Fatal("ожидалась ошибка outbox")
	}
	checkBalance(t, s, 1000)
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM inbox").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestRejectedPaymentIsFinal(t *testing.T) {
	for _, user := range []int64{1, 2} {
		s := setup(t)
		e := market.Event{OrderID: 1, UserID: user, Amount: 1200, Status: market.New}
		if err := s.pay(e); err != nil {
			t.Fatal(err)
		}
		var data []byte
		if err := s.db.QueryRow("SELECT body FROM outbox").Scan(&data); err != nil {
			t.Fatal(err)
		}
		var result market.Event
		if json.Unmarshal(data, &result) != nil || result.Status != market.Cancelled {
			t.Fatal(string(data))
		}
		if _, err := s.db.Exec("INSERT OR REPLACE INTO accounts VALUES(?,2000)", user); err != nil {
			t.Fatal(err)
		}
		if err := s.pay(e); err != nil {
			t.Fatal(err)
		}
		var balance int
		if err := s.db.QueryRow("SELECT balance FROM accounts WHERE user_id=?", user).Scan(&balance); err != nil || balance != 2000 {
			t.Fatal(balance, err)
		}
	}
}

func TestConcurrentBalance(t *testing.T) {
	s := setup(t)
	api := s.routes()
	var wg sync.WaitGroup
	for id := int64(1); id <= 10; id++ {
		wg.Go(func() {
			w := httptest.NewRecorder()
			api.ServeHTTP(w, httptest.NewRequest("POST", "/accounts/top-up?user_id=1", strings.NewReader(`{"amount":10}`)))
			if w.Code != 200 {
				t.Error(w.Code, w.Body)
			}
		})
		for range 2 {
			wg.Go(func() {
				if err := s.pay(market.Event{OrderID: id, UserID: 1, Amount: 100, Status: market.New}); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	checkBalance(t, s, 100)
}

func TestConcurrentCreateAndTopUp(t *testing.T) {
	s := payments{market.Open(":memory:", schema)}
	defer s.db.Close()
	api := s.routes()
	for id := 1; id <= 100; id++ {
		query := "?user_id=" + strconv.Itoa(id)
		created, credit := httptest.NewRecorder(), httptest.NewRecorder()
		open := httptest.NewRequest("POST", "/accounts"+query, nil)
		deposit := httptest.NewRequest("POST", "/accounts/top-up"+query, strings.NewReader(`{"amount":1}`))
		var wg sync.WaitGroup
		wg.Go(func() { api.ServeHTTP(created, open) })
		wg.Go(func() { api.ServeHTTP(credit, deposit) })
		wg.Wait()
		if created.Code != 201 {
			t.Fatal(created.Code, created.Body)
		}
		var want int
		switch credit.Code {
		case 200:
			want = 1
		case 404:
			want = 0
		default:
			t.Fatalf("пополнение на копейку, счёт %d: %d %s", id, credit.Code, credit.Body)
		}
		var got int
		if err := s.db.QueryRow("SELECT balance FROM accounts WHERE user_id=?", id).Scan(&got); err != nil || got != want {
			t.Fatalf("счёт %d, HTTP %d: баланс %d, ожидали %d, ошибка %v", id, credit.Code, got, want, err)
		}
	}
}

func TestTopUpOverflow(t *testing.T) {
	s := setup(t)
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, httptest.NewRequest("POST", "/accounts/top-up?user_id=1", strings.NewReader(`{"amount":9223372036854775807}`)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "слишком большая сумма") {
		t.Fatal(w.Code, w.Body)
	}
	checkBalance(t, s, 1000)
}
