package domain

import "testing"

func TestSMTPConfigReady(t *testing.T) {
	base := SMTPConfig{
		Enabled: true,
		Host:    "smtp.example.com",
		Port:    587,
		From:    "from@example.com",
		To:      "to@example.com",
	}

	t.Run("ready when fully configured", func(t *testing.T) {
		if !base.Ready() {
			t.Fatal("expected Ready() to be true for a complete config")
		}
	})

	t.Run("port must be within the valid TCP range", func(t *testing.T) {
		cases := []struct {
			port int
			want bool
		}{
			{0, false},
			{-1, false},
			{1, true},
			{587, true},
			{65535, true},
			{65536, false},
			{99999, false},
		}
		for _, tc := range cases {
			cfg := base
			cfg.Port = tc.port
			if got := cfg.Ready(); got != tc.want {
				t.Errorf("Ready() with port %d = %v, want %v", tc.port, got, tc.want)
			}
		}
	})

	t.Run("not ready when disabled or missing fields", func(t *testing.T) {
		disabled := base
		disabled.Enabled = false
		if disabled.Ready() {
			t.Error("expected not ready when disabled")
		}
		noHost := base
		noHost.Host = "  "
		if noHost.Ready() {
			t.Error("expected not ready when host is blank")
		}
	})
}
