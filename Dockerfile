FROM scratch
COPY --chmod=0555 bin/controller /controller
USER 65532:65532
ENTRYPOINT ["/controller"]
