package resolver

import (
	"context"
	"golang.zx2c4.com/wireguard/tun/tuntest"
	"testing"
)

func TestPublicOnionRequiresVerifiedPlatform(t *testing.T) {
	capture := tuntest.NewChannelTUN()
	<-capture.TUN().Events() // initial EventUp
	if RunOnion(context.Background(), capture.TUN(), OnionPlatform{}) == nil {
		t.Fatal("missing platform accepted")
	}
	select {
	case _, open := <-capture.TUN().Events():
		if open {
			t.Fatal("capture still open")
		}
	default:
		t.Fatal("capture was not closed")
	}
}
