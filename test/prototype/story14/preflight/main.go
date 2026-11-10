package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	api "github.com/redhat-cop/bootc-volume-populator/api/v1alpha1"
	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/source"
)

func main() {
	b, e := os.ReadFile(fmt.Sprintf("/run/user/%d/containers/auth.json", os.Getuid()))
	if e != nil {
		panic("local auth unavailable")
	}
	var d struct {
		Auths map[string]struct {
			Auth string `json:"auth"`
		} `json:"auths"`
	}
	if json.Unmarshal(b, &d) != nil {
		panic("auth invalid")
	}
	decoded, e := base64.StdEncoding.DecodeString(d.Auths["quay.io"].Auth)
	if e != nil {
		panic("auth invalid")
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		panic("auth invalid")
	}
	image := "quay.io/raffaelespazzoli/bootc-populator-private-story14@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606"
	r, e := (source.Resolver{AllowedImage: image}).ResolveWithAuth(context.Background(), api.BootcImageSpec{Image: image}, &credentials.Auth{Username: parts[0], Password: parts[1]})
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	fmt.Println(r)
}
