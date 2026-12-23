# Exact Go builder digest from the reviewed cloud-native lab; rebuild and audit this new project independently.
FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
RUN apt-get update && apt-get install -y --no-install-recommends protobuf-compiler ca-certificates && rm -rf /var/lib/apt/lists/*
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOSUMDB=sum.golang.org
WORKDIR /src
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
COPY go.mod ./
COPY catalog/ catalog/
COPY webui/ webui/
COPY stack/ stack/
RUN go test ./catalog ./webui
WORKDIR /src/stack
RUN protoc -I proto --go_out=. --go_opt=module=github.com/Mishkaaass/high-performance-backend/stack --go-grpc_out=. --go-grpc_opt=module=github.com/Mishkaaass/high-performance-backend/stack proto/catalog.proto \
 && if [ -f go.sum ]; then go mod verify && go test -mod=readonly ./... && go build -mod=readonly -trimpath -ldflags='-s -w' -o /out/backend ./cmd/backend; else go mod tidy && go test -mod=readonly ./... && go build -mod=readonly -trimpath -ldflags='-s -w' -o /out/backend ./cmd/backend; fi
FROM build AS dependency-audit
RUN go install golang.org/x/vuln/cmd/govulncheck@v1.11.0 && govulncheck ./...
FROM scratch AS lockfiles
COPY --from=build /src/stack/go.mod /go.mod
COPY --from=build /src/stack/go.sum /go.sum
FROM scratch AS runtime
COPY --from=build /out/backend /backend
USER 10001:10001
EXPOSE 8080 9090
HEALTHCHECK --interval=3s --timeout=3s CMD ["/backend", "health"]
ENTRYPOINT ["/backend"]
