package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/redhat-cop/bootc-volume-populator/internal/appliance"
)

func TestGuestExitClassification(t *testing.T) {
	for _, test := range []struct {
		err  error
		want int
	}{{nil, 0}, {appliance.ErrConversionFailed, 2}, {fmt.Errorf("wrapped: %w", appliance.ErrConversionFailed), 2}, {appliance.ErrCommand, 1}, {appliance.ErrDisk, 1}, {errors.New("uncommitted result"), 1}} {
		if got := guestExitCode(test.err); got != test.want {
			t.Fatal(test.err, got, test.want)
		}
	}
}
