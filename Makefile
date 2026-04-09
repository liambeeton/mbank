REPO_NAME = go-grpc-over-mtls
REPO = github.com/liambeeton/go-grpc-over-mtls
CLIENT_NAME = ${REPO_NAME}-client
CLIENT_IMAGE = github.com/liambeeton/go-grpc-over-mtls/client
FQDN = localhost
CERTS_DIR = certs
DOCKER = docker
COMPOSE = ${DOCKER} compose
APP_COMPOSE_FILE = docker-compose.yml
PROTO_COMPOSE_FILE = docker/docker-compose.yml
BUILD_TIME = $(shell date -u +"%FT%TZ")
GOLANGCI_LINT = v2.11.4-alpine
MARKDOWNLINT = 0.45.0
PRETTIER = 3.7.4
NODE_IMAGE = node:24-alpine
PROTOC_VERSION ?= 34.1

.DEFAULT_GOAL := build

.PHONY: build
build:
	GOBIN=${PWD}/bin go install \
		-ldflags="-X main.buildTime=${BUILD_TIME}" \
		./cmd/...

.PHONY: linux
linux:
	CGO_ENABLED=0 \
	GOOS=linux \
	GOBIN=${CURDIR}/bin \
	go install \
		-ldflags="-X main.buildTime=${BUILD_TIME}" \
		-trimpath \
		./cmd/...

.PHONY: test
test:
	go test ./... -cover -coverprofile coverage.out -race -v

.PHONY: run
run:
	go run \
		-ldflags="-X main.buildTime=${BUILD_TIME}" \
		./cmd/server \
		--host=${FQDN} \
		--port=8443 \
		--key-file=./${CERTS_DIR}/server.key \
		--cert-file=./${CERTS_DIR}/server.crt \
		--ca-file=./${CERTS_DIR}/ca.crt

.PHONY: build-docker
build-docker:
	${DOCKER} build -t ${REPO} .

.PHONY: run-docker
run-docker:
	${COMPOSE} -f ${APP_COMPOSE_FILE} up --build server

.PHONY: run-client
run-client:
	go run \
		-ldflags="-X main.buildTime=${BUILD_TIME}" \
		./cmd/client \
		--host=${FQDN} \
		--port=8443 \
		--key-file=./${CERTS_DIR}/client.key \
		--cert-file=./${CERTS_DIR}/client.crt \
		--ca-file=./${CERTS_DIR}/ca.crt

.PHONY: build-docker-client
build-docker-client:
	${DOCKER} build -f Dockerfile.client -t ${CLIENT_IMAGE}:local .

.PHONY: run-docker-client
run-docker-client:
	${COMPOSE} -f ${APP_COMPOSE_FILE} up --build --abort-on-container-exit --exit-code-from client client

.PHONY: lint
lint:
	${DOCKER} run \
		--rm \
		-t \
		-w /app \
		-v ${PWD}:/app \
		golangci/golangci-lint:${GOLANGCI_LINT} \
		golangci-lint run \
			-v \
			-c .golangci.yml

.PHONY: vendor
vendor:
	go mod tidy
	go mod vendor

.PHONY: upgrade-vendor
upgrade-vendor:
	go get -u ./...

.PHONY: gofmt
gofmt:
	go fmt ./...

.PHONY: markdownlint
markdownlint:
	${DOCKER} run --rm -v "${PWD}:/work" ghcr.io/tmknom/dockerfiles/markdownlint:${MARKDOWNLINT} -- .

.PHONY: prettier-check
prettier-check:
	${DOCKER} run --rm -v "${PWD}:/work" -w /work ${NODE_IMAGE} sh -lc "npm exec --yes prettier@${PRETTIER} -- --check ."

.PHONY: prettier-fix
prettier-fix:
	${DOCKER} run --rm -v "${PWD}:/work" -w /work ${NODE_IMAGE} sh -lc "npm exec --yes prettier@${PRETTIER} -- --write ."

.PHONY: proto-clean
proto-clean:
	@rm -rf pb/message
	@rm -rf pb/service

.PHONY: proto-compile
proto-compile:
	PLATFORM=$(shell uname -m) PROTOC_VERSION=$(PROTOC_VERSION) ${COMPOSE} -f ${PROTO_COMPOSE_FILE} run --rm protogen

.PHONY: app-docker-config
app-docker-config:
	${COMPOSE} -f ${APP_COMPOSE_FILE} config

.PHONY: proto-docker-config
proto-docker-config:
	PLATFORM=$(shell uname -m) PROTOC_VERSION=$(PROTOC_VERSION) ${COMPOSE} -f ${PROTO_COMPOSE_FILE} config

.PHONY: docker-config
docker-config: app-docker-config proto-docker-config
