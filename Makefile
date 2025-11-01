CROSSPLANE ?= ~/.asdf/shims/kubectl-crossplane

generate:
	go generate ./...

build:
	docker build . --quiet --platform=linux/amd64 --tag runtime-amd64
	${CROSSPLANE} xpkg build --package-root=package --embed-runtime-image=runtime-amd64 --package-file=function-amd64.xpkg

render:
	@for file in examples/xr-*.yaml; do \
		echo ""; \
		echo "Rendering $$file..."; \
		BASENAME=$$(basename "$$file"); \
		${CROSSPLANE} render \
			"$$file" \
			--include-full-xr --include-function-results --include-context \
			apis/composition.yaml \
			examples/functions.yaml > golden/$$BASENAME; \
	done

render-debug-context:
	${CROSSPLANE} render examples/xr-correct-regions.yaml \
	apis/composition-debug-context.yaml \
	examples/functions-debug-context.yaml \


debug:
	go run . --insecure --debug
