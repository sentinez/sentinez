# Targets for cmd/szshell; included by the root Makefile.
# Override the binary name with SENTINEZ_OUT.
SZSHELL_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))

.PHONY: sz.shell.build sz.shell.run sz.shell.sandbox.image.build

sz.shell.build: SENTINEZ_OUT ?= shell
sz.shell.build:
	@go build -ldflags="$(SZ_LDFLAGS)" -o $(SZSHELL_DIR)/v1/bin/$(SENTINEZ_OUT) $(SZSHELL_DIR)/v1
	@echo "[DONE]  sz: sz.shell ... ok"

sz.shell.run: SENTINEZ_OUT ?= shell
sz.shell.run: sz.shell.build
	@$(SZSHELL_DIR)/v1/bin/$(SENTINEZ_OUT) --env_file=$(SZSHELL_DIR)/v1/.env

# The image of the sandboxes (SZ_SHELL_IMAGE), not the one of szshell.
sz.shell.sandbox.image.build: TAG ?= sentinez/shell
sz.shell.sandbox.image.build:
	@docker buildx build --load --build-arg SZ_VERSION="$(SZ_VERSION)" \
		-f $(SZ_ROOT)/deploy/shell/Dockerfile -t $(TAG):latest $(SZ_ROOT)
