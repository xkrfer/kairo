package bridge

import (
	"context"
	"errors"
	"testing"
)

func TestMemoryKeychainCRUDAndValidation(t *testing.T) {
	store := NewMemoryKeychain()
	ctx := context.Background()
	if err := store.Set(ctx, "translation.openai", "sk-test-value"); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, "translation.openai")
	if err != nil || got != "sk-test-value" {
		t.Fatalf("get = %q err=%v", got, err)
	}
	if err := store.Delete(ctx, "translation.openai"); err != nil {
		t.Fatal(err)
	}
	got, err = store.Get(ctx, "translation.openai")
	if err != nil || got != "" {
		t.Fatalf("after delete = %q err=%v", got, err)
	}
	if err := store.Delete(ctx, "missing"); err != nil {
		t.Fatalf("deleting missing account must succeed: %v", err)
	}
	if err := store.Set(ctx, "", "x"); !errors.Is(err, ErrKeychainInvalid) {
		t.Fatalf("empty account err = %v", err)
	}
	if err := store.Set(ctx, "acct", ""); !errors.Is(err, ErrKeychainInvalid) {
		t.Fatalf("empty value err = %v", err)
	}
	if _, err := store.Get(ctx, ""); !errors.Is(err, ErrKeychainInvalid) {
		t.Fatalf("get empty account err = %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.Set(cancelled, "acct", "x"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled set err = %v", err)
	}
}

func TestLoginItemUpdateReportsApprovalSeparately(t *testing.T) {
	for _, tc := range []struct {
		enabled bool
		code    int32
		want    error
	}{
		{true, 0, nil}, {false, 0, nil}, {true, 2, ErrLoginApproval}, {true, -1, ErrLoginItem},
	} {
		err := updateLoginItem(func(enabled int32) int32 {
			if (enabled == 1) != tc.enabled {
				t.Fatal("wrong login request")
			}
			return tc.code
		}, tc.enabled)
		if !errors.Is(err, tc.want) {
			t.Errorf("code %d returned %v", tc.code, err)
		}
	}
}
