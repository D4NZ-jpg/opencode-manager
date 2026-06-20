package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type DeleteResult struct {
	Deleted int64
}

type VacuumStats struct {
	DBSizeBytes   int64
	PageSize      int64
	PageCount     int64
	FreelistCount int64
	LiveBytes     int64
	DeadBytes     int64
	FreeDiskBytes int64
	AutoVacuum    int64
	CanDirect     bool
}

type VacuumResult struct {
	Method       string
	OldSizeBytes int64
	NewSizeBytes int64
	FreedBytes   int64
}

func DeleteSessions(dbPath string, ids []string) (DeleteResult, error) {
	if len(ids) == 0 {
		return DeleteResult{}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	db, err := openSQLite(dbPath, false)
	if err != nil {
		return DeleteResult{}, err
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return DeleteResult{}, fmt.Errorf("begin delete transaction: %w", err)
	}
	defer tx.Rollback()

	var deleted int64
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, "DELETE FROM session WHERE id = ?;", id)
		if err != nil {
			return DeleteResult{}, fmt.Errorf("delete session %s: %w", id, err)
		}
		rows, err := result.RowsAffected()
		if err == nil {
			deleted += rows
		}
	}

	if err := tx.Commit(); err != nil {
		return DeleteResult{}, fmt.Errorf("commit delete transaction: %w", err)
	}

	return DeleteResult{Deleted: deleted}, nil
}

func DirectVacuum(dbPath string) (VacuumResult, error) {
	stats, err := LoadVacuumStats(dbPath)
	if err != nil {
		return VacuumResult{}, err
	}
	if !stats.CanDirect {
		return VacuumResult{}, fmt.Errorf(
			"not enough free disk for direct vacuum: need about %s, free %s",
			formatBytesSI(stats.LiveBytes),
			formatBytesSI(stats.FreeDiskBytes),
		)
	}

	tmpPath := dbPath + ".vacuum_tmp"
	defer os.Remove(tmpPath)

	return vacuumAndSwap(dbPath, tmpPath, "direct")
}

func RamdiskVacuum(dbPath string) (VacuumResult, error) {
	if runtime.GOOS != "darwin" {
		return VacuumResult{}, fmt.Errorf("RAM disk vacuum is only implemented on macOS")
	}

	stats, err := LoadVacuumStats(dbPath)
	if err != nil {
		return VacuumResult{}, err
	}

	ramdiskBytes := roundUpInt64(int64(float64(stats.LiveBytes)*1.25), 100_000_000)
	if ramdiskBytes < 100_000_000 {
		ramdiskBytes = 100_000_000
	}
	sectors := (ramdiskBytes + 511) / 512

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	device, err := runCommand(ctx, "hdiutil", "attach", "-nomount", fmt.Sprintf("ram://%d", sectors))
	if err != nil {
		return VacuumResult{}, err
	}
	device = strings.TrimSpace(device)
	if device == "" {
		return VacuumResult{}, fmt.Errorf("hdiutil did not return a RAM disk device")
	}

	detach := func() {
		_, _ = runCommand(context.Background(), "hdiutil", "detach", device, "-force")
	}
	defer detach()

	volumeName := fmt.Sprintf("OpenCodeVacuum%d", os.Getpid())
	if _, err := runCommand(ctx, "diskutil", "erasevolume", "HFS+", volumeName, device); err != nil {
		return VacuumResult{}, err
	}

	tmpPath := filepath.Join("/Volumes", volumeName, "opencode.db")
	return vacuumAndSwap(dbPath, tmpPath, "ramdisk")
}

func vacuumAndSwap(dbPath, tmpPath, method string) (VacuumResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	oldInfo, err := os.Stat(dbPath)
	if err != nil {
		return VacuumResult{}, fmt.Errorf("stat original database: %w", err)
	}

	if err := os.Remove(tmpPath); err != nil && !os.IsNotExist(err) {
		return VacuumResult{}, fmt.Errorf("remove stale vacuum file: %w", err)
	}

	db, err := openSQLite(dbPath, false)
	if err != nil {
		return VacuumResult{}, err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?;", tmpPath); err != nil {
		db.Close()
		return VacuumResult{}, fmt.Errorf("vacuum into %s: %w", tmpPath, err)
	}
	if err := db.Close(); err != nil {
		return VacuumResult{}, fmt.Errorf("close database after vacuum: %w", err)
	}

	newInfo, err := os.Stat(tmpPath)
	if err != nil {
		return VacuumResult{}, fmt.Errorf("stat compacted database: %w", err)
	}

	if err := swapDatabase(dbPath, tmpPath, oldInfo.Mode()); err != nil {
		return VacuumResult{}, err
	}

	return VacuumResult{
		Method:       method,
		OldSizeBytes: oldInfo.Size(),
		NewSizeBytes: newInfo.Size(),
		FreedBytes:   oldInfo.Size() - newInfo.Size(),
	}, nil
}

func swapDatabase(dbPath, tmpPath string, mode os.FileMode) error {
	backupPath := dbPath + ".bak"
	if _, err := os.Stat(backupPath); err == nil {
		return fmt.Errorf("backup path already exists: %s", backupPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat backup path: %w", err)
	}

	if err := os.Rename(dbPath, backupPath); err != nil {
		return fmt.Errorf("move original database to backup: %w", err)
	}

	copyErr := copyFile(tmpPath, dbPath, mode)
	if copyErr != nil {
		if _, err := os.Stat(dbPath); os.IsNotExist(err) {
			_ = os.Rename(backupPath, dbPath)
		}
		return fmt.Errorf("copy compacted database into place: %w", copyErr)
	}

	if err := os.Remove(backupPath); err != nil {
		return fmt.Errorf("remove vacuum backup: %w", err)
	}

	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}

	if err := out.Close(); err != nil {
		return err
	}

	return nil
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s failed: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}

	return string(output), nil
}

func roundUpInt64(value, multiple int64) int64 {
	if multiple <= 0 {
		return value
	}
	return ((value + multiple - 1) / multiple) * multiple
}
