package mobilesasa_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ClayMichael2004/apinot/internal/config"
	"github.com/ClayMichael2004/apinot/internal/model"
	"github.com/ClayMichael2004/apinot/internal/providers"
	"github.com/ClayMichael2004/apinot/internal/providers/mobilesasa"
)

func TestMobileSasaHTTPFixtures(t *testing.T) {
	tests := []struct {
		name           string
		status         int
		body           string
		expectedStatus model.StatusLevel
	}{
		{"Healthy SMS and wallet", http.StatusOK, `{"success":true,"data":{"sms_balance":1200,"wallet_balance":450.5}}`, model.StatusOK},
		{"Low units warn", http.StatusOK, `{"success":true,"data":{"sms_balance":120,"wallet_balance":450.5}}`, model.StatusWarn},
		{"Depleted critical", http.StatusOK, `{"success":true,"data":{"sms_balance":0,"wallet_balance":0}}`, model.StatusCritical},
		{"401 Unauthorized critical", http.StatusUnauthorized, `{"success":false,"message":"Unauthorized"}`, model.StatusCritical},
		{"Malformed JSON critical", http.StatusOK, `broken`, model.StatusCritical},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			dir := t.TempDir()
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("MOBILESASA_TOKEN=mbs_token_12345\n"), 0644)

			p := &mobilesasa.MobileSasaProvider{}
			res, err := p.CheckWithBaseURL(&providers.CheckContext{
				Ctx:      context.Background(),
				Client:   server.Client(),
				Resolver: config.NewSecretResolver(dir),
				Config:   config.ProviderConfig{MinUnits: 300},
			}, server.URL)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if res.Status != tc.expectedStatus {
				t.Fatalf("expected %s, got %s (details=%q err=%q)", tc.expectedStatus, res.Status, res.Details, res.Error)
			}
			if tc.status == http.StatusOK && tc.body != `broken` && len(res.Balances) != 2 {
				t.Fatalf("expected 2 structured balance metrics, got %+v", res.Balances)
			}
		})
	}
}

func TestMobileSasaKESThresholds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"data":{"sms_balance":900,"wallet_balance":150.0}}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("MOBILESASA_TOKEN=mbs_tok_12345\n"), 0644)

	p := &mobilesasa.MobileSasaProvider{}
	res, err := p.CheckWithBaseURL(&providers.CheckContext{
		Ctx:      context.Background(),
		Client:   srv.Client(),
		Resolver: config.NewSecretResolver(dir),
		Config: config.ProviderConfig{
			MinUnits:      300,
			MinBalanceKES: 500,
		},
	}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != model.StatusWarn {
		t.Fatalf("expected StatusWarn when KES wallet 150 < MinBalanceKES 500, got %s", res.Status)
	}
}
