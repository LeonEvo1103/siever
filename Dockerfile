FROM golang:1.25-bookworm AS builder

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/siever ./cmd/siever

FROM python:3.12-slim-bookworm

RUN apt-get update \
  && apt-get install -y --no-install-recommends git ca-certificates \
  && rm -rf /var/lib/apt/lists/* \
  && useradd --create-home --uid 10001 siever

WORKDIR /srv/siever
COPY --from=builder /out/siever /usr/local/bin/siever
COPY LICENSE ./LICENSE
COPY mcp ./mcp
COPY skills/siever-ci ./skills/siever-ci

RUN chown -R siever:siever /srv/siever
USER siever

ENV SIEVER_BIN=/usr/local/bin/siever
ENTRYPOINT ["python3", "/srv/siever/mcp/siever_mcp.py"]
