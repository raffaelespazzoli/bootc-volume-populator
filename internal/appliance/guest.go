//go:build linux

package appliance

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/redhat-cop/bootc-volume-populator/internal/protocol"
	"github.com/redhat-cop/bootc-volume-populator/internal/verify"
)

const scratchRoot = "/var/lib/bootc-scratch"
const embeddedBuilder = "localhost/image-builder:embedded"
const builderArchivePath = "/appliance/builder.oci"

// exclusiveCertDir replaces Go's default certDirectories. SSL_CERT_FILE alone
// still loads packaged CAs from those directories.
const exclusiveCertDir = "/run/bootc-trust/certs"

func builderReference(cfg Config) string {
	if cfg.BuilderArchiveSHA256 != "" {
		return embeddedBuilder
	}
	return cfg.BuilderImage
}

func fileSHA256(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", ErrCommand
	}
	defer f.Close()
	sum := sha256.New()
	if _, e = io.Copy(sum, f); e != nil {
		return "", ErrCommand
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

var errCapacity = errors.New("InsufficientCapacity")

func stage(value string) { fmt.Println("bootc-appliance stage=" + value) }

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.reader.Read(p)
}

type contextReaderAt struct {
	ctx    context.Context
	reader io.ReaderAt
}

func (r contextReaderAt) ReadAt(p []byte, offset int64) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.reader.ReadAt(p, offset)
}

func openDevice(path string) (*os.File, int64, error) {
	fd, e := syscall.Open(path, syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, 0, ErrDisk
	}
	f := os.NewFile(uintptr(fd), path)
	info, e := f.Stat()
	if e != nil || info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		_ = f.Close()
		return nil, 0, ErrDisk
	}
	size, e := f.Seek(0, io.SeekEnd)
	if e != nil || size <= 0 || size%512 != 0 {
		_ = f.Close()
		return nil, 0, ErrDisk
	}
	return f, size, nil
}

func writeExclusive(path string, data []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if n, e := f.Write(data); e != nil || n != len(data) {
		return io.ErrShortWrite
	}
	return f.Sync()
}

func boundedFile(path string, limit int) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, ErrCommand
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if e != nil || len(b) > limit {
		return nil, ErrCommand
	}
	return b, nil
}

func prepareAuth(cfg Config) error {
	return prepareAuthAt("/run/bootc-auth/auth.json", "/run/bootc-selected", cfg)
}

func prepareAuthAt(path, selected string, cfg Config) error {
	if cfg.CredentialMode == "anonymous" {
		return os.WriteFile(path, []byte(`{"auths":{}}`), 0600)
	}
	if cfg.CredentialType == "kubernetes.io/dockerconfigjson" {
		if _, e := os.Lstat(path); os.IsNotExist(e) {
			return os.Symlink(selected+"/.dockerconfigjson", path)
		}
		target, e := os.Readlink(path)
		if e != nil || target != selected+"/.dockerconfigjson" {
			return ErrCommand
		}
		return nil
	}
	raw, e := boundedFile(selected+"/.dockercfg", 1048576)
	if e != nil || protocol.ValidateJSON(raw, 1048576) != nil {
		return ErrCommand
	}
	var auths map[string]json.RawMessage
	if json.Unmarshal(raw, &auths) != nil || auths == nil {
		return ErrCommand
	}
	data, e := json.Marshal(map[string]any{"auths": auths})
	if e != nil {
		return ErrCommand
	}
	// Refresh legacy format in tmpfs before each consumer; never snapshot to PVC.
	temporary := path + ".new"
	if e = writeExclusive(temporary, data); e != nil {
		return e
	}
	return os.Rename(temporary, path)
}

func builderArgs(cfg Config, manifest bool) []string {
	args := []string{"run", "--rm", "--privileged", "--security-opt", "label=disable", "--user", "0", "--entrypoint", "/usr/bin/image-builder",
		"--env", "CONTAINERS_STORAGE_CONF=" + scratchRoot + "/storage.conf", "--env", "CONTAINERS_GRAPHROOT=" + scratchRoot + "/storage", "--env", "CONTAINERS_RUNROOT=" + scratchRoot + "/run/storage", "--env", "CONTAINERS_CONF=/usr/share/containers/containers.conf", "--env", "TMPDIR=" + scratchRoot + "/tmp", "--env", "REGISTRY_AUTH_FILE=/run/bootc-auth/auth.json",
		"--volume", scratchRoot + ":" + scratchRoot, "--volume", "/dev:/dev", "--volume", "/run/bootc-auth:/run/bootc-auth:ro", "--volume", "/run/bootc-selected:/run/bootc-selected:ro"}
	if cfg.TrustSHA256 != "" {
		args = append(args, "--volume", "/trust/ca-bundle.crt:/trust/ca-bundle.crt:ro", "--volume", exclusiveCertDir+":"+exclusiveCertDir+":ro", "--env", "SSL_CERT_FILE=/trust/ca-bundle.crt", "--env", "SSL_CERT_DIR="+exclusiveCertDir)
	}
	args = append(args, builderReference(cfg))
	if manifest {
		args = append(args, "manifest")
	} else {
		args = append(args, "build", "--cache", scratchRoot+"/cache/osbuild")
	}
	args = append(args, "--rpmmd-cache", scratchRoot+"/cache/rpmmd", "--bootc-ref", cfg.SourceDigest, "--bootc-default-fs", "ext4")
	if !manifest {
		args = append(args, "--output-dir", scratchRoot+"/attempt")
	}
	return append(args, "raw")
}

// Guest performs one guarded conversion and fsyncs a distinct appliance result.
// Only committed outcomes allow systemd shutdown; publication failure leaves the
// guest running until the launcher deadline. The unit kills the service cgroup.
func Guest(parent context.Context, cfg Config) error {
	ctx, cancel := context.WithTimeout(parent, time.Duration(cfg.DeadlineSeconds)*time.Second)
	defer cancel()
	started := time.Now()
	var stopMeasurements func()
	defer func() {
		if stopMeasurements != nil {
			stopMeasurements()
		}
	}()
	defer func() { fmt.Printf("bootc-appliance elapsedSeconds=%d\n", int64(time.Since(started).Seconds())) }()
	r := protocol.ApplianceResult{SchemaVersion: 4, InvocationID: cfg.InvocationID, RequestUID: cfg.RequestUID, WorkerUID: cfg.WorkerUID, AttemptSequence: cfg.AttemptSequence, SourceDigest: cfg.SourceDigest, RuntimeSHA256: cfg.RuntimeSHA256, ConverterExitCode: 1, Outcome: "failed", Stage: "converting", Category: "ConversionFailed"}
	resultReady := false
	var scratch *os.File
	var output *os.File
	var scratchPath string
	var scratchSize, outputSize int64
	reportStage := func(name string) {
		r.Stage = guestOutcomeStage(name)
		stage(name)
	}
	var conversionSerial io.Writer
	if cfg.LogLevel == "debug" {
		conversionSerial = os.Stdout
	}
	run := func(name string, args ...string) error { _, e := Run(ctx, nil, 0, name, args...); return e }
	convert := func() error {
		reportStage("devices")
		if e := run("udevadm", "settle", "--timeout=30"); e != nil {
			return e
		}
		inventory, e := Run(ctx, nil, 65536, "lsblk", "--json", "--bytes", "--paths", "--output", "PATH,TYPE,SIZE,SERIAL,RO,MOUNTPOINTS,FSTYPE")
		if e != nil {
			return e
		}
		var capacity int64
		scratchPath, capacity, e = SelectDisk(inventory, "scratch-"+cfg.InvocationID[:8], cfg.ScratchBytes)
		if e != nil {
			return e
		}
		outputPath, usable, e := SelectDisk(inventory, "output-"+cfg.InvocationID[:8], 0)
		if e != nil || scratchPath == outputPath {
			return ErrDisk
		}
		scratch, scratchSize, e = openDevice(scratchPath)
		if e != nil || scratchSize != capacity {
			return ErrDisk
		}
		output, outputSize, e = openDevice(outputPath)
		if e != nil || outputSize != usable {
			return ErrDisk
		}
		reportStage("scratch-layout")
		if _, e = Run(ctx, strings.NewReader("label: gpt\nfirst-lba: 2048\n\nstart=2048, type=linux\n"), 0, "sfdisk", "--label", "gpt", scratchPath); e != nil {
			return e
		}
		if e = run("udevadm", "settle", "--timeout=30"); e != nil {
			return e
		}
		header := make([]byte, 512)
		if _, e = scratch.ReadAt(header, 512); e != nil {
			return e
		}
		if string(header[:8]) != "EFI PART" || binary.LittleEndian.Uint32(header[12:16]) != 92 || binary.LittleEndian.Uint64(header[72:80]) != 2 || binary.LittleEndian.Uint32(header[80:84]) != 128 || binary.LittleEndian.Uint32(header[84:88]) != 128 || binary.LittleEndian.Uint64(header[32:40]) != uint64(scratchSize/512-1) {
			return ErrDisk
		}
		crc := binary.LittleEndian.Uint32(header[16:20])
		clear(header[16:20])
		if crc32.ChecksumIEEE(header[:92]) != crc {
			return ErrDisk
		}
		raw, e := Run(ctx, nil, 65536, "sfdisk", "--json", scratchPath)
		if e != nil || protocol.ValidateJSON(raw, 65536) != nil {
			return ErrDisk
		}
		var layout struct {
			Table struct {
				Label      string `json:"label"`
				SectorSize int    `json:"sectorsize"`
				Partitions []struct {
					Node  string `json:"node"`
					Start int64  `json:"start"`
				} `json:"partitions"`
			} `json:"partitiontable"`
		}
		if json.Unmarshal(raw, &layout) != nil || layout.Table.Label != "gpt" || layout.Table.SectorSize != 512 || len(layout.Table.Partitions) != 1 || layout.Table.Partitions[0].Node != scratchPath+"1" || layout.Table.Partitions[0].Start != 2048 {
			return ErrDisk
		}
		if _, e = scratch.WriteAt(make([]byte, protocol.VMResultSlotBytes), protocol.VMResultOffset); e != nil {
			return e
		}
		if e = scratch.Sync(); e != nil {
			return e
		}
		resultReady = true
		// Fedora 45 rejects mkfs/mount on the partition while the parent
		// whole-disk descriptor stays open. Reopen only for result commit.
		if e = scratch.Close(); e != nil {
			return e
		}
		scratch = nil
		reportStage("scratch-filesystem")
		if e = run("mkfs.xfs", "-N", scratchPath+"1"); e != nil {
			return ErrPlan
		}
		if e = run("mkfs.xfs", scratchPath+"1"); e != nil {
			return e
		}
		if e = os.MkdirAll(scratchRoot, 0700); e != nil {
			return e
		}
		if e = run("mount", scratchPath+"1", scratchRoot); e != nil {
			return e
		}
		stopMeasurements = startMeasurements(scratchRoot, started)
		for _, name := range []string{"storage", "run", "cache", "attempt", "tmp"} {
			if e = os.Mkdir(scratchRoot+"/"+name, 0700); e != nil {
				return e
			}
		}
		for _, name := range []string{"/run/bootc-auth", "/run/bootc-selected"} {
			if e = os.Mkdir(name, 0700); e != nil {
				return e
			}
		}
		reportStage("credentials")
		if cfg.CredentialMode != "anonymous" {
			if e = run("mount", "-t", "virtiofs", "-o", "ro", "credentials", "/run/bootc-selected"); e != nil {
				return e
			}
		}
		conf := []byte("[storage]\ndriver=\"overlay\"\nrunroot=\"" + scratchRoot + "/run/storage\"\ngraphroot=\"" + scratchRoot + "/storage\"\n")
		if e = writeExclusive(scratchRoot+"/storage.conf", conf); e != nil {
			return e
		}
		if e = os.Setenv("CONTAINERS_STORAGE_CONF", scratchRoot+"/storage.conf"); e != nil {
			return e
		}
		if e = os.Setenv("TMPDIR", scratchRoot+"/tmp"); e != nil {
			return e
		}
		if cfg.TrustSHA256 != "" {
			if e = os.MkdirAll("/trust", 0700); e != nil {
				return e
			}
			if e = run("mount", "-t", "virtiofs", "-o", "ro", "trust", "/trust"); e != nil {
				return e
			}
			sum, e := fileSHA256("/trust/ca-bundle.crt")
			if e != nil || sum != cfg.TrustSHA256 {
				return ErrCommand
			}
			if e = os.MkdirAll(exclusiveCertDir, 0700); e != nil {
				return e
			}
			if e = os.Setenv("SSL_CERT_FILE", "/trust/ca-bundle.crt"); e != nil {
				return e
			}
			if e = os.Setenv("SSL_CERT_DIR", exclusiveCertDir); e != nil {
				return e
			}
		}
		reportStage("source-pull")
		if e = prepareAuth(cfg); e != nil {
			return e
		}
		if e = run("podman", "--log-level=error", "pull", "--authfile", "/run/bootc-auth/auth.json", cfg.SourceDigest); e != nil {
			return e
		}
		if cfg.BuilderArchiveSHA256 != "" {
			reportStage("builder-load")
			sum, e := fileSHA256(builderArchivePath)
			if e != nil || sum != cfg.BuilderArchiveSHA256 {
				return ErrCommand
			}
			if e = run("podman", "--log-level=error", "load", "--input", builderArchivePath); e != nil {
				return e
			}
		} else {
			reportStage("builder-pull")
			if e = prepareAuth(cfg); e != nil {
				return e
			}
			if e = run("podman", "--log-level=error", "pull", "--authfile", "/run/bootc-auth/auth.json", cfg.BuilderImage); e != nil {
				return e
			}
		}
		reportStage("planning")
		if e = prepareAuth(cfg); e != nil {
			return e
		}
		planCtx, stop := context.WithTimeout(ctx, 900*time.Second)
		manifest, e := RunObserved(planCtx, nil, 2*1024*1024, conversionSerial, "podman", builderArgs(cfg, true)...)
		stop()
		if e != nil {
			return ErrPlan
		}
		planned, e := PlannedBytes(manifest)
		if e != nil {
			return e
		}
		r.PlannedBytes = planned
		r.OutputBytes = outputSize
		plan, _ := json.Marshal(map[string]int64{"plannedBytes": planned, "outputBytes": outputSize})
		if e = writeExclusive("/run/bootc-plan.json", plan); e != nil {
			return e
		}
		if planned > cfg.RequestedBytes || planned > outputSize {
			reportStage("capacity-rejected")
			return errCapacity
		}
		reportStage("build-started")
		if e = prepareAuth(cfg); e != nil {
			return e
		}
		if _, e = RunObserved(ctx, nil, 0, conversionSerial, "podman", builderArgs(cfg, false)...); e != nil {
			return e
		}
		reportStage("artifact-verify")
		files, e := filepath.Glob(scratchRoot + "/attempt/*.raw")
		if e != nil || len(files) != 1 {
			return ErrDisk
		}
		fd, e := syscall.Open(files[0], syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if e != nil {
			return ErrDisk
		}
		artifact := os.NewFile(uintptr(fd), files[0])
		defer artifact.Close()
		info, e := artifact.Stat()
		if e != nil || !info.Mode().IsRegular() || info.Size() != planned {
			return ErrDisk
		}
		hash := sha256.New()
		if _, e = io.CopyN(hash, contextReader{ctx, artifact}, planned); e != nil {
			return e
		}
		digest := hex.EncodeToString(hash.Sum(nil))
		if e = verify.Disk(contextReaderAt{ctx, artifact}, planned, digest); e != nil {
			return e
		}
		reportStage("output-write")
		if e = copyVerifiedArtifact(ctx, artifact, output, planned, outputSize, digest); e != nil {
			return e
		}

		r.Bytes = planned
		r.SHA256 = digest
		return nil
	}
	err := convert()
	if output != nil {
		defer output.Close()
	}
	if !resultReady {
		if scratch != nil {
			_ = scratch.Close()
		}
		return ErrCommand
	}
	if scratch == nil {
		reopened, _, e := openDevice(scratchPath)
		if e != nil {
			return ErrCommand
		}
		scratch = reopened
	}
	defer scratch.Close()
	if err == nil && ctx.Err() == nil {
		r.ConverterExitCode = 0
		r.Outcome = "succeeded"
		r.Stage = "verifying"
		r.Category = "Success"
	} else if errors.Is(err, errCapacity) || errors.Is(err, syscall.ENOSPC) {
		r.Category = "InsufficientCapacity"
	} else if errors.Is(err, ErrPlan) {
		r.Category = "UnsupportedConfiguration"
	}
	return commitGuestResult(scratch, r)
}

// guestOutcomeStage maps our own execution boundaries, never subprocess text.
func guestOutcomeStage(name string) string {
	switch name {
	case "source-pull", "builder-pull", "builder-load":
		return "pulling"
	case "artifact-verify", "output-write":
		return "verifying"
	default:
		return "converting"
	}
}
