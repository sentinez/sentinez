# Targets for cmd/szedge; included by the root Makefile.
# Override the binary name with SENTINEZ_OUT and the image with TAG; SCALE=1
# builds the enterprise features of scale/ in (hack/make/scale.mk).
SZEDGE_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
# SZEDGE_ENV the env file sz.edge.run runs the edge with.
SZEDGE_ENV ?= $(SZEDGE_DIR)/v1/.env

.PHONY: sz.edge.build sz.edge.run sz.edge.standalone sz.edge.image.build \
	sz.edge.cert

sz.edge.build: SENTINEZ_OUT ?= edge
sz.edge.build:
	@go build -tags "$(SZ_GOTAGS)" -ldflags="-s -w" -o $(SZEDGE_DIR)/v1/bin/$(SENTINEZ_OUT) $(SZEDGE_DIR)/v1
	@echo "[DONE]  sz: sz.edge.v1 ... ok"

sz.edge.run: SENTINEZ_OUT ?= edge
sz.edge.run: sz.edge.build
	@$(SZEDGE_DIR)/v1/bin/$(SENTINEZ_OUT) \
		--cert_file=$(SZEDGE_DIR)/v1/is.s6z.io.vn.cert \
		--cert_key_file=$(SZEDGE_DIR)/v1/is.s6z.io.vn.key \
		--proxy_config=$(SZEDGE_DIR)/v1/proxy.yaml \
		--env_file=$(SZEDGE_ENV) \
		--engine=quic

# sz.edge.run as a lone edge serving proxy.yaml, without Consul,
# centraldata nor Kafka (v1/.env.standalone).
sz.edge.standalone: SZEDGE_ENV = $(SZEDGE_DIR)/v1/.env.standalone
sz.edge.standalone: sz.edge.run

sz.edge.image.build: TAG ?= sentinez/edge
sz.edge.image.build:
	@docker buildx build --build-arg SZ_GOTAGS="$(SZ_GOTAGS)" \
		--build-arg SZ_VERSION="$(SZ_VERSION)" \
		-f $(SZEDGE_DIR)/v1/Dockerfile -t $(TAG):latest $(SZEDGE_DIR)/../..

# Issues $(SZ_EDGE_CERT_NAME).pem and its key in $(SZ_INTERNAL_CERT_DIR),
# signed by the CA there (make sz.centraldata.cert creates it if none).
sz.edge.cert:
	@$(SZ_ROOT)/hack/mkcert-internal.sh $(SZ_INTERNAL_CERT_DIR) \
		$(SZ_EDGE_CERT_NAME)
