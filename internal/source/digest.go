package source

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/distribution/reference"
	"github.com/redhat-cop/bootc-volume-populator/internal/diag"
)

func digestReference(named reference.Named, identifier string, data []byte) (string, error) {
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	if strings.Contains(identifier, ":") && identifier != digest {
		diag.Note("registry content digest mismatch", "host", reference.Domain(named), "repository", reference.Path(named), "expected", identifier, "actual", digest)
		return "", ErrInvalidSource
	}
	return reference.Domain(named) + "/" + reference.Path(named) + "@" + digest, nil
}
