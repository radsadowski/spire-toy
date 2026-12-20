package main

import (
	"context"
	"log"
	"time"

	pb "github.com/radsawdowski/spire-toy/api/inventory"
	"github.com/radsawdowski/spire-toy/internal/authz"
	"github.com/radsawdowski/spire-toy/internal/portmux"
	"github.com/spiffe/go-spiffe/v2/spiffegrpc/grpccredentials"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"github.com/spiffe/go-spiffe/v2/spiffetls/tlsconfig"
	"github.com/spiffe/go-spiffe/v2/workloadapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// Server that implements UserService
type server struct {
	pb.UnimplementedInventoryServer
}

type x509ContextWatcher struct{}

func (x509ContextWatcher) OnX509ContextUpdate(ctx context.Context, x509Context *workloadapi.X509Context) {
	log.Printf("X509Context updated: %d SVIDs, %d bundles", len(x509Context.SVIDs), len(x509Context.DefaultSVID().Certificates))
}

func (x509ContextWatcher) OnX509ContextWatchError(err error) {}

func (s *server) Reserve(ctx context.Context, req *pb.ReserveRequest) (*pb.ReserveResponse, error) {
	id, ok := grpccredentials.PeerIDFromContext(ctx)
	log.Printf("Reserve peer=%s ok=%v", id, ok)
	log.Printf("Received Reserve request: Sku=%s, Qty=%d", req.Sku, req.Qty)
	return &pb.ReserveResponse{Ok: true}, nil
}

func (s *server) Get(ctx context.Context, req *pb.GetRequest) (*pb.GetResponse, error) {
	log.Printf("Received Get request: Sku=%s", req.Sku)
	return &pb.GetResponse{Available: 10}, nil
}

func main() {
	// chekout is the only SPIFFE ID allowed to call the Reserve and Get methods
	checkout := spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/checkout")
	reporting := spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/reporting")

	checkoutExternalCluster := spiffeid.RequireFromString("spiffe://example.org/customer-a/checkout")

	// policy defines which SPIFFE IDs are allowed to call which gRPC methods
	policy := authz.Policy{
		"/inventory.Inventory/Reserve": {checkout, checkoutExternalCluster},
		"/inventory.Inventory/Get":     {checkout, reporting, checkoutExternalCluster},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	// source obtains the X.509 SVID and bundle from the Workload API
	source, err := workloadapi.NewX509Source(ctx)
	cancel()
	if err != nil {
		log.Fatalf("no SVID within 30s: %v", err)
	}
	defer source.Close()

	go func() {
		var last time.Time
		for range time.Tick(10 * time.Second) {
			log.Println("Checking SVID rotation...")
			svid, err := source.GetX509SVID()
			if err != nil {
				continue
			}
			if na := svid.Certificates[0].NotAfter; !na.Equal(last) {
				log.Printf("SVID rotated notAfter=%s", na)
				last = na
				log.Printf("Full SVID: %+v", svid)
			}
		}
	}()

	// td is the trust domain that is allowed to call the gRPC methods
	td := spiffeid.RequireTrustDomainFromString("example.org")

	// creds is the gRPC server credentials that require mTLS and authorize any SPIFFE ID in the trust domain
	creds := grpccredentials.MTLSServerCredentials(source, source,
		tlsconfig.AuthorizeMemberOf(td))

	// Both servers use the same authz interceptors. The mTLS server also
	// requires a trust-domain SVID; the plaintext server has no credentials,
	// so the interceptor sees no SPIFFE identity and returns Unauthenticated.
	interceptors := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(authz.Unary(policy)),
		grpc.ChainStreamInterceptor(authz.Stream(policy)),
	}

	// srv is the gRPC server that uses the credentials and the authorization policy
	srv := grpc.NewServer(append([]grpc.ServerOption{grpc.Creds(creds)}, interceptors...)...)
	// plainSrv without gates
	plainSrv := grpc.NewServer()
	// plainSrv := grpc.NewServer(interceptors...)

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(srv, healthSrv)
	healthpb.RegisterHealthServer(plainSrv, healthSrv)

	pb.RegisterInventoryServer(srv, &server{})
	pb.RegisterInventoryServer(plainSrv, &server{})

	// One TCP port accepts both mTLS and plaintext gRPC: cmux-style TLS
	// sniffing routes TLS connections to srv and the rest to plainSrv.
	lis, err := portmux.Listen(":8443", 5*time.Second)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	defer lis.Close()

	log.Println("Server running on port 8443")
	log.Println("Accepting mTLS and plaintext gRPC on the same port")

	go func() {
		if err := srv.Serve(lis.TLS); err != nil {
			log.Fatalf("mTLS server failed: %v", err)
		}
	}()
	go func() {
		if err := plainSrv.Serve(lis.Plain); err != nil {
			log.Fatalf("plaintext server failed: %v", err)
		}
	}()

	if err := lis.Serve(); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
