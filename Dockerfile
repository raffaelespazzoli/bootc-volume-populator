# Trust roots from the pinned Fedora bootc source; controller HTTPS uses no ambient host files.
FROM quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606 AS trust
FROM scratch
COPY --from=trust /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem /etc/ssl/certs/ca-certificates.crt
COPY --chmod=0555 bin/controller /controller
USER 65532:65532
ENTRYPOINT ["/controller"]
