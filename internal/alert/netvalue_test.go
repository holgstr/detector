package alert

import (
	"context"
	"strings"
	"testing"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestResolveNetValueWallet(t *testing.T) {
	if _, msg := ResolveNetValueWallet(context.Background(), nil, ""); msg != NetValueUsage {
		t.Fatalf("empty %q", msg)
	}
	if _, msg := ResolveNetValueWallet(context.Background(), nil, "all"); msg != NetValueUsage {
		t.Fatalf("all %q", msg)
	}
	w, msg := ResolveNetValueWallet(context.Background(), nil, "Flip")
	if msg != "" || w.Name != "Flipadelphia" {
		t.Fatalf("%+v %q", w, msg)
	}
	addr := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	api := fakeUsers{byName: map[string][]polymarket.UserProfile{
		"newsharp": {{Address: addr, Name: "NewSharp"}},
	}}
	w, msg = ResolveNetValueWallet(context.Background(), api, "NewSharp")
	if msg != "" || w.Address != addr || w.Name != "NewSharp" {
		t.Fatalf("%+v %q", w, msg)
	}
}

func TestFormatNetValue(t *testing.T) {
	got := FormatNetValue("Flipadelphia", 1053394.836011, 12.5)
	if got != "Flipadelphia\nMarket $1,053,394.84\nCash $12.50\nNet $1,053,407.34" {
		t.Fatalf("%q", got)
	}
	if FormatNetValue("  ", 0, 0) != "Wallet\nMarket $0.00\nCash $0.00\nNet $0.00" {
		t.Fatal(FormatNetValue("  ", 0, 0))
	}
}

func TestHelpTextListsNetValue(t *testing.T) {
	if !strings.Contains(HelpText(100), "/netvalue <trader>") {
		t.Fatal(HelpText(100))
	}
}
