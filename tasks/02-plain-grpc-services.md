# Task 2 — Plain gRPC services (no security)

## Concept
None. This is the baseline you secure later. Keep it small.

## Files you create
- `go.mod`
- `api/inventory.proto` and generated `api/*.pb.go`
- `cmd/inventory/main.go`
- `cmd/checkout/main.go`
- `Dockerfile`
- `deploy/shop.yaml`
- `Makefile` targets `build`, `load`, `deploy`

## Steps

1. `go mod init github.com/<you>/spire-toy`

2. Proto:
   ```proto
   syntax = "proto3";
   package inventory;
   option go_package = "github.com/<you>/spire-toy/api;api";

   service Inventory {
     rpc Reserve(ReserveRequest) returns (ReserveResponse);
     rpc Get(GetRequest) returns (GetResponse);
   }
   message ReserveRequest { string sku = 1; int32 qty = 2; }
   message ReserveResponse { bool ok = 1; }
   message GetRequest { string sku = 1; }
   message GetResponse { int32 available = 1; }
   ```
   Generate:
   ```sh
   protoc --go_out=. --go_opt=paths=source_relative \
          --go-grpc_out=. --go-grpc_opt=paths=source_relative api/inventory.proto
   ```

3. `cmd/inventory/main.go`: `grpc.NewServer()`, register the service, listen
   on `:8443`. Log one line per call.

4. `cmd/checkout/main.go`: dial `inventory.shop.svc:8443` with
   `insecure.NewCredentials()`. Call `Reserve` every 5 s. Log `Reserve OK` or
   the error. Never exit on RPC error.

5. `Dockerfile`:
   ```dockerfile
   FROM golang:1.24 AS build
   ARG CMD
   WORKDIR /src
   COPY . .
   RUN CGO_ENABLED=0 go build -o /out/app ./cmd/${CMD}

   FROM gcr.io/distroless/static
   COPY --from=build /out/app /app
   ENTRYPOINT ["/app"]
   ```
   Use the Go version your toolchain has.

6. `deploy/shop.yaml`: Namespace `shop`; ServiceAccounts `inventory`,
   `checkout`; one Deployment each with `serviceAccountName` set and
   `imagePullPolicy: Never`; Service `inventory` on port 8443.
   No socket mount yet.

7. Makefile:
   ```make
   IMAGES = inventory checkout

   build:
   	for c in $(IMAGES); do docker build --build-arg CMD=$$c -t spire-toy/$$c:dev . ; done

   load:
   	for c in $(IMAGES); do kind load docker-image --name spire-toy spire-toy/$$c:dev ; done

   deploy:
   	kubectl apply -f deploy/shop.yaml
   ```

8. `make build load deploy`.

## Check
- [ ] `kubectl -n shop logs deploy/checkout` prints `Reserve OK` every 5 s.
- [ ] `kubectl -n shop logs deploy/inventory` prints one line per call.
- [ ] `go vet ./...` is clean.

## Pitfalls
- Image tag must match between `docker build`, `kind load`, and the manifest.
- `kind load` must target `--name spire-toy`, not the default cluster.
