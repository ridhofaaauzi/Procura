package auth_test

import (
	"strings"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/platform/auth"
)

func TestTOTPGenerateVerifyAndRecoveryCodes(t *testing.T) {
	secret, err := auth.GenerateTOTPSecret()
	if err != nil || len(secret) < 16 {
		t.Fatalf("GenerateTOTPSecret failed: %q %v", secret, err)
	}
	uri := auth.BuildOTPAuthURI("Procura", "admin@procura.id", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected otpauth uri: %s", uri)
	}

	now := time.Unix(1700000000, 0).UTC()
	code, err := auth.ComputeTOTP(secret, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("ComputeTOTP: %q %v", code, err)
	}
	if !auth.VerifyTOTP(secret, code, now) {
		t.Fatalf("expected valid TOTP at exact time")
	}
	if !auth.VerifyTOTP(secret, code, now.Add(25*time.Second)) {
		t.Fatalf("expected valid TOTP within ±1 step skew")
	}
	if auth.VerifyTOTP(secret, code, now.Add(120*time.Second)) {
		t.Fatalf("expected expired TOTP outside skew window")
	}
	if auth.VerifyTOTP(secret, "000000", now) && code != "000000" {
		t.Fatalf("expected wrong TOTP to fail")
	}

	plain, hashes, err := auth.GenerateRecoveryCodes(8)
	if err != nil || len(plain) != 8 || len(hashes) != 8 {
		t.Fatalf("GenerateRecoveryCodes: %v", err)
	}
	rem, ok := auth.ConsumeRecoveryCode(plain[2], hashes)
	if !ok || len(rem) != 7 {
		t.Fatalf("expected recovery code to match once")
	}
	if _, ok := auth.ConsumeRecoveryCode(plain[2], rem); ok {
		t.Fatalf("expected reused recovery code to be rejected")
	}
}
