package identity

import "testing"

func TestPasswordHashRoundTrip(t *testing.T) {
	encoded, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if encoded == "correct horse battery staple" {
		t.Fatal("password was not hashed")
	}
	valid, err := VerifyPassword(encoded, "correct horse battery staple")
	if err != nil || !valid {
		t.Fatalf("VerifyPassword() = %v, %v; want true, nil", valid, err)
	}
	valid, err = VerifyPassword(encoded, "wrong password value")
	if err != nil || valid {
		t.Fatalf("VerifyPassword(wrong) = %v, %v; want false, nil", valid, err)
	}
}

func TestPasswordValidation(t *testing.T) {
	if _, err := HashPassword("too-short"); err == nil {
		t.Fatal("HashPassword() expected length error")
	}
}
