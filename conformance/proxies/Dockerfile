# The proxies that .deploy/examples has a file for, each at the version its file
# is written for, and a visitor who comes through them. proxies_test.go gives
# each its file, where the file says it goes. They are named here so that
# Dependabot says when there is a newer one. Traefik is not among them, as its
# example names its own.
FROM nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce AS nginx

FROM haproxy:3.4.11-alpine@sha256:3b41d541392187c5cacf411a92e79e91201c250c1b89a501459a13ea0c042f25 AS haproxy

FROM caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 AS caddy

# Debian's own, as the file says how to turn it on there.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979 AS apache
RUN apt-get update && apt-get install -y --no-install-recommends apache2 && rm -r /var/lib/apt/lists/*

FROM curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c AS visitor
