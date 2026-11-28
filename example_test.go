package talksign_test

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/talksign/talksign-go"
)

// A backend endpoint that mints a short-lived token for your web or mobile app.
// The secret key (TALKSIGN_API_KEY) never leaves the server.
func ExampleTokensService_Create() {
	client, err := talksign.NewClient() // reads TALKSIGN_API_KEY / TALKSIGN_BASE_URL
	if err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("POST /talksign-token", func(w http.ResponseWriter, r *http.Request) {
		// Check your own user session here first.
		tok, err := client.Tokens.Create(r.Context(), talksign.TokenCreateParams{
			ExpiresIn:      600,
			AllowedOrigins: []string{"https://app.example.com"}, // web apps; omit for native mobile apps
		})
		if err != nil {
			http.Error(w, "could not mint token", http.StatusBadGateway)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"token": tok.Token, "expires_at": tok.ExpiresAt})
	})
}

func ExampleSpeechToSignService_Realtime() {
	client, err := talksign.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	res, err := client.SpeechToSign.Realtime(context.Background(), talksign.SignRequest{
		Text: "Hello! Nice to meet you.", Avatar: "arthur", Language: "asl",
	})
	var low *talksign.InsufficientBalanceError
	switch {
	case errors.As(err, &low):
		log.Fatal("top up your wallet")
	case err != nil:
		log.Fatal(err)
	}
	for _, clip := range res.Data.Playlist {
		if clip.URL != nil {
			log.Println(clip.Gloss, *clip.URL)
		}
	}
}
