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
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// plaintextMode dials without an SVID (no SPIFFE credentials) when PLAINTEXT=true.
func plaintextMode() bool {
	v := os.Getenv("PLAINTEXT")
	return v == "true" || v == "1"
}

func main() {
	inventoryAddr := os.Getenv("INVENTORY_ADDR")
	if inventoryAddr == "" {
		inventoryAddr = "inventory.shop.svc:8443"
	}

	var transport credentials.TransportCredentials
	if plaintextMode() {
		log.Println("PLAINTEXT mode: dialing without an SVID")
		transport = insecure.NewCredentials()
	} else {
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

		transport = grpccredentials.MTLSClientCredentials(source, source,
			tlsconfig.AuthorizeID(serverID))
	}

	conn, err := grpc.NewClient(inventoryAddr,
		grpc.WithTransportCredentials(transport))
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
			log.Println("Calling Reserve method...")
			resp, err := client.Reserve(context.Background(), &pb.ReserveRequest{Sku: "item-123", Qty: 1})
			if err != nil {
				log.Printf("Call to Reserve failed: %v", err)
			} else {
				log.Printf("Reserve response: %v", resp)
			}
		case <-sCtx.Done():
			log.Println("Received shutdown signal, exiting...")
			return
		}
	}
}
