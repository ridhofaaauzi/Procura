package auth

import (
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	h, err := HashPassword("rahasia-panjang-123")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword("rahasia-panjang-123", h); !ok {
		t.Fatal("password benar ditolak")
	}
	if ok, _ := VerifyPassword("salah", h); ok {
		t.Fatal("password salah diterima")
	}
	h2, _ := HashPassword("rahasia-panjang-123")
	if h == h2 {
		t.Fatal("salt harus acak")
	}
}

func TestTokenRoundTrip(t *testing.T) {
	iss := NewTokenIssuer("secret-secret-secret-secret-secret-1", time.Minute)
	want := Principal{UserID: "u1", OrgID: "o1", MembershipID: "m1"}
	tok, _, err := iss.Issue(want, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := iss.Parse(tok)
	if err != nil || got != want {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestTokenRejectsExpiredAndTampered(t *testing.T) {
	iss := NewTokenIssuer("secret-secret-secret-secret-secret-1", time.Minute)
	expired, _, _ := iss.Issue(Principal{UserID: "u"}, time.Now().Add(-time.Hour))
	if _, err := iss.Parse(expired); err == nil {
		t.Fatal("token kedaluwarsa diterima")
	}
	other := NewTokenIssuer("secret-lain-secret-lain-secret-lain", time.Minute)
	tok, _, _ := other.Issue(Principal{UserID: "u"}, time.Now())
	if _, err := iss.Parse(tok); err == nil {
		t.Fatal("token dengan secret lain diterima")
	}
}
