# Provide system roots when --trust-bundle is unset (public registries).
# Exclusive RootCAs still apply when an installation trust Secret is mounted.
# ubi9/ubi-minimal:9.6 multi-arch index (amd64, arm64, ppc64le, s390x). Image builds are linux/amd64.
FROM registry.access.redhat.com/ubi9/ubi-minimal@sha256:34880b64c07f28f64d95737f82f891516de9a3b43583f39970f7bf8e4cfa48b7 AS trust
FROM scratch
COPY --from=trust /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem /etc/ssl/certs/ca-certificates.crt
COPY --chmod=0555 bin/bootc-volume-populator /bootc-volume-populator
USER 65532:65532
ENTRYPOINT ["/bootc-volume-populator"]
