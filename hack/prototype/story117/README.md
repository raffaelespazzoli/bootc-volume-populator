Product converter entrypoint and worker wiring live under:

- `charts/bootc-volume-populator/files/entrypoint.sh`
- `charts/bootc-volume-populator/templates/converter-entrypoint-configmap.yaml`
- `internal/worker/converter.go`

Workers run the public pinned `image-builder-cli` image; the chart ConfigMap
supplies the entrypoint (no custom converter image build).
