package server

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/avitamin/gopherspass/internal/domain"
)

const (
	envRunBenchIntegration = "GOPHERSPASS_RUN_BENCH_INTEGRATION"
	benchmarkListItemCount = 100
	benchmarkPassword      = "correct horse battery staple"
)

func BenchmarkStoreCreateUser(b *testing.B) {
	store, ctx := openBenchmarkStore(b)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; b.Loop(); i++ {
		user, err := store.CreateUser(ctx, fmt.Sprintf("bench-user-%d", i), benchmarkPassword)
		if err != nil {
			b.Fatalf("CreateUser() error = %v", err)
		}
		if user == nil || user.ID == "" {
			b.Fatal("CreateUser() returned empty user")
		}
	}
}

func BenchmarkStoreAuthenticateUser(b *testing.B) {
	store, ctx := openBenchmarkStore(b)

	user, err := store.CreateUser(ctx, "bench-auth-user", benchmarkPassword)
	if err != nil {
		b.Fatalf("CreateUser() setup error = %v", err)
	}
	if user == nil {
		b.Fatal("CreateUser() setup returned nil user")
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		authenticatedUser, err := store.AuthenticateUser(ctx, "bench-auth-user", benchmarkPassword)
		if err != nil {
			b.Fatalf("AuthenticateUser() error = %v", err)
		}
		if authenticatedUser == nil || authenticatedUser.ID != user.ID {
			b.Fatalf("AuthenticateUser() = %#v, want user %q", authenticatedUser, user.ID)
		}
	}
}

func BenchmarkStoreCreateItem(b *testing.B) {
	store, ctx := openBenchmarkStore(b)

	user, err := store.CreateUser(ctx, "bench-item-user", benchmarkPassword)
	if err != nil {
		b.Fatalf("CreateUser() setup error = %v", err)
	}

	req := benchmarkCreateItemRequest()

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		item, err := store.CreateItem(ctx, user.ID, req)
		if err != nil {
			b.Fatalf("CreateItem() error = %v", err)
		}
		if item == nil || item.ID == "" {
			b.Fatal("CreateItem() returned empty item")
		}
	}
}

func BenchmarkStoreGetItem(b *testing.B) {
	store, ctx := openBenchmarkStore(b)

	user, err := store.CreateUser(ctx, "bench-get-user", benchmarkPassword)
	if err != nil {
		b.Fatalf("CreateUser() setup error = %v", err)
	}
	item, err := store.CreateItem(ctx, user.ID, benchmarkCreateItemRequest())
	if err != nil {
		b.Fatalf("CreateItem() setup error = %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		fetchedItem, err := store.GetItem(ctx, user.ID, item.ID)
		if err != nil {
			b.Fatalf("GetItem() error = %v", err)
		}
		if fetchedItem == nil || fetchedItem.ID != item.ID {
			b.Fatalf("GetItem() = %#v, want item %q", fetchedItem, item.ID)
		}
	}
}

func BenchmarkStoreListItems(b *testing.B) {
	store, ctx := openBenchmarkStore(b)

	user, err := store.CreateUser(ctx, "bench-list-user", benchmarkPassword)
	if err != nil {
		b.Fatalf("CreateUser() setup error = %v", err)
	}

	for i := 0; i < benchmarkListItemCount; i++ {
		req := benchmarkCreateItemRequest()
		req.Ciphertext = fmt.Sprintf("ciphertext-%d", i)
		req.Nonce = fmt.Sprintf("nonce-%d", i)

		if _, err := store.CreateItem(ctx, user.ID, req); err != nil {
			b.Fatalf("CreateItem() seed error = %v", err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		items, err := store.ListItems(ctx, user.ID)
		if err != nil {
			b.Fatalf("ListItems() error = %v", err)
		}
		if len(items) != benchmarkListItemCount {
			b.Fatalf("ListItems() length = %d, want %d", len(items), benchmarkListItemCount)
		}
	}
}

func openBenchmarkStore(b *testing.B) (*Store, context.Context) {
	b.Helper()

	if os.Getenv(envRunBenchIntegration) != "1" {
		b.Skipf("%s=1 is required to run integration benchmarks", envRunBenchIntegration)
	}

	db := openIntegrationDB(b)
	b.Cleanup(func() {
		_ = db.Close()
	})

	ctx := context.Background()
	resetIntegrationSchema(b, ctx, db)

	return newStore(db), ctx
}

func benchmarkCreateItemRequest() domain.CreateItemRequest {
	return domain.CreateItemRequest{
		Type:       domain.ItemTypeText,
		Ciphertext: "ciphertext-1",
		Nonce:      "nonce-1",
	}
}
