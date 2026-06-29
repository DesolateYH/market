package domain

import "strings"

// SMTPConfig holds outbound email settings (single-user: To is the recipient).
type SMTPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	To       string `json:"to"`
	Enabled  bool   `json:"enabled"`
}

// Ready reports whether enough is configured to attempt a send.
func (c SMTPConfig) Ready() bool {
	return c.Enabled &&
		strings.TrimSpace(c.Host) != "" &&
		c.Port > 0 && c.Port <= 65535 &&
		strings.TrimSpace(c.From) != "" &&
		strings.TrimSpace(c.To) != ""
}
