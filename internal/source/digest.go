package source

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/distribution/reference"
)

func digestReference(named reference.Named, identifier string, data []byte) (string, error) {
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	if strings.Contains(identifier, ":") && identifier != digest {
		return "", ErrInvalidSource
	}
	return reference.Domain(named) + "/" + reference.Path(named) + "@" + digest, nil
}
