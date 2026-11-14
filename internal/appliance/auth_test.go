package appliance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthRefresh(t *testing.T) {
	for _, kind := range []string{"kubernetes.io/dockerconfigjson", "kubernetes.io/dockercfg"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			selected := filepath.Join(root, "selected")
			if e := os.Mkdir(selected, 0700); e != nil {
				t.Fatal(e)
			}
			target := filepath.Join(root, "auth.json")
			cfg := testConfig()
			cfg.CredentialMode = "default"
			cfg.CredentialType = kind
			key := ".dockercfg"
			if kind == "kubernetes.io/dockerconfigjson" {
				key = ".dockerconfigjson"
			}
			for _, value := range []string{"first", "rotated"} {
				raw := `{"registry.example":{"auth":"` + value + `"}}`
				if kind == "kubernetes.io/dockerconfigjson" {
					raw = `{"auths":` + raw + `}`
				}
				if e := os.WriteFile(filepath.Join(selected, key), []byte(raw), 0600); e != nil {
					t.Fatal(e)
				}
				if e := prepareAuthAt(target, selected, cfg); e != nil {
					t.Fatal(e)
				}
				got, e := os.ReadFile(target)
				if e != nil || !strings.Contains(string(got), value) {
					t.Fatal("rotation not consumed")
				}
			}
			if kind == "kubernetes.io/dockerconfigjson" {
				if info, e := os.Lstat(target); e != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatal("default snapshot")
				}
			}
		})
	}
}
