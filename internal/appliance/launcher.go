//go:build linux

package appliance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

func createOutput(cfg Config) (*os.File, error) {
	if cfg.OutputMode == "Block" {
		file, _, e := openDevice("/dev/bootc-output")
		return file, e
	}
	return createFilesystemOutput("/output", cfg.RequestedBytes)
}

func createFilesystemOutput(directory string, requested int64) (*os.File, error) {
	path := directory + "/disk.img"
	fd, e := syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if e != nil {
		return nil, ErrDisk
	}
	file := os.NewFile(uintptr(fd), path)
	var stat syscall.Statfs_t
	if syscall.Statfs(directory, &stat) != nil || stat.Bsize <= 0 || stat.Bavail == 0 {
		_ = file.Close()
		return nil, ErrDisk
	}
	capacity := int64(math.MaxInt64 / 512 * 512)
	if stat.Bavail <= uint64(math.MaxInt64/stat.Bsize) {
		capacity = int64(stat.Bavail) * stat.Bsize / 512 * 512
	}
	capacity = min(capacity, requested)
	if capacity <= 0 || file.Truncate(capacity) != nil || file.Chmod(0666) != nil || file.Sync() != nil {
		_ = file.Close()
		return nil, ErrDisk
	}
	return file, nil
}

// Launch starts one disposable QEMU guest and a selected read-only credential
// helper, then kills and reaps both process groups on every exit path.
// A zero QEMU exit is only cessation; the controller still needs readback proof.
func Launch(parent context.Context, cfg Config) (resultErr error) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(cfg.DeadlineSeconds)*time.Second)
	defer cancel()
	if !uuidPattern.MatchString(cfg.WorkerUID) {
		return ErrPlan
	}
	scratch, size, e := openDevice("/dev/bootc-scratch")
	if e != nil || size < cfg.ScratchBytes {
		if scratch != nil {
			_ = scratch.Close()
		}
		return ErrDisk
	}
	defer scratch.Close()
	output, e := createOutput(cfg)
	if e != nil {
		return e
	}
	defer output.Close()
	// QEMU selects fdset entries by access/direct-I/O flags. Its cache=none
	// backend requires O_DIRECT on these retained descriptors; opening another
	// path would lose the exclusive filesystem output and disk identity checks.
	files := []*os.File{scratch, output}
	for _, file := range []*os.File{scratch, output} {
		flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETFL, 0)
		if errno != 0 {
			return ErrDisk
		}
		if _, _, errno = syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_SETFL, flags|syscall.O_DIRECT); errno != 0 {
			return ErrDisk
		}
		// QEMU also opens the backend read-only while probing it. Reopen the
		// retained descriptor, never the original mutable filesystem name.
		probe, err := os.OpenFile("/proc/self/fd/"+strconv.FormatUint(uint64(file.Fd()), 10), os.O_RDONLY|syscall.O_DIRECT|syscall.O_NONBLOCK, 0)
		if err != nil {
			return ErrDisk
		}
		defer probe.Close()
		originalInfo, firstErr := file.Stat()
		probeInfo, secondErr := probe.Stat()
		if firstErr != nil || secondErr != nil || !os.SameFile(originalInfo, probeInfo) {
			return ErrDisk
		}
		files = append(files, probe)
	}
	a, e := scratch.Stat()
	if e != nil {
		return ErrDisk
	}
	b, e := output.Stat()
	if e != nil || os.SameFile(a, b) {
		return ErrDisk
	}
	config, e := json.Marshal(cfg)
	if e != nil || writeExclusive("/work/guest.json", config) != nil {
		return ErrPlan
	}
	if _, e = os.Lstat("/work/os.qcow2"); !os.IsNotExist(e) {
		return ErrDisk
	}
	if _, e = Run(ctx, nil, 0, "qemu-img", "create", "-f", "qcow2", "-F", "raw", "-b", "/appliance/disk.raw", "/work/os.qcow2"); e != nil {
		return e
	}
	var helper *exec.Cmd
	var helperDone chan error
	var helperStopped chan struct{}
	if cfg.CredentialMode != "anonymous" {
		helper = exec.CommandContext(ctx, "/usr/libexec/virtiofsd", "--shared-dir", "/credentials", "--socket-path", "/work/credentials.sock", "--sandbox", "none", "--readonly", "--cache", "never", "--inode-file-handles=never", "--translate-uid", "squash-guest:0:"+strconv.Itoa(os.Getuid())+":4294967295", "--translate-gid", "squash-guest:0:"+strconv.Itoa(os.Getgid())+":4294967295")
		helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		helper.Cancel = func() error { return syscall.Kill(-helper.Process.Pid, syscall.SIGKILL) }
		helper.WaitDelay = 5 * time.Second
		if helper.Start() != nil {
			return ErrCommand
		}
		helperDone = make(chan error, 1)
		helperStopped = make(chan struct{})
		go func() { helperDone <- helper.Wait(); close(helperStopped) }()
		defer func() {
			_ = syscall.Kill(-helper.Process.Pid, syscall.SIGKILL)
			<-helperStopped
			if reapGroup(helper.Process.Pid) != nil {
				resultErr = ErrCommand
			}
		}()
		deadline := time.Now().Add(30 * time.Second)
		for {
			select {
			case <-helperStopped:
				return ErrCommand
			default:
			}
			if info, e := os.Lstat("/work/credentials.sock"); e == nil && info.Mode()&os.ModeSocket != 0 {
				break
			}
			if ctx.Err() != nil || time.Now().After(deadline) {
				return ErrCommand
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	outputDriver := "host_device"
	if cfg.OutputMode == "Filesystem" {
		outputDriver = "file"
	}
	args := []string{"-object", "memory-backend-memfd,id=mem,size=8192M,share=on", "-machine", "q35,accel=kvm,memory-backend=mem", "-cpu", "host", "-smp", "2", "-m", "8192", "-nodefaults", "-display", "none", "-monitor", "none", "-serial", "stdio",
		"-drive", "file=/work/os.qcow2,format=qcow2,if=none,id=os,cache=none", "-device", "virtio-blk-pci,drive=os,bootindex=1",
		"-add-fd", "fd=3,set=1,opaque=scratch", "-add-fd", "fd=5,set=1,opaque=scratch-probe", "-drive", "file.driver=host_device,file.filename=/dev/fdset/1,format=raw,if=none,id=scratch,cache=none", "-device", "virtio-blk-pci,drive=scratch,serial=scratch-" + cfg.InvocationID[:8],
		"-add-fd", "fd=4,set=2,opaque=output", "-add-fd", "fd=6,set=2,opaque=output-probe", "-drive", "file.driver=" + outputDriver + ",file.filename=/dev/fdset/2,format=raw,if=none,id=output,cache=none", "-device", "virtio-blk-pci,drive=output,serial=output-" + cfg.InvocationID[:8],
		"-fw_cfg", "name=opt/bootc/config,file=/work/guest.json", "-netdev", "user,id=net0", "-device", "virtio-net-pci,netdev=net0,mac=52:54:00:12:34:56", "-boot", "strict=on", "-no-reboot"}
	if helper != nil {
		args = append(args, "-chardev", "socket,id=credentials,path=/work/credentials.sock", "-device", "vhost-user-fs-pci,chardev=credentials,tag=credentials")
	}
	var trustHelper *exec.Cmd
	if cfg.TrustSHA256 != "" {
		if e = os.MkdirAll("/work", 0700); e != nil {
			return ErrCommand
		}
		trustHelper = exec.CommandContext(ctx, "/usr/libexec/virtiofsd", "--shared-dir", "/trust", "--socket-path", "/work/trust.sock", "--sandbox", "none", "--readonly", "--cache", "never", "--inode-file-handles=never", "--translate-uid", "squash-guest:0:"+strconv.Itoa(os.Getuid())+":4294967295", "--translate-gid", "squash-guest:0:"+strconv.Itoa(os.Getgid())+":4294967295")
		trustHelper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		trustHelper.Cancel = func() error { return syscall.Kill(-trustHelper.Process.Pid, syscall.SIGKILL) }
		trustHelper.WaitDelay = 5 * time.Second
		if trustHelper.Start() != nil {
			return ErrCommand
		}
		defer func() { _ = syscall.Kill(-trustHelper.Process.Pid, syscall.SIGKILL); _ = trustHelper.Wait() }()
		deadline := time.Now().Add(30 * time.Second)
		for {
			if info, err := os.Lstat("/work/trust.sock"); err == nil && info.Mode()&os.ModeSocket != 0 {
				break
			}
			if ctx.Err() != nil || time.Now().After(deadline) {
				return ErrCommand
			}
			time.Sleep(20 * time.Millisecond)
		}
		args = append(args, "-chardev", "socket,id=trustfs,path=/work/trust.sock", "-device", "vhost-user-fs-pci,chardev=trustfs,tag=trust")
	}
	fmt.Println("bootc-appliance stage=guest-start")
	qemuDone := make(chan error, 1)
	qemuStopped := make(chan struct{})
	go func() {
		_, err := RunFilesLogged(ctx, files, cfg.LogLevel, "/usr/libexec/qemu-kvm", args...)
		qemuDone <- err
		close(qemuStopped)
	}()
	defer func() {
		cancel()
		<-qemuStopped
	}()
	if e = waitRuntime(ctx, qemuDone, helperDone, runtimeTeardownGrace); e != nil {
		return ErrCommand
	}
	fmt.Println("bootc-appliance stage=guest-stopped")
	return nil
}
