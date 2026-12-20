HELM_REPO    = https://spiffe.github.io/helm-charts-hardened/
SPIRE_SERVER = kubectl -n spire exec statefulset/spire-server -c spire-server -- spire-server
MOTHERSHIP_NAME = mothership
MOTHERSHIP_CTX  = kind-$(MOTHERSHIP_NAME)

kind-up:
	kind create cluster --config kind-config.yaml --name $(MOTHERSHIP_NAME)

spire-install:
	helm --kube-context $(MOTHERSHIP_CTX) upgrade --install --create-namespace -n spire spire-crds spire-crds --repo $(HELM_REPO)
	helm --kube-context $(MOTHERSHIP_CTX) upgrade --install -n spire spire spire --repo $(HELM_REPO) -f deploy/spire-values.yaml --wait

kind-down:
	kind delete cluster --name $(MOTHERSHIP_NAME)

agents:
	$(SPIRE_SERVER) agent list

entries:
	$(SPIRE_SERVER) entry show

CUSTOMER_NAME  ?= customer
CUSTOMER_CTX    ?= kind-$(CUSTOMER_NAME)
CUSTOMER_VALUES = deploy/customer/spire-agent-values.yaml

customer-kind-up:
	kind create cluster --config kind-customer-config.yaml --name $(CUSTOMER_NAME)

customer-crds:
	helm --kube-context $(CUSTOMER_CTX) upgrade --install --create-namespace -n spire spire-crds spire-crds --repo $(HELM_REPO) --wait

customer-install: customer-crds
	helm --kube-context $(CUSTOMER_CTX) upgrade --install -n spire agent-customer spire --repo $(HELM_REPO) --create-namespace --values $(CUSTOMER_VALUES) --wait

customer-join-token:
	@: "$${TOKEN:?Set TOKEN to the join token from Task 10.}"
	@kubectl --context $(CUSTOMER_CTX) -n spire patch daemonset agent-customer \
		--type=json -p='[{"op":"replace","path":"/spec/template/spec/containers/0/args","value":["-config","/opt/spire/conf/agent/agent.conf","-joinToken","'$(TOKEN)'"]}]'
	@kubectl --context $(CUSTOMER_CTX) -n spire rollout status ds/agent-customer

customer-kind-down:
	kind delete cluster --name $(CUSTOMER_NAME)


IMAGES = inventory checkout attacker

build:
	for c in $(IMAGES); do docker build --build-arg CMD=$$c -t spire-toy/$$c:dev . ; done

load:
	for c in $(IMAGES); do kind load docker-image --name $(MOTHERSHIP_NAME) spire-toy/$$c:dev ; done

customer-load:
	for c in $(IMAGES); do kind load docker-image --name $(CUSTOMER_NAME) spire-toy/$$c:dev ; done

deployy:
	kubectl apply -f deploy/shop.yaml
	kubectl apply -f deploy/attacker-wrongid.yaml
	kubectl apply -f deploy/rouge.yaml
	kubectl apply -f deploy/plaintext.yaml

demo:
	./scripts/demo.sh

down:
	kind delete cluster --name $(MOTHERSHIP_NAME)
	kind delete cluster --name $(CUSTOMER_NAME)
