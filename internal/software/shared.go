package software

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// GitBundleFileName is the shared bundle under <prefix>/<test>/software/.
	GitBundleFileName = "repo.bundle"
)

// GitBundlePath is <prefix>/<testName>/software/repo.bundle.
func GitBundlePath(prefix, testName string) string {
	return filepath.Join(Dir(prefix, testName), GitBundleFileName)
}

// UntarArchiveName picks a stable file name for the shared archive from its URL.
func UntarArchiveName(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	if parsed, err := url.Parse(u); err == nil && parsed.Path != "" {
		u = parsed.Path
	}
	base := filepath.Base(u)
	if base == "" || base == "." || base == "/" {
		return "archive" + ArchiveSuffix(rawURL)
	}
	return base
}

// UntarArchivePath is <prefix>/<testName>/software/<archive-name>.
func UntarArchivePath(prefix, testName, rawURL string) string {
	return filepath.Join(Dir(prefix, testName), UntarArchiveName(rawURL))
}

// ArchiveSuffix returns a conventional archive extension from a URL.
func ArchiveSuffix(rawURL string) string {
	u := strings.ToLower(rawURL)
	switch {
	case strings.HasSuffix(u, ".tar.gz"), strings.HasSuffix(u, ".tgz"):
		return ".tar.gz"
	case strings.HasSuffix(u, ".tar.bz2"), strings.HasSuffix(u, ".tbz2"):
		return ".tar.bz2"
	case strings.HasSuffix(u, ".tar.xz"), strings.HasSuffix(u, ".txz"):
		return ".tar.xz"
	case strings.HasSuffix(u, ".tar"):
		return ".tar"
	default:
		return ".tar.gz"
	}
}

// BundleToPrefixes fetches gitURL once, creates a bundle, and copies it into each
// prefix's software dir as repo.bundle for clients to clone from.
func BundleToPrefixes(ctx context.Context, gitURL string, prefixes []string, testName string) error {
	gitURL = strings.TrimSpace(gitURL)
	if gitURL == "" {
		return fmt.Errorf("git_clone_url is empty")
	}
	if len(prefixes) == 0 {
		return fmt.Errorf("no prefixes configured")
	}

	scratch, err := os.MkdirTemp("", "homebench-git-prep-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)

	bare := filepath.Join(scratch, "bare.git")
	bundle := filepath.Join(scratch, GitBundleFileName)

	log.Printf("software: git clone --bare %s", gitURL)
	if err := runGit(ctx, scratch, "clone", "--bare", gitURL, bare); err != nil {
		return fmt.Errorf("git clone --bare: %w", err)
	}
	log.Printf("software: git bundle create %s", bundle)
	if err := runGit(ctx, bare, "bundle", "create", bundle, "--all"); err != nil {
		return fmt.Errorf("git bundle create: %w", err)
	}

	for _, prefix := range prefixes {
		prefix = strings.TrimSpace(prefix)
		if prefix == "" {
			continue
		}
		dir := Dir(prefix, testName)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
		dest := GitBundlePath(prefix, testName)
		log.Printf("software: installing git bundle → %s", dest)
		if err := copyFile(bundle, dest); err != nil {
			return fmt.Errorf("install bundle into %s: %w", dest, err)
		}
	}
	return nil
}

// DownloadUntarToPrefixes downloads the archive once and copies it into each
// prefix's software dir for clients to tar-extract from.
func DownloadUntarToPrefixes(ctx context.Context, archiveURL string, prefixes []string, testName string) error {
	archiveURL = strings.TrimSpace(archiveURL)
	if archiveURL == "" {
		return fmt.Errorf("untar_url is empty")
	}
	if len(prefixes) == 0 {
		return fmt.Errorf("no prefixes configured")
	}

	tmp, err := os.CreateTemp("", "homebench-untar-*"+ArchiveSuffix(archiveURL))
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)

	log.Printf("software: downloading untar archive %s", archiveURL)
	if err := DownloadFile(ctx, archiveURL, tmpPath); err != nil {
		return err
	}

	for _, prefix := range prefixes {
		prefix = strings.TrimSpace(prefix)
		if prefix == "" {
			continue
		}
		dir := Dir(prefix, testName)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
		dest := UntarArchivePath(prefix, testName, archiveURL)
		log.Printf("software: installing untar archive → %s", dest)
		if err := copyFile(tmpPath, dest); err != nil {
			return fmt.Errorf("install archive into %s: %w", dest, err)
		}
	}
	return nil
}

func runGit(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 512 {
			msg = msg[:512] + "…"
		}
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

// copyFile installs src at dest so remote readers never see a partial file:
// write to a temp name in the same directory, fsync (flushes sshfs/NFS/AFS
// write-back caches), verify the size, then rename into place.
func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	want := st.Size()

	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := dest + ".partial"
	_ = os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	cleanup := func() { _ = os.Remove(tmp) }

	n, copyErr := io.Copy(out, in)
	if copyErr != nil {
		_ = out.Close()
		cleanup()
		return copyErr
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		cleanup()
		return fmt.Errorf("fsync %s: %w", tmp, err)
	}
	if err := out.Close(); err != nil {
		cleanup()
		return err
	}
	if n != want {
		cleanup()
		return fmt.Errorf("short copy to %s: wrote %d of %d bytes", tmp, n, want)
	}
	// Re-stat through the filesystem; sshfs may lag, so poll briefly.
	if err := waitForSize(tmp, want, 60*time.Second); err != nil {
		cleanup()
		return err
	}
	_ = os.Remove(dest)
	if err := os.Rename(tmp, dest); err != nil {
		cleanup()
		return err
	}
	if err := waitForSize(dest, want, 60*time.Second); err != nil {
		return err
	}
	// Flush the directory entry on filesystems that support it.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// waitForSize polls until path reports exactly want bytes.
func waitForSize(path string, want int64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var got int64 = -1
	for {
		st, err := os.Stat(path)
		if err == nil {
			got = st.Size()
			if got == want {
				return nil
			}
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("%s not visible after %s: %w", path, timeout, err)
			}
			return fmt.Errorf("%s size %d != expected %d after %s", path, got, want, timeout)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
