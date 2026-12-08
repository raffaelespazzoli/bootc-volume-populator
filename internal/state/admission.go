package state

import "github.com/redhat-cop/bootc-volume-populator/internal/storage"

// StorageAdmission returns frozen storage policy for appliance/VM attempts.
// Fixture-only interim: always nil until the bib worker admission path lands.
func (r Record) StorageAdmission() *storage.Admission { return nil }

// CapacityFailure returns trusted capacity diagnostics from retired runtimes.
// Fixture-only interim: always nil.
func (r Record) CapacityFailure() *storage.Failure { return nil }
