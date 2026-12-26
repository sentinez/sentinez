module github.com/sentinez/bpf

go 1.27.1

tool github.com/cilium/ebpf/cmd/bpf2go

require (
	github.com/cilium/ebpf v0.22.0
	github.com/quasilyte/go-ruleguard/dsl v0.3.23
)

require golang.org/x/sys v0.43.0 // indirect
