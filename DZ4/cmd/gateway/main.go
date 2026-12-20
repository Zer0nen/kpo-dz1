package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"

	"vyshmarket/internal/api"
)

func proxy(address string) http.Handler {
	target, err := url.Parse(address)
	if err != nil {
		log.Fatal(err)
	}
	p := httputil.NewSingleHostReverseProxy(target)
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Print(err)
		api.Error(w, 502, "сервис недоступен")
	}
	return p
}

func main() {
	mux := http.NewServeMux()
	payments := proxy(api.Env("PAYMENTS_URL", "http://localhost:8082"))
	orders := proxy(api.Env("ORDERS_URL", "http://localhost:8081"))
	mux.Handle("/accounts", payments)
	mux.Handle("/accounts/", payments)
	mux.Handle("/orders", orders)
	mux.Handle("/orders/", orders)
	api.Serve(":8080", mux)
}
