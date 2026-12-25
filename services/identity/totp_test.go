package main

import (
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1.
func TestTOTPVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "94287082", 1111111109: "07081804", 1111111111: "14050471",
		1234567890: "89005924", 2000000000: "69279037", 20000000000: "65353130",
	} {
		if got := hotp(secret, unix/30, 8); got != want {
			t.Errorf("t=%d: %s, want %s", unix, got, want)
		}
	}
}

func TestTOTPWindow(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(3000, 0)
	step := now.Unix() / 30
	for offset, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		got, ok := matchTOTP(secret, hotp(secret, step+offset, 6), now)
		if ok != want || (ok && got != step+offset) {
			t.Errorf("offset %d: ok=%v step=%d", offset, ok, got)
		}
	}
	if _, ok := matchTOTP(secret, "", now); ok {
		t.Error("empty code accepted")
	}
}
