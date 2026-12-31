package auth

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/patrick-fu/grok-search-cli/internal/search"
)

func (loader Loader) LoadForSearch(ctx context.Context, path string, now func() time.Time, automatic bool) (Credential, *search.Error) {
	home, err := os.UserHomeDir()
	root := filepath.Join(home, ".grok")
	if !automatic || err != nil || !filepath.IsAbs(home) || path != filepath.Join(root, "auth.json") {
		return loader.Load(path, now())
	}

	// Grok replaces auth.json atomically. Lock the stable directory before the first read.
	dir, err := osFileSystem{}.OpenReadOnlyNoFollow(root)
	if err != nil {
		return loader.Load(path, now())
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || !info.IsDir() || !trusted(info) {
		return Credential{}, search.NewError(search.ErrorAuthInsecure)
	}

	renewCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return Credential{}, search.NewError(search.ErrorAuthUnreadable)
		}
		select {
		case <-renewCtx.Done():
			return Credential{}, search.NewError(search.ErrorRequestTimeout)
		case <-time.After(50 * time.Millisecond):
		}
	}

	cred, loadErr := loader.Load(path, now())
	if loadErr == nil || loadErr.Code != search.ErrorAuthExpired {
		return cred, loadErr
	}
	binary := grokBinary(root)
	if binary == "" {
		return Credential{}, loadErr
	}
	work, err := os.MkdirTemp("", "grok-search-renew-")
	if err != nil {
		return Credential{}, search.NewError(search.ErrorInternal)
	}
	defer os.RemoveAll(work)
	cmd := exec.CommandContext(renewCtx, binary, "models")
	cmd.Dir = work
	cmd.Env = []string{"HOME=" + home, "GROK_HOME=" + root, "PATH=/usr/bin:/bin", "TMPDIR=" + work, "BROWSER=/usr/bin/false"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// Listing models may fail or time out after the login has already been renewed.
	_ = cmd.Run()
	if ctx.Err() != nil {
		return Credential{}, search.NewError(search.ErrorRequestTimeout)
	}
	return loader.Load(path, now())
}

func grokBinary(root string) string {
	bin := filepath.Join(root, "bin")
	if info, err := os.Lstat(bin); err != nil || !info.IsDir() || !trusted(info) {
		return ""
	}
	path := filepath.Join(bin, "grok")
	// The official installer links bin/grok to a versioned binary in downloads.
	if target, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(bin, target)
		}
		downloads := filepath.Join(root, "downloads")
		if filepath.Dir(target) != downloads {
			return ""
		}
		if info, err := os.Lstat(downloads); err != nil || !info.IsDir() || !trusted(info) {
			return ""
		}
		path = filepath.Clean(target)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !trusted(info) || info.Mode().Perm()&0o100 == 0 {
		return ""
	}
	return path
}

func trusted(info os.FileInfo) bool {
	uid, ok := ownerID(info)
	return ok && uid == uint32(os.Geteuid()) && info.Mode().Perm()&0o022 == 0
}
