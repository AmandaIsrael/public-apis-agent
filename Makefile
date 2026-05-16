.PHONY: run adk adk-web test lint vuln build docker-build docker-up docker-down clean

adk:
	go run ./cmd/adk

adk-web:
	go run ./cmd/adk web webui api

test:
	go test ./...

# lint runs static analysis and dependency vulnerability scanning. govulncheck
# is installed on demand (no need to vendor it) and only flags vulns that the
# program actually reaches in source — so it's cheap and noise-light.
lint:
	go vet ./...
	gofmt -l .
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# vuln runs only the vulnerability scan, useful as a standalone CI gate.
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

build:
	go build -o bin/adk ./cmd/adk

docker-build:
	docker compose build

docker-up:
	docker compose up

docker-down:
	docker compose down

clean:
	rm -rf bin/
