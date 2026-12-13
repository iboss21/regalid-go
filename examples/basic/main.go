// Example: create a session, then verify webhooks in an HTTP handler.
package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"

	regalid "github.com/iboss21/regalid-go"
	"github.com/iboss21/regalid-go/webhook"
)

func main() {
	rid := regalid.New(os.Getenv("REGALID_SECRET_KEY"))

	http.HandleFunc("/start-verification", func(w http.ResponseWriter, r *http.Request) {
		s, err := rid.Sessions.Create(r.Context(), &regalid.SessionCreateParams{
			Reference: "user_42",
			ReturnURL: "https://example.com/verified",
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"url": *s.URL})
	})

	http.HandleFunc("/webhooks/regalid", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		ev, err := webhook.ConstructEvent(raw, r.Header.Get(webhook.SignatureHeader), os.Getenv("REGALID_WEBHOOK_SECRET"))
		if err != nil {
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		var s regalid.Session
		_ = json.Unmarshal(ev.Data, &s)
		log.Printf("%s: %s is %s", ev.Event, s.ID, s.Status)
		w.WriteHeader(http.StatusOK)
	})

	log.Fatal(http.ListenAndServe(":8000", nil))
}
