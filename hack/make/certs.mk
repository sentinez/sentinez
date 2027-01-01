# The certificates of the internal mTLS (edge -> centraldata, API server ->
# szshell -> edge); included
# by the root Makefile, before the cmd/*/Makefile whose sz.<service>.cert
# issue them with hack/mkcert-internal.sh. The CA and every certificate
# share one folder (gitignored), which deploy/docker mounts file by file.
SZ_INTERNAL_CERT_DIR ?= $(SZ_ROOT)/deploy/certs/internal

# A CN is the name of the service, identity.* of core/szgrpc/client: the
# name its peers verify its certificate by, and the name of its service
# token (szservicetoken -name). The edges of a cluster share theirs.
SZ_CENTRALDATA_CERT_NAME ?= sentinez.apps.centraldata
SZ_EDGE_CERT_NAME ?= sentinez.dmz.edge
# szctl, the only client the edges let change their settings
SZ_CTL_CERT_NAME ?= sentinez.szctl
# szshell, which reads the edges, and the API server, the only client it lets
# open shells
SZ_SHELL_CERT_NAME ?= sentinez.apps.shell
SZ_APISERVER_CERT_NAME ?= sentinez.apps.apiserver
# names centraldata is reached by besides its CN
SZ_CENTRALDATA_SAN ?= localhost 127.0.0.1
