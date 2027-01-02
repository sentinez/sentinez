# Targets for cmd/szapiserver; included by the root Makefile.
# Override the binary name with SENTINEZ_OUT and the image with TAG.
SZAPISERVER_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))

.PHONY: sz.apiserver.build sz.apiserver.run sz.apiserver.image.build
.PHONY: sz.apiserver.cert sz.apiserver.admin.reset

sz.apiserver.build: SENTINEZ_OUT ?= apiserver
sz.apiserver.build:
	@go build -ldflags="$(SZ_LDFLAGS)" -o $(SZAPISERVER_DIR)/bin/$(SENTINEZ_OUT) $(SZAPISERVER_DIR)
	@echo "[DONE]  sz: sz.apiserver ... ok"

sz.apiserver.run: SENTINEZ_OUT ?= apiserver
sz.apiserver.run: sz.apiserver.build
	@$(SZAPISERVER_DIR)/bin/$(SENTINEZ_OUT) --env_file=$(SZAPISERVER_DIR)/.env

# Gives the user of SZ_ADMIN_USERNAME its super admin role and the password of
# SZ_ADMIN_PASSWORD back, when nobody can sign in as one any more.
sz.apiserver.admin.reset: SENTINEZ_OUT ?= apiserver
sz.apiserver.admin.reset: sz.apiserver.build
	@$(SZAPISERVER_DIR)/bin/$(SENTINEZ_OUT) --env_file=$(SZAPISERVER_DIR)/.env \
		--reset_super_admin

sz.apiserver.image.build: TAG ?= sentinez/apiserver
sz.apiserver.image.build:
	@docker buildx build --build-arg SZ_VERSION="$(SZ_VERSION)" \
		-f $(SZAPISERVER_DIR)/Dockerfile -t $(TAG):latest $(SZAPISERVER_DIR)/../..

# Issues $(SZ_APISERVER_CERT_NAME).pem and its key in $(SZ_INTERNAL_CERT_DIR),
# signed by the CA there: who holds them opens shells on the edges, as anyone.
sz.apiserver.cert:
	@$(SZ_ROOT)/hack/mkcert-internal.sh $(SZ_INTERNAL_CERT_DIR) \
		$(SZ_APISERVER_CERT_NAME)
