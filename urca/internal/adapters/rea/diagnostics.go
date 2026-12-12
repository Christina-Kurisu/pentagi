package rea

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"syscall"

	"urca/internal/domain"
	"urca/internal/ports"
)

func privateDirectory(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("rea_private_directory_required")
	}
	if e := os.MkdirAll(path, 0700); e != nil {
		return fmt.Errorf("rea_private_directory_unavailable")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return fmt.Errorf("rea_private_directory_required")
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("rea_private_directory_owner")
	}
	return nil
}
func (a *Adapter) retainFailure(request ports.Observation, reason string, execution string) error {
	if a.config.DiagnosticsDirectory == "" {
		return fmt.Errorf("rea_uncertainty_retention_unavailable")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`).MatchString(request.Attempt) {
		return fmt.Errorf("rea_uncertainty_reference_invalid")
	}
	rows, e := os.ReadDir(a.config.DiagnosticsDirectory)
	if e != nil || len(rows) >= 64 {
		return fmt.Errorf("rea_uncertainty_retention_full")
	}
	raw := domain.JSON(domain.Object{"format": "urca-rea-uncertain-v1", "operation_ref": request.Operation, "attempt_ref": request.Attempt, "captured_context": request.Context, "execution": execution, "source_closure": "not_established", "wire_receipts": a.wire.snapshot(), "reason": reason, "native_stop": "not_verified", "native_ownership": "operator"})
	if len(raw) > 1048576 {
		return fmt.Errorf("rea_uncertainty_retention_full")
	}
	file, e := os.OpenFile(filepath.Join(a.config.DiagnosticsDirectory, request.Attempt+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return fmt.Errorf("rea_uncertainty_retention_failed")
	}
	_, writeErr := file.Write(raw)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return fmt.Errorf("rea_uncertainty_retention_failed")
	}
	directory, e := os.Open(a.config.DiagnosticsDirectory)
	if e != nil {
		return fmt.Errorf("rea_uncertainty_retention_failed")
	}
	defer directory.Close()
	if directory.Sync() != nil {
		return fmt.Errorf("rea_uncertainty_retention_failed")
	}
	return nil
}
