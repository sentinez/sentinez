# Targets for cmd/szctl; included by the root Makefile.
# Override the binary name with SENTINEZ_OUT.
SZCTL_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))

.PHONY: sz.ctl.build sz.ctl.cert

sz.ctl.build: SENTINEZ_OUT ?= szctl
sz.ctl.build:
	@go build -ldflags="$(SZ_LDFLAGS)" -o $(SZCTL_DIR)/bin/$(SENTINEZ_OUT) $(SZCTL_DIR)
	@echo "[DONE]  sz: sz.ctl ... ok"

# Issues $(SZ_CTL_CERT_NAME).pem and its key in $(SZ_INTERNAL_CERT_DIR),
# signed by the CA there: who holds them writes every setting of the edges.
sz.ctl.cert:
	@$(SZ_ROOT)/hack/mkcert-internal.sh $(SZ_INTERNAL_CERT_DIR) \
		$(SZ_CTL_CERT_NAME)
