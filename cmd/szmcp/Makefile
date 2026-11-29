# Targets for cmd/szmcp; included by the root Makefile.
# Override the binary name with SENTINEZ_OUT.
SZMCP_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))

.PHONY: sz.mcp.build sz.mcp.run

sz.mcp.build: SENTINEZ_OUT ?= mcp
sz.mcp.build:
	@go build -ldflags="$(SZ_LDFLAGS)" -o $(SZMCP_DIR)/bin/$(SENTINEZ_OUT) $(SZMCP_DIR)
	@echo "[DONE]  sz: sz.mcp ... ok"

sz.mcp.run: SENTINEZ_OUT ?= mcp
sz.mcp.run: sz.mcp.build
	@$(SZMCP_DIR)/bin/$(SENTINEZ_OUT) --env_file=$(SZMCP_DIR)/.env
