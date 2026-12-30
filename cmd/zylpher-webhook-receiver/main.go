package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const maxEventBytes = 1 << 20

func main() {
	retry := flag.String("retry-absent", "", "allow one delivery again only after confirming it was not accepted")
	skip := flag.String("skip", "", "abandon an unresolved delivery without resending")
	list := flag.Bool("pending", false, "list pending integration deliveries")
	flag.Parse()
	if flag.NArg() != 0 || *retry != "" && *skip != "" || *list && (*retry != "" || *skip != "") {
		log.Fatal("invalid arguments")
	}
	route, err := loadIntegration(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	secret := os.Getenv("ZYLPHER_WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("ZYLPHER_WEBHOOK_SECRET is required")
	}
	db, err := sql.Open("sqlite", "events.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	handler, err := receiverWithIntegration(ctx, db, []byte(secret), route)
	cancel()
	if err != nil {
		log.Fatal("could not initialize webhook store")
	}
	// Acquire the listener before starting work or resolving an uncertain
	// delivery. An operator must stop the running receiver first.
	listener, err := net.Listen("tcp", "127.0.0.1:7361")
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	if *list || *retry != "" || *skip != "" {
		if route == nil || route.resolve(context.Background(), db, *retry, *skip, os.Stdout) != nil {
			log.Fatal("could not resolve integration delivery")
		}
		return
	}
	if route != nil {
		go route.run(context.Background(), db)
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	log.Fatal(server.Serve(listener))
}

func newReceiver(ctx context.Context, db *sql.DB, secret []byte) (http.Handler, error) {
	return receiverWithIntegration(ctx, db, secret, nil)
}

func receiverWithIntegration(ctx context.Context, db *sql.DB, secret []byte, route *integration) (http.Handler, error) {
	// ponytail: one SQLite connection serializes writes; revisit if insertion latency limits delivery.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `
		PRAGMA synchronous = FULL;
		CREATE TABLE IF NOT EXISTS events (
			digest BLOB PRIMARY KEY,
			body BLOB NOT NULL,
			received_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`); err != nil {
		return nil, err
	}
	if route != nil {
		if err := initQueue(ctx, db); err != nil {
			return nil, err
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventBytes))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write(body)
		signature, ok := strings.CutPrefix(r.Header.Get("X-Zylpher-Signature"), "sha256=")
		rawSignature, err := hex.DecodeString(signature)
		if !ok || err != nil || !hmac.Equal(rawSignature, mac.Sum(nil)) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !json.Valid(body) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		digest := sha256.Sum256(body)
		if err := route.record(r.Context(), db, digest, body); err != nil {
			log.Print("webhook store write failed")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux, nil
}
