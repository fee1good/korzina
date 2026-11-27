# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27.3
ARG DEBIAN_RELEASE=trixie
ARG HIGHS_VERSION=1.16.0

FROM debian:${DEBIAN_RELEASE}-slim AS highs
ARG HIGHS_VERSION
RUN apt-get update \
	&& apt-get install -y --no-install-recommends \
		ca-certificates cmake g++ git make \
	&& rm -rf /var/lib/apt/lists/*
RUN git clone --depth 1 --branch "v${HIGHS_VERSION}" \
		https://github.com/ERGO-Code/HiGHS.git /src/highs \
	&& cmake -S /src/highs -B /src/highs/build \
		-DCMAKE_BUILD_TYPE=Release \
		-DCMAKE_INSTALL_PREFIX=/usr/local \
		-DBUILD_SHARED_LIBS=ON \
		-DBUILD_TESTING=OFF \
		-DZLIB=OFF \
	&& cmake --build /src/highs/build --parallel "$(nproc)" \
	&& cmake --install /src/highs/build

FROM golang:${GO_VERSION}-${DEBIAN_RELEASE} AS build
RUN apt-get update \
	&& apt-get install -y --no-install-recommends clang \
	&& rm -rf /var/lib/apt/lists/*
COPY --from=highs /usr/local/lib/ /usr/local/lib/
COPY --from=highs /usr/local/include/highs/ /usr/local/include/highs/
RUN ldconfig
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=1 CC=clang
RUN go build -trimpath -ldflags="-s -w" -o /out/ \
		./cmd/korzina-server ./cmd/korzina-bot

FROM debian:${DEBIAN_RELEASE}-slim
RUN apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates libstdc++6 \
	&& rm -rf /var/lib/apt/lists/*
COPY --from=highs /usr/local/lib/libhighs.so* /usr/local/lib/
RUN ldconfig \
	&& useradd --system --uid 10001 --home-dir /app --shell /usr/sbin/nologin korzina
WORKDIR /app
COPY data/catalog.json data/nutrients.csv data/norms.yaml data/recipes.yaml data/
COPY --from=build /out/korzina-server /out/korzina-bot /usr/local/bin/
USER korzina
EXPOSE 8080
CMD ["korzina-server"]
