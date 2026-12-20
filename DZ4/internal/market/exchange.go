package market

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	Requests = "payment_requests"
	Results  = "payment_results"
)

func Exchange(db *sql.DB, incoming, outgoing string, handle func(Event) error) {
	for {
		err := session(db, incoming, outgoing, handle)
		log.Printf("NATS: %v, повтор через секунду", err)
		time.Sleep(time.Second)
	}
}

func session(db *sql.DB, incoming, outgoing string, handle func(Event) error) error {
	url := os.Getenv("NATS_URL")
	if url == "" {
		url = nats.DefaultURL
	}
	nc, err := nats.Connect(url, nats.NoReconnect())
	if err != nil {
		return err
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name: "MARKET", Subjects: []string{Requests, Results},
		Storage: jetstream.FileStorage, Retention: jetstream.WorkQueuePolicy,
	})
	if err != nil {
		return err
	}
	consumer, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable: incoming, FilterSubject: incoming, AckPolicy: jetstream.AckExplicitPolicy,
		AckWait: 10 * time.Second, MaxAckPending: 1,
	})
	if err != nil {
		return err
	}
	sub, err := consumer.Consume(func(msg jetstream.Msg) {
		var e Event
		if json.Unmarshal(msg.Data(), &e) != nil || e.OrderID <= 0 || e.UserID <= 0 || e.Amount <= 0 ||
			!validStatus(incoming, e.Status) {
			log.Print("пропущено некорректное событие ", incoming)
			msg.Term()
			return
		}
		if err := handle(e); err != nil {
			log.Print(err)
			msg.NakWithDelay(time.Second)
			return
		}
		if err := msg.Ack(); err != nil {
			log.Print(err)
		}
	}, jetstream.PullMaxMessages(1))
	if err != nil {
		return err
	}
	defer sub.Stop()
	closed := sub.Closed()

	for !nc.IsClosed() {
		err := publishNext(db, js, outgoing)
		if err == sql.ErrNoRows {
			select {
			case <-closed:
				return nats.ErrConnectionClosed
			case <-time.After(150 * time.Millisecond):
			}
		} else if err != nil {
			return err
		}
	}
	return nats.ErrConnectionClosed
}

func validStatus(subject, status string) bool {
	if subject == Requests {
		return status == New
	}
	return status == Finished || status == Cancelled
}

func publishNext(db *sql.DB, js jetstream.JetStream, subject string) error {
	var id int64
	var data []byte
	err := db.QueryRow("SELECT order_id,body FROM outbox ORDER BY order_id LIMIT 1").Scan(&id, &data)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := js.Publish(ctx, subject, data); err != nil {
		return err
	}
	_, err = db.Exec("DELETE FROM outbox WHERE order_id=?", id)
	return err
}
