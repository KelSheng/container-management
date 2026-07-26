package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "correct-horse-battery-staple" {
		t.Fatal("HashPassword returned the plaintext unchanged")
	}
	if !VerifyPassword(hash, "correct-horse-battery-staple") {
		t.Error("VerifyPassword(correct password) = false, want true")
	}
}

func TestVerifyPassword_WrongPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Error("VerifyPassword(wrong password) = true, want false")
	}
}

func TestVerifyPassword_EmptyHash(t *testing.T) {
	if VerifyPassword("", "anything") {
		t.Error("VerifyPassword(empty hash) = true, want false")
	}
}

func TestHashPassword_DifferentHashesEachTime(t *testing.T) {
	h1, err := HashPassword("same-input")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	h2, err := HashPassword("same-input")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if h1 == h2 {
		t.Error("HashPassword produced identical hashes for two calls (bcrypt salt not applied?)")
	}
}
