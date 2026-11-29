.PHONY: lint lint-go lint-js

lint: lint-go lint-js

lint-go:
	golangci-lint run ./...

lint-js:
	npm run lint
