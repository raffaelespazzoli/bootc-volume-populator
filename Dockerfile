# One scratch image. Installation trust is mounted at runtime and is not baked in.
FROM scratch
COPY --chmod=0555 bin/bootc-volume-populator /bootc-volume-populator
USER 65532:65532
ENTRYPOINT ["/bootc-volume-populator"]
