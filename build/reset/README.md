# Output reset worker

The reset role is the `reset` subcommand of `cmd/bootc-volume-populator`, packaged
by the repository `Dockerfile`. Publish that one image, record its digest, and
configure both `controller.image` and `resetImage` to it. Legacy `--mode` arguments
keep the v1 reset contract. The worker has no controller client or token.
