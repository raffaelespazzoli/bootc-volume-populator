package source

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net/http"
	"time"
)

// ErrTrust is a closed failure for a missing, malformed or unusable installation bundle.
// Callers must not fall back to ambient roots or disable TLS verification.
var ErrTrust = errors.New("UnsupportedConfiguration")

// ParseTrustPEM accepts one complete PEM bundle and rejects empty or non-certificate input.
func ParseTrustPEM(pem []byte) (*x509.CertPool, error) {
	if len(pem) == 0 || len(pem) > 1<<20 {
		return nil, ErrTrust
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, ErrTrust
	}
	return pool, nil
}

// TrustFingerprint is the sha256 of the exact bundle bytes frozen for an attempt.
func TrustFingerprint(pem []byte) string {
	sum := sha256.Sum256(pem)
	return hex.EncodeToString(sum[:])
}

// TrustedClient uses only the supplied bundle for HTTPS. HTTP fixture mode does not
// install a TLS config and never sets InsecureSkipVerify.
func TrustedClient(insecure bool, pem []byte) (*http.Client, error) {
	transport := &http.Transport{Proxy: nil, ForceAttemptHTTP2: true}
	if !insecure {
		pool, err := ParseTrustPEM(pem)
		if err != nil {
			return nil, err
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
