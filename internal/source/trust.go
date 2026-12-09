package source

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

// ErrTrust is a closed failure for a missing, malformed or unusable installation bundle.
// Callers must not fall back to ambient roots or disable TLS verification.
var ErrTrust = errors.New("UnsupportedConfiguration")

// ParseTrustPEM accepts one complete PEM bundle and rejects empty or non-certificate input.
func ParseTrustPEM(pem []byte) (*x509.CertPool, error) {
	if len(pem) == 0 || len(pem) > 1<<20 {
		diag.Note("trust PEM rejected: empty or oversized", "bytes", len(pem))
		return nil, ErrTrust
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		diag.Note("trust PEM rejected: no certificates parsed", "bytes", len(pem))
		return nil, ErrTrust
	}
	return pool, nil
}

// TrustFingerprint is the sha256 of the exact bundle bytes frozen for an attempt.
func TrustFingerprint(pem []byte) string {
	sum := sha256.Sum256(pem)
	return hex.EncodeToString(sum[:])
}

// TrustedClient builds an HTTPS client for registry preflight.
// When pem is non-empty it is the exclusive root set. When pem is empty, the
// runtime system certificate pool is used (well-known public CAs). HTTP fixture
// mode does not install a TLS config and never sets InsecureSkipVerify.
func TrustedClient(insecure bool, pem []byte) (*http.Client, error) {
	transport := &http.Transport{Proxy: nil, ForceAttemptHTTP2: true}
	if !insecure {
		var pool *x509.CertPool
		if len(pem) == 0 {
			system, err := x509.SystemCertPool()
			if err != nil || system == nil {
				_ = diag.Error(err, "system certificate pool unavailable for registry TLS")
				return nil, ErrTrust
			}
			// Scratch images without a CA bundle yield an empty pool and opaque
			// "unknown authority" failures; fail closed with a logged cause.
			if len(system.Subjects()) == 0 {
				diag.Note("system certificate pool is empty; bake CA roots into the controller image or mount --trust-bundle")
				return nil, ErrTrust
			}
			pool = system
		} else {
			var err error
			pool, err = ParseTrustPEM(pem)
			if err != nil {
				return nil, diag.Error(err, "installation trust PEM unusable")
			}
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
