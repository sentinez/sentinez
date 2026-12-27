# Test targets; included by the root Makefile, run from $(SZ_ROOT).

.PHONY: test.cover test.vm bench

# test.cover runs every Go module, as CI does.
test.cover:
	@cd $(SZ_ROOT) && bash ./hack/gotest.sh -cover

# test.vm runs the kernel tests, then the real edge and dataplane, in a VM:
# no root needed (hack/vm/run.sh tells what is).
test.vm:
	@$(SZ_ROOT)/hack/vm/run.sh

# bench runs the benchmarks of the edge request path and writes their
# medians into the README (BENCH_COUNT runs each, 6 by default).
bench:
	@cd $(SZ_ROOT) && bash ./hack/bench.sh $(BENCH_COUNT)
