FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/family-backend .
RUN CGO_ENABLED=0 go build -o /out/family-importer ./cmd/importer

FROM alpine:3.22
COPY --from=build /out/family-backend /usr/local/bin/family-backend
COPY --from=build /out/family-importer /usr/local/bin/family-importer
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/family-backend"]