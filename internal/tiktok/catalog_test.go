package tiktok

import (
	"os"
	"strings"
	"testing"

	"LiveFlowStudio/internal/domain"
)

func TestFetchGiftCatalogForUsernameRequiresUsername(t *testing.T) {
	_, err := FetchGiftCatalogForUsername("  @  ")
	if err == nil || !strings.Contains(err.Error(), "username is required") {
		t.Fatalf("expected required username error, got %v", err)
	}
}

func TestSortGiftCatalogByLowestDiamondsThenName(t *testing.T) {
	gifts := []domain.TikTokCatalogItem{
		{ID: "3", Name: "Lion", Coins: 29999},
		{ID: "2", Name: "TikTok", Coins: 1},
		{ID: "1", Name: "Rose", Coins: 1},
		{ID: "4", Name: "Finger Heart", Coins: 5},
	}
	sortGiftCatalog(gifts)
	want := []string{"Rose", "TikTok", "Finger Heart", "Lion"}
	for index, name := range want {
		if gifts[index].Name != name {
			t.Fatalf("gift %d = %q, want %q; sorted=%+v", index, gifts[index].Name, name, gifts)
		}
	}
}

func TestFetchGiftCatalogForUsernameIntegration(t *testing.T) {
	username := os.Getenv("GOLIVE_CATALOG_TEST_USER")
	if username == "" {
		t.Skip("set GOLIVE_CATALOG_TEST_USER to run the TikTok catalog integration test")
	}
	result, err := FetchGiftCatalogForUsername(username)
	if err != nil {
		t.Fatal(err)
	}
	if result.Username == "" || result.RoomID == "" || len(result.Gifts) == 0 {
		t.Fatalf("incomplete username catalog result: %+v", result)
	}
	for index := 1; index < len(result.Gifts); index++ {
		if result.Gifts[index-1].Coins > result.Gifts[index].Coins {
			t.Fatalf("gift catalog is not sorted at index %d: %d > %d", index, result.Gifts[index-1].Coins, result.Gifts[index].Coins)
		}
	}
	t.Logf("loaded %d gifts for @%s, room=%s, online=%t", len(result.Gifts), result.Username, result.RoomID, result.Online)
}
