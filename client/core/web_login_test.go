package core

import (
	"errors"
	"strings"
	"testing"
)

func TestLoginErrorsDoNotEchoResponse(t *testing.T) {
	err := loginFailure("<Auth><ErrorCode>20004</ErrorCode><TwfID>dummy-secret</TwfID></Auth>")
	if !errors.Is(err, ErrInvalidCredentials) || strings.Contains(err.Error(), "dummy-secret") {
		t.Fatal("unsafe or ambiguous error")
	}
	if strings.Contains(loginFailure("<html>dummy-secret</html>").Error(), "dummy-secret") {
		t.Fatal("raw response leaked")
	}
}
func TestMalformedLoginResponseIsSafe(t *testing.T) {
	if value := authField([]byte("invalid response"), "TwfID"); value != "" {
		t.Error("accepted invalid login response")
	}
}
