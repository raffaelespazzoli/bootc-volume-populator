package source

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/redhat-cop/bootc-volume-populator/internal/credentials"
	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
)

// bearerRequest accepts only a same-origin token realm and the exact pull scope.
// Registry credentials never follow redirects or cross an authority boundary.
func bearerRequest(client *http.Client, manifest *http.Request, challenge, repository string, auth *credentials.Auth) (*http.Response, error) {
	denied := errors.New("CredentialRejected")
	if len(challenge) > 8192 || len(challenge) < 7 || !strings.EqualFold(challenge[:7], "Bearer ") {
		diag.Note("registry bearer challenge malformed", "host", manifest.URL.Host, "repository", repository)
		return nil, denied
	}
	params := map[string]string{}
	rest := strings.TrimSpace(challenge[7:])
	field := regexp.MustCompile(`^([a-zA-Z_]+)="([^"\r\n\\]*)"`)
	for rest != "" {
		m := field.FindStringSubmatch(rest)
		if m == nil {
			diag.Note("registry bearer challenge field parse failed", "host", manifest.URL.Host, "repository", repository)
			return nil, denied
		}
		key := strings.ToLower(m[1])
		if _, ok := params[key]; ok {
			diag.Note("registry bearer challenge has duplicate field", "host", manifest.URL.Host, "field", key)
			return nil, denied
		}
		params[key] = m[2]
		rest = strings.TrimSpace(rest[len(m[0]):])
		if rest != "" {
			if rest[0] != ',' {
				diag.Note("registry bearer challenge separator invalid", "host", manifest.URL.Host)
				return nil, denied
			}
			rest = strings.TrimSpace(rest[1:])
			if rest == "" {
				diag.Note("registry bearer challenge trailing separator", "host", manifest.URL.Host)
				return nil, denied
			}
		}
	}
	realm, err := url.Parse(params["realm"])
	scope := "repository:" + repository + ":pull"
	if err != nil || realm.Scheme != manifest.URL.Scheme || realm.Host != manifest.URL.Host || realm.User != nil || realm.Fragment != "" || realm.RawQuery != "" || realm.Path == "" || params["service"] != manifest.URL.Host || params["scope"] != scope {
		_ = diag.Error(err, "registry bearer realm rejected", "host", manifest.URL.Host, "repository", repository, "service", params["service"], "scope", params["scope"])
		return nil, denied
	}
	query := url.Values{"service": {manifest.URL.Host}, "scope": {scope}}
	realm.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(manifest.Context(), http.MethodGet, realm.String(), nil)
	if err != nil {
		_ = diag.Error(err, "registry bearer token request build failed", "host", manifest.URL.Host, "repository", repository)
		return nil, denied
	}
	if auth != nil {
		req.SetBasicAuth(auth.Username, auth.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		_ = diag.Error(err, "registry bearer token request failed", "host", manifest.URL.Host, "repository", repository)
		return nil, errors.New("RegistryUnavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		diag.Note("registry bearer token rejected", "host", manifest.URL.Host, "repository", repository, "status", resp.StatusCode)
		return nil, denied
	}
	if resp.StatusCode != 200 {
		diag.Note("registry bearer token unexpected status", "host", manifest.URL.Host, "repository", repository, "status", resp.StatusCode)
		return nil, errors.New("RegistryUnavailable")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || protocol.ValidateJSON(data, 65536) != nil {
		_ = diag.Error(err, "registry bearer token body unusable", "host", manifest.URL.Host, "repository", repository)
		return nil, denied
	}
	var tokens struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(data, &tokens) != nil {
		diag.Note("registry bearer token JSON invalid", "host", manifest.URL.Host, "repository", repository)
		return nil, denied
	}
	token := tokens.Token
	if token == "" {
		token = tokens.AccessToken
	}
	if token == "" || strings.ContainsAny(token, "\r\n") || tokens.Token != "" && tokens.AccessToken != "" && tokens.Token != tokens.AccessToken {
		diag.Note("registry bearer token fields invalid", "host", manifest.URL.Host, "repository", repository)
		return nil, denied
	}
	retry := manifest.Clone(manifest.Context())
	retry.Header = manifest.Header.Clone()
	retry.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(retry)
	if err != nil {
		_ = diag.Error(err, "registry bearer-authenticated manifest request failed", "host", manifest.URL.Host, "repository", repository)
		return nil, errors.New("RegistryUnavailable")
	}
	return response, nil
}
