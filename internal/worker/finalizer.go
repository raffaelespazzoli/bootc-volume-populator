package worker

import "github.com/redhat-cop/bootc-volume-populator/internal/state"

// WriterFinalizer retains the exact Pod until its terminal state is durable.
const WriterFinalizer = state.Prefix + "retain-writer"
