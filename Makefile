.PHONY: help dev db build cli release-cli desktop release-desktop image image-operator up test test-backend test-cli test-operator test-frontend test-desktop e2e e2e-operator smoke lint sqlc crd vectors

DEV := docker compose -f deploy/docker-compose.dev.yml
TEST_DB := postgres://zek_migrator:dev@127.0.0.1:5432/zek?sslmode=disable
TEST_VALKEY := redis://127.0.0.1:6379
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

SETUP_ENVTEST := go run sigs.k8s.io/controller-runtime/tools/setup-envtest@v0.25.3 use 1.38.0 -p path
CONTROLLER_GEN := go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.23.0

help: ## Muestra esta lista
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

dev: db ## Servidor en :8080 y web con recarga en http://localhost:5173
	@cd backend && ZEK_MIGRATOR_DATABASE_URL='$(TEST_DB)' ZEK_APP_DB_PASSWORD=dev go run ./cmd/zek-server migrate
	@trap 'kill 0' INT TERM EXIT; \
	(cd backend && ZEK_LISTEN_ADDR=127.0.0.1:8080 ZEK_PUBLIC_URL=http://localhost:5173 \
	  ZEK_DATABASE_URL='postgres://zek_app:dev@127.0.0.1:5432/zek?sslmode=disable' ZEK_VALKEY_URL='$(TEST_VALKEY)' \
	  ZEK_SERVER_SECRET=ZGVzYXJyb2xsby1sb2NhbC1uby11c2FyLWVuLXByb2Q= ZEK_WEB_DIR=../frontend/dist go run ./cmd/zek-server) & \
	(cd frontend && npm run dev) & wait

db: ## PostgreSQL y Valkey para desarrollo
	@$(DEV) up -d --wait

build: ## Compila servidor, CLI y web
	cd frontend && npm run build
	cd backend && CGO_ENABLED=0 go build -trimpath -o ../bin/zek-server ./cmd/zek-server
	$(MAKE) cli

cli: ## Compila la CLI en bin/zek
	cd cli && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o ../bin/zek ./cmd/zek

release-cli: ## Paquetes de la CLI para todas las plataformas en release/
	cli/release.sh $(VERSION)

desktop: desktop/node_modules frontend/node_modules ## Prepara la app de escritorio (se abre con «npm start» en desktop/)
	cd frontend && npx vite build
	cd desktop && node scripts/build.js

release-desktop: desktop ## Paquetes de la app de escritorio en release/
	cd desktop && node scripts/package.js $(VERSION:v%=%)

desktop/node_modules: desktop/package-lock.json
	cd desktop && npm ci --ignore-scripts --no-audit --no-fund && node node_modules/electron/install.js
	@touch $@

frontend/node_modules: frontend/package-lock.json
	cd frontend && npm ci --ignore-scripts --no-audit --no-fund
	@touch $@

image: ## Construye la imagen de producción zek:local
	docker build -f deploy/Dockerfile -t zek:local .

image-operator: ## Construye la imagen del operador de Kubernetes, zek-operator:local
	docker build -f deploy/kubernetes/Dockerfile --build-arg VERSION=$(VERSION) -t zek-operator:local .

up: ## Arranca producción (antes: deploy/setup.sh DOMINIO)
	cd deploy && docker compose up -d --build

test: test-backend test-cli test-operator test-frontend test-desktop ## Todas las pruebas salvo las de extremo a extremo

test-backend: db
	cd backend && ZEK_TEST_DATABASE_URL='$(TEST_DB)' ZEK_TEST_VALKEY_URL='$(TEST_VALKEY)' go test ./...

test-cli:
	cd cli && go test ./...

test-operator: # con el servidor de API de Kubernetes, sin clúster
	cd cli/operator && KUBEBUILDER_ASSETS="$$($(SETUP_ENVTEST))" go test ./...

test-frontend:
	cd frontend && npm test

test-desktop:
	cd desktop && npm test

e2e: image cli desktop ## Pruebas de extremo a extremo contra la imagen de producción
	deploy/e2e.sh

e2e-operator: image image-operator ## Prueba el operador en un clúster de kind
	deploy/kubernetes/e2e.sh

smoke: image ## Comprueba el despliegue completo con Caddy
	deploy/smoke.sh

lint: ## Formato, análisis estático y tipos
	@test -z "$$(gofmt -l backend cli)" || { gofmt -l backend cli; exit 1; }
	cd backend && go vet ./... && golangci-lint run
	cd cli && go vet ./... && golangci-lint run
	cd cli/operator && go vet ./... && golangci-lint run
	cd frontend && npm run typecheck && npm run lint
	cd desktop && npm run typecheck

sqlc: ## Regenera el código de las consultas SQL
	cd backend && sqlc generate

crd: ## Regenera el recurso ZekSecret a partir de cli/operator/api
	cd cli/operator && $(CONTROLLER_GEN) object paths=./api/...
	echo '# Generado por «make crd» a partir de cli/operator/api. No lo edites a mano.' > deploy/kubernetes/crd.yaml
	cd cli/operator && $(CONTROLLER_GEN) crd paths=./api/... output:crd:stdout >> ../../deploy/kubernetes/crd.yaml

vectors: ## Regenera los vectores criptográficos (solo para una versión nueva del protocolo)
	cd cli && go test ./internal/crypto -update
