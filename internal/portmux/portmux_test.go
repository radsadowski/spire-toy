package portmux

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/radsawdowski/spire-toy/api/inventory"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

type okInventory struct {
	inventory.UnimplementedInventoryServer
}

func (okInventory) Reserve(context.Context, *inventory.ReserveRequest) (*inventory.ReserveResponse, error) {
	return &inventory.ReserveResponse{Ok: true}, nil
}

func selfSignedCert(t *testing.T) (tls.Certificate, *x509.Certificate) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("creating certificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parsing certificate: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, leaf
}

func TestListenSplitsTLSAndPlaintext(t *testing.T) {
	lis, err := Listen("127.0.0.1:0", 2*time.Second)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(lis.Close)

	plainSrv := grpc.NewServer()
	inventory.RegisterInventoryServer(plainSrv, okInventory{})
	go func() { _ = plainSrv.Serve(lis.Plain) }()
	t.Cleanup(plainSrv.Stop)

	cert, leaf := selfSignedCert(t)
	tlsSrv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{Certificates: []tls.Certificate{cert}})))
	inventory.RegisterInventoryServer(tlsSrv, okInventory{})
	go func() { _ = tlsSrv.Serve(lis.TLS) }()
	t.Cleanup(tlsSrv.Stop)

	go func() { _ = lis.Serve() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	plainConn, err := grpc.NewClient("passthrough:///"+lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("plaintext client: %v", err)
	}
	t.Cleanup(func() { _ = plainConn.Close() })
	if _, err := inventory.NewInventoryClient(plainConn).Reserve(ctx, &inventory.ReserveRequest{Sku: "sku"}); err != nil {
		t.Fatalf("plaintext Reserve: %v", err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	tlsConn, err := grpc.NewClient("passthrough:///"+lis.Addr().String(),
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{RootCAs: pool, ServerName: "localhost"})))
	if err != nil {
		t.Fatalf("TLS client: %v", err)
	}
	t.Cleanup(func() { _ = tlsConn.Close() })
	if _, err := inventory.NewInventoryClient(tlsConn).Reserve(ctx, &inventory.ReserveRequest{Sku: "sku"}); err != nil {
		t.Fatalf("TLS Reserve: %v", err)
	}
}
