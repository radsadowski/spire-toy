HELM_REPO    = https://spiffe.github.io/helm-charts-hardened/
SPIRE_SERVER = kubectl -n spire exec statefulset/spire-server -c spire-server -- spire-server

kind-up:
	kind create cluster --config kind-config.yaml

spire-install:
	helm upgrade --install --create-namespace -n spire spire-crds spire-crds --repo $(HELM_REPO)
	helm upgrade --install -n spire spire spire --repo $(HELM_REPO) -f deploy/spire-values.yaml --wait

agents:
	$(SPIRE_SERVER) agent list

entries:
	$(SPIRE_SERVER) entry show

kind-down:
	kind delete cluster --name spire-toy

IMAGES = inventory checkout attacker

build:
	for c in $(IMAGES); do docker build --build-arg CMD=$$c -t spire-toy/$$c:dev . ; done

load:
	for c in $(IMAGES); do kind load docker-image --name spire-toy spire-toy/$$c:dev ; done

deployy:
	kubectl apply -f deploy/shop.yaml
	kubectl apply -f deploy/attacker-wrongid.yaml
	kubectl apply -f deploy/rouge.yaml

demo:
	./scripts/demo.sh
