package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"time"

	pb "github.com/radsawdowski/spire-toy/api/inventory"
	"github.com/spiffe/go-spiffe/v2/spiffegrpc/grpccredentials"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"github.com/spiffe/go-spiffe/v2/spiffetls/tlsconfig"
	"github.com/spiffe/go-spiffe/v2/workloadapi"
	"google.golang.org/grpc"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	source, err := workloadapi.NewX509Source(ctx)
	cancel()
	if err != nil {
		log.Fatalf("no SVID within 30s: %v", err)
	}
	defer source.Close()

	serverID := spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/inventory")

	// changed to invalid to test
	// serverID := spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/invalid")
	// SPIRE works!!!
	// 2026/12/13 12:43:30 Call to Reserve failed: rpc error: code = Unavailable desc = connection error: desc = "transport: authentication handshake failed: unexpected ID "spiffe://example.org/ns/shop/sa/inventory\""

	creds := grpccredentials.MTLSClientCredentials(source, source,
		tlsconfig.AuthorizeID(serverID))
	conn, err := grpc.NewClient("inventory.shop.svc:8443",
		grpc.WithTransportCredentials(creds))
	if err != nil {
		log.Fatalf("failed to connect: %v", err)
	}
	defer conn.Close()
	client := pb.NewInventoryClient(conn)

	log.Println("Connected to inventory service")

	ticker := time.NewTicker(5 * time.Second)

	sCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, os.Kill)
	defer cancel()

	for {
		select {
		case <-ticker.C:
			log.Println("[attacker] Calling Reserve method...")
			resp, err := client.Reserve(context.Background(), &pb.ReserveRequest{Sku: "item-123", Qty: 1})
			if err != nil {
				log.Printf("[attacker] Call to Reserve failed: %v", err)
			} else {
				log.Printf("[attacker] Reserve response: %v", resp)
			}
			resp2, err := client.Get(context.Background(), &pb.GetRequest{Sku: "item-123"})
			if err != nil {
				log.Printf("[attacker] Call to Get failed: %v", err)
			} else {
				log.Printf("[attacker] Get response: %v", resp2)
			}
		case <-sCtx.Done():
			log.Println("Received shutdown signal, exiting...")
			return
		}
	}
}
