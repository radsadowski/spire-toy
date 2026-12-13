package authz

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/radsawdowski/spire-toy/api/inventory"
	"github.com/spiffe/go-spiffe/v2/bundle/x509bundle"
	"github.com/spiffe/go-spiffe/v2/spiffegrpc/grpccredentials"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"github.com/spiffe/go-spiffe/v2/spiffetls/tlsconfig"
	"github.com/spiffe/go-spiffe/v2/svid/x509svid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const (
	unaryMethod  = "/inventory.Inventory/Reserve"
	streamMethod = "/inventory.Watch/Watch"
)

var checkoutID = spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/checkout")
var reportingID = spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/reporting")

// --- fake gRPC services -----------------------------------------------------

// fakeInventoryServer implements the generated InventoryServer (unary calls).
type fakeInventoryServer struct {
	inventory.UnimplementedInventoryServer
}

func (fakeInventoryServer) Reserve(ctx context.Context, req *inventory.ReserveRequest) (*inventory.ReserveResponse, error) {
	return &inventory.ReserveResponse{Ok: true}, nil
}

// watchService is the HandlerType for the hand-rolled streaming service. The
// generated proto has no streaming RPC, so the stream interceptor is exercised
// through this second service registered on the same server.
type watchService interface{}

var watchServiceDesc = grpc.ServiceDesc{
	ServiceName: "inventory.Watch",
	HandlerType: (*watchService)(nil),
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "Watch",
			Handler:       watchStreamHandler,
			ServerStreams: true,
			ClientStreams: true,
		},
	},
}

func watchStreamHandler(srv any, stream grpc.ServerStream) error {
	if err := stream.RecvMsg(&inventory.ReserveRequest{}); err != nil {
		return err
	}
	return stream.SendMsg(&inventory.ReserveResponse{Ok: true})
}

// --- mini test CA -----------------------------------------------------------

type testCA struct {
	td   spiffeid.TrustDomain
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newTestCA(t *testing.T) *testCA {
	t.Helper()
	td := spiffeid.RequireTrustDomainFromString("example.org")
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating CA key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("creating CA certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parsing CA certificate: %v", err)
	}
	return &testCA{td: td, cert: cert, key: key}
}

func (ca *testCA) bundle() *x509bundle.Bundle {
	b := x509bundle.New(ca.td)
	b.AddX509Authority(ca.cert)
	return b
}

func (ca *testCA) createSVID(t *testing.T, id string) *x509svid.SVID {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating key for %s: %v", id, err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: id},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		URIs: []*url.URL{{
			Scheme: "spiffe",
			Host:   ca.td.String(),
			Path:   spiffeid.RequireFromString(id).Path(),
		}},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatalf("creating SVID for %s: %v", id, err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parsing SVID for %s: %v", id, err)
	}
	return &x509svid.SVID{
		ID:           spiffeid.RequireFromString(id),
		Certificates: []*x509.Certificate{leaf},
		PrivateKey:   key,
	}
}

// --- in-process gRPC rig ----------------------------------------------------

// newRig starts a real in-process gRPC server with the given policy and the
// authz interceptors installed, then dials it as a client carrying the given
// SPIFFE ID. The whole TLS handshake flows through grpccredentials, so the
// peer identity reaching the interceptors is exactly what production sees.
func newRig(t *testing.T, policy Policy, clientID string) *grpc.ClientConn {
	t.Helper()

	ca := newTestCA(t)
	bundle := ca.bundle()
	serverSVID := ca.createSVID(t, "spiffe://example.org/ns/shop/sa/inventory")

	serverCreds := grpccredentials.MTLSServerCredentials(serverSVID, bundle, tlsconfig.AuthorizeAny())
	srv := grpc.NewServer(
		grpc.Creds(serverCreds),
		grpc.ChainUnaryInterceptor(Unary(policy)),
		grpc.ChainStreamInterceptor(Stream(policy)),
	)
	inventory.RegisterInventoryServer(srv, fakeInventoryServer{})
	srv.RegisterService(&watchServiceDesc, struct{}{})

	lis := bufconn.Listen(1 << 20)
	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(func() {
		srv.Stop()
		lis.Close()
	})

	clientSVID := ca.createSVID(t, clientID)
	clientCreds := grpccredentials.MTLSClientCredentials(clientSVID, bundle, tlsconfig.AuthorizeAny())
	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(clientCreds),
	)
	if err != nil {
		t.Fatalf("creating client: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	return conn
}

// --- tests -----------------------------------------------------------------

func TestUnary(t *testing.T) {
	t.Run("when the caller is allowed, it proceeds to the handler", func(t *testing.T) {
		policy := Policy{unaryMethod: {checkoutID}}
		conn := newRig(t, policy, checkoutID.String())
		client := inventory.NewInventoryClient(conn)

		resp, err := client.Reserve(context.Background(), &inventory.ReserveRequest{Sku: "sku-1", Qty: 2})
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if !resp.Ok {
			t.Fatal("expected resp.Ok to be true")
		}
	})

	t.Run("when the caller is not in the policy, it returns PermissionDenied", func(t *testing.T) {
		policy := Policy{unaryMethod: {checkoutID}}
		conn := newRig(t, policy, reportingID.String())
		client := inventory.NewInventoryClient(conn)

		_, err := client.Reserve(context.Background(), &inventory.ReserveRequest{Sku: "sku-1", Qty: 2})
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("expected PermissionDenied, got %v", err)
		}
	})

	t.Run("when the context has no peer identity, it returns Unauthenticated", func(t *testing.T) {
		policy := Policy{unaryMethod: {checkoutID}}
		interceptor := Unary(policy)
		info := &grpc.UnaryServerInfo{FullMethod: unaryMethod}
		handler := func(ctx context.Context, req any) (any, error) { return &inventory.ReserveResponse{Ok: true}, nil }

		_, err := interceptor(context.Background(), &inventory.ReserveRequest{}, info, handler)
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("when the method is the health check, it bypasses policy without a peer", func(t *testing.T) {
		policy := Policy{unaryMethod: {checkoutID}}
		interceptor := Unary(policy)
		info := &grpc.UnaryServerInfo{FullMethod: healthCheck}
		handler := func(ctx context.Context, req any) (any, error) { return &inventory.ReserveResponse{Ok: true}, nil }

		resp, err := interceptor(context.Background(), &inventory.ReserveRequest{}, info, handler)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if !resp.(*inventory.ReserveResponse).Ok {
			t.Fatal("expected the handler result")
		}
	})
}

func TestStream(t *testing.T) {
	t.Run("when the caller is allowed, it proceeds to the handler", func(t *testing.T) {
		policy := Policy{streamMethod: {checkoutID}}
		conn := newRig(t, policy, checkoutID.String())

		cs, err := conn.NewStream(context.Background(), &grpc.StreamDesc{
			StreamName:    "Watch",
			ServerStreams: true,
			ClientStreams: true,
		}, streamMethod)
		if err != nil {
			t.Fatalf("opening stream: %v", err)
		}
		if err := cs.SendMsg(&inventory.ReserveRequest{Sku: "sku-1"}); err != nil {
			t.Fatalf("sending: %v", err)
		}
		if err := cs.CloseSend(); err != nil {
			t.Fatalf("closing send: %v", err)
		}
		if err := cs.RecvMsg(new(inventory.ReserveResponse)); err != nil {
			t.Fatalf("expected a response, got %v", err)
		}
	})

	t.Run("when the caller is not allowed, it returns PermissionDenied", func(t *testing.T) {
		policy := Policy{streamMethod: {checkoutID}}
		conn := newRig(t, policy, reportingID.String())

		cs, err := conn.NewStream(context.Background(), &grpc.StreamDesc{
			StreamName:    "Watch",
			ServerStreams: true,
			ClientStreams: true,
		}, streamMethod)
		if err != nil {
			t.Fatalf("opening stream: %v", err)
		}
		if err := cs.SendMsg(&inventory.ReserveRequest{Sku: "sku-1"}); err != nil {
			t.Fatalf("sending: %v", err)
		}
		err = cs.RecvMsg(new(inventory.ReserveResponse))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("expected PermissionDenied, got %v", err)
		}
	})
}
