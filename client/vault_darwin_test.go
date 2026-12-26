//go:build darwin && cgo

package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestMacKeychainRoundTrip(t *testing.T) {
	if os.Getenv("HTU_TEST_KEYCHAIN") != "1" {
		t.Skip("optional local Keychain integration test")
	}
	v := macVault{fmt.Sprintf("com.github.havensky-stack.htu-vpn.test.%d", time.Now().UnixNano())}
	before, err := v.load()
	if err != nil || before != nil {
		t.Fatalf("unexpected initial state: %v", err)
	}
	if err := v.save([]byte("dummy-test-value")); err != nil {
		t.Fatal(err)
	}
	defer v.forget()
	data, err := v.load()
	if err != nil || string(data) != "dummy-test-value" {
		t.Fatalf("read failed: %v", err)
	}
	if err := v.forget(); err != nil {
		t.Fatal(err)
	}
	after, err := v.load()
	if err != nil || after != nil {
		t.Fatalf("failed to delete: %v", err)
	}
}
