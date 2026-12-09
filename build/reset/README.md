# Output reset worker

The reset role is the `reset` subcommand of `cmd/bootc-volume-populator`, packaged
by the repository `Dockerfile`. Publish that one image and set `controller.image`
to its digest; the Helm chart passes the same pin as `--reset-image`. Legacy
`--mode` arguments keep the v1 reset contract. The worker has no controller
client or token.
