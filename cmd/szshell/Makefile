# Targets for cmd/szshell; included by the root Makefile.
# Override the binary name with SENTINEZ_OUT.
SZSHELL_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))

.PHONY: sz.shell.build sz.shell.run

sz.shell.build: SENTINEZ_OUT ?= shell
sz.shell.build:
	@go build -ldflags="$(SZ_LDFLAGS)" -o $(SZSHELL_DIR)/v1/bin/$(SENTINEZ_OUT) $(SZSHELL_DIR)/v1
	@echo "[DONE]  sz: sz.shell ... ok"

sz.shell.run: SENTINEZ_OUT ?= shell
sz.shell.run: sz.shell.build
	@$(SZSHELL_DIR)/v1/bin/$(SENTINEZ_OUT) --env_file=$(SZSHELL_DIR)/v1/.env
