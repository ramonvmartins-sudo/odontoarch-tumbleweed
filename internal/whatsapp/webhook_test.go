package whatsapp

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
)

func TestConnectionStatusLogsOnlyChanges(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer log.SetOutput(os.Stderr)

	s := &Service{}
	for _, st := range []string{"disconnected", "disconnected", "disconnected", "qr", "qr", "connected", "connected", "disconnected"} {
		body := []byte(`{"type":"connection","status":"` + st + `"}`)
		if err := s.HandleWebhook(body); err != nil {
			t.Fatalf("HandleWebhook(%s): %v", st, err)
		}
	}

	got := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := []string{
		"whatsapp: status de conexão -> disconnected",
		"whatsapp: status de conexão -> qr",
		"whatsapp: status de conexão -> connected",
		"whatsapp: status de conexão -> disconnected",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("log:\n%s\nesperado:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
