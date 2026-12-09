# Provide system roots when --trust-bundle is unset (public registries).
# Exclusive RootCAs still apply when an installation trust Secret is mounted.
FROM registry.access.redhat.com/ubi9/ubi-minimal:9.6 AS trust
FROM scratch
COPY --from=trust /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem /etc/ssl/certs/ca-certificates.crt
COPY --chmod=0555 bin/bootc-volume-populator /bootc-volume-populator
USER 65532:65532
ENTRYPOINT ["/bootc-volume-populator"]
