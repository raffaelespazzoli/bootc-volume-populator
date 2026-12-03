package appliance

import (
	"encoding/json"
	"strings"
	"testing"
)

func testConfig() Config {
	return Config{SchemaVersion: 4, InvocationID: "12345678-1234-1234-1234-123456789abc", RequestUID: "12345678-1234-1234-1234-123456789def", WorkerUID: "12345678-1234-1234-1234-123456789aaa", AttemptSequence: 1, SourceDigest: "quay.io/example/os@sha256:" + strings.Repeat("a", 64), BuilderImage: "quay.io/example/builder@sha256:" + strings.Repeat("b", 64), RuntimeSHA256: strings.Repeat("c", 64), RequestedBytes: 20 * 1024 * 1024 * 1024, ScratchBytes: 40 * 1024 * 1024 * 1024, DeadlineSeconds: 3600, CredentialMode: "anonymous", OutputMode: "Block", LogLevel: "info"}
}

func TestConfigClosedContract(t *testing.T) {
	cfg := testConfig()
	data, _ := json.Marshal(cfg)
	if got, e := DecodeConfig(data, true); e != nil || got != cfg {
		t.Fatal(got, e)
	}
	for name, change := range map[string]func(*Config){"old schema": func(c *Config) { c.SchemaVersion = 2 }, "previous schema": func(c *Config) { c.SchemaVersion = 3 }, "log level": func(c *Config) { c.LogLevel = "trace" }, "empty log": func(c *Config) { c.LogLevel = "" }, "no worker": func(c *Config) { c.WorkerUID = "" }, "tag": func(c *Config) { c.SourceDigest = "quay.io/example/os:latest" }, "size": func(c *Config) { c.RequestedBytes = 1 }, "mode": func(c *Config) { c.OutputMode = "anything" }, "auth": func(c *Config) { c.CredentialMode = "default" }} {
		c := cfg
		change(&c)
		raw, _ := json.Marshal(c)
		if _, e := DecodeConfig(raw, true); e == nil {
			t.Fatal(name)
		}
	}
	for _, raw := range []string{strings.Replace(string(data), `"schemaVersion"`, `"SchemaVersion"`, 1), strings.Replace(string(data), `"schemaVersion":4`, `"schemaVersion":4,"extra":true`, 1)} {
		if _, e := DecodeConfig([]byte(raw), true); e == nil {
			t.Fatal("open config")
		}
	}
	cfg.WorkerUID = ""
	data, _ = json.Marshal(cfg)
	if _, e := DecodeConfig(data, false); e != nil {
		t.Fatal("launcher template", e)
	}
	cfg = testConfig()
	cfg.LogLevel = "debug"
	data, _ = json.Marshal(cfg)
	if got, e := DecodeConfig(data, true); e != nil || got != cfg {
		t.Fatal("debug", got, e)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		t.Fatal("decode fields")
	}
	delete(fields, "logLevel")
	raw, _ := json.Marshal(fields)
	if _, e := DecodeConfig(raw, true); e == nil {
		t.Fatal("missing logLevel defaulted")
	}
}

func TestEmbeddedConfigRequiresLogLevel(t *testing.T) {
	cfg := testConfig()
	cfg.BuilderImage = ""
	cfg.BuilderArchiveSHA256 = strings.Repeat("d", 64)
	cfg.TrustSHA256 = strings.Repeat("e", 64)
	cfg.LogLevel = "debug"
	data, _ := json.Marshal(cfg)
	if got, e := DecodeConfig(data, true); e != nil || got != cfg {
		t.Fatal(got, e)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		t.Fatal("decode fields")
	}
	delete(fields, "logLevel")
	raw, _ := json.Marshal(fields)
	if _, e := DecodeConfig(raw, true); e == nil {
		t.Fatal("embedded config missing logLevel")
	}
	fields["logLevel"] = []byte(`"info"`)
	fields["schemaVersion"] = []byte(`3`)
	raw, _ = json.Marshal(fields)
	if _, e := DecodeConfig(raw, true); e == nil {
		t.Fatal("schema 3 embedded config accepted")
	}
}

func TestManifestAndBuildInputsIdentical(t *testing.T) {
	cfg := testConfig()
	build := builderArgs(cfg, false)
	var normalized []string
	for i := 0; i < len(build); i++ {
		switch build[i] {
		case "build":
			normalized = append(normalized, "manifest")
		case "--cache", "--output-dir":
			i++
		default:
			normalized = append(normalized, build[i])
		}
	}
	if strings.Join(normalized, "\x00") != strings.Join(builderArgs(cfg, true), "\x00") {
		t.Fatal("manifest/build customization drift")
	}
}

func TestFrozenTrustDisablesAmbientCertDirectories(t *testing.T) {
	cfg := testConfig()
	cfg.TrustSHA256 = strings.Repeat("d", 64)
	args := strings.Join(builderArgs(cfg, true), "\n")
	if !strings.Contains(args, "SSL_CERT_FILE=/trust/ca-bundle.crt") || !strings.Contains(args, "SSL_CERT_DIR="+exclusiveCertDir) || !strings.Contains(args, exclusiveCertDir+":"+exclusiveCertDir+":ro") {
		t.Fatal(args)
	}
	if strings.Contains(args, "tls-ca-bundle.pem") {
		t.Fatal(args)
	}
}
