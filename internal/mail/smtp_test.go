package mail

import "testing"

func TestSMTPConfiguration(t *testing.T) {
	if s, err := New(SMTP{}, false); s != nil || err != nil {
		t.Fatal("empty config must disable delivery")
	}
	local := SMTP{Mode: "local", Address: "127.0.0.1:1025", From: "zelior@example.test"}
	if _, err := New(local, true); err != nil {
		t.Fatal(err)
	}
	if _, err := New(local, false); err == nil {
		t.Fatal("production accepted plaintext")
	}
	for _, change := range []func(*SMTP){
		func(s *SMTP) { s.Address = "smtp.example.test:25" },
		func(s *SMTP) { s.Username = "name"; s.Password = "password" },
		func(s *SMTP) { s.From += "\r\nBcc: x@example.test" },
		func(s *SMTP) { s.Mode = "unknown" },
	} {
		s := local
		change(&s)
		if _, err := New(s, true); err == nil {
			t.Fatal("unsafe configuration accepted")
		}
	}
	local.Mode = "starttls"
	sender, err := New(local, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []Message{{To: "user@example.test", Subject: "X\nBcc: other@example.test"}, {To: "Name <user@example.test>"}} {
		if err := sender.Send(t.Context(), m); err == nil || err.Error() != "invalid mail headers" {
			t.Fatalf("expected header rejection, got %v", err)
		}
	}
}
