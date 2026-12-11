package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

const portableUpdatePrefix = ".oups-update-"
const portableUpdateMaxBytes = 128 << 20

type limitedUpdateWriter struct {
	dst       io.Writer
	remaining int64
}

func (w *limitedUpdateWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, errors.New("portable update exceeds size limit")
	}
	n, err := w.dst.Write(data)
	w.remaining -= int64(n)
	return n, err
}

func stagePortableUpdate(ctx context.Context, provider updater.Provider, release *updater.Release, target, executable string) (string, error) {
	stage, err := os.MkdirTemp(filepath.Dir(target), portableUpdatePrefix)
	if err != nil {
		return "", err
	}
	staged := false
	defer func() {
		if !staged {
			_ = os.RemoveAll(stage)
		}
	}()
	archive, err := os.Create(filepath.Join(stage, "package.zip"))
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	dst := &limitedUpdateWriter{dst: io.MultiWriter(archive, digest), remaining: portableUpdateMaxBytes}
	err = provider.Download(ctx, release, dst, func(int64, int64) {})
	if err := errors.Join(err, archive.Close()); err != nil {
		return "", err
	}
	if release.Verification == nil || !bytes.Equal(digest.Sum(nil), release.Verification.Digest) {
		return "", errors.New("portable update SHA-256 mismatch")
	}
	if err := extractPortableUpdate(ctx, archive.Name(), filepath.Join(stage, "payload"), executable); err != nil {
		return "", err
	}
	if err := os.Remove(archive.Name()); err != nil {
		return "", err
	}
	staged = true
	return stage, nil
}

func isPortableLocale(name string) bool {
	code, ok := strings.CutSuffix(name, ".json")
	return ok && validLocaleCode(code)
}

func extractPortableUpdate(ctx context.Context, archive, dest, executable string) error {
	// Windows PowerShell can use backslashes in ZIP entry names. Validate the
	// normalized names against the portable distribution before opening files.
	z, err := zip.OpenReader(archive)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		if z != nil {
			_ = z.Close()
		}
		return err
	}
	defer z.Close()
	if len(z.File) > 256 {
		return errors.New("too many portable update entries")
	}
	if err := os.MkdirAll(filepath.Join(dest, "locales"), 0700); err != nil {
		return err
	}
	seen := make(map[string]bool)
	remaining := int64(portableUpdateMaxBytes)
	for _, entry := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.ReplaceAll(entry.Name, `\`, "/")
		if name == "locales/" && entry.FileInfo().IsDir() {
			continue
		}
		valid := name == executable || name == "LICENSE.txt" || name == "oups.wav" ||
			(path.Dir(name) == "locales" && name == "locales/"+path.Base(name) && isPortableLocale(path.Base(name)))
		key := strings.ToLower(name)
		if !valid || seen[key] || !entry.Mode().IsRegular() || entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > uint64(remaining) {
			return fmt.Errorf("invalid portable update entry %q", name)
		}
		if err := extractPortableFile(entry, filepath.Join(dest, filepath.FromSlash(name))); err != nil {
			return err
		}
		seen[key] = true
		remaining -= int64(entry.UncompressedSize64)
	}
	if !seen[strings.ToLower(executable)] || !seen["locales/en.json"] || !seen["license.txt"] {
		return errors.New("portable update is missing its executable, English locale or license")
	}
	return nil
}

func extractPortableFile(entry *zip.File, dest string) error {
	reader, err := entry.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	file, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(file, io.LimitReader(reader, int64(entry.UncompressedSize64)+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return err
	}
	if uint64(n) != entry.UncompressedSize64 {
		return fmt.Errorf("unexpected size of %s", entry.Name)
	}
	if filepath.Ext(dest) == ".json" && readLocale(dest) == nil {
		return fmt.Errorf("invalid locale %s", entry.Name)
	}
	return nil
}

type portableReplacement struct {
	source, target, backup string
	hadOld                 bool
}

func applyPortableUpdate(stage, target, executable string, launch func(string) error) (restored bool, err error) {
	install := filepath.Dir(target)
	root, err := os.OpenRoot(install)
	if err != nil {
		return true, err
	}
	defer root.Close()
	stageName := filepath.Base(stage)
	payload := filepath.Join(stageName, "payload")
	backup := filepath.Join(stageName, "backup")
	if err := root.Mkdir(backup, 0700); err != nil {
		return true, err
	}
	var files []portableReplacement
	add := func(src, dst string, optional bool) error {
		source := filepath.Join(payload, src)
		info, err := root.Lstat(source)
		if optional && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("invalid staged file %s: %v", src, err)
		}
		file := portableReplacement{source: source, target: dst, backup: filepath.Join(backup, dst)}
		if info, err := root.Lstat(dst); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("update destination is not a regular file: %s", dst)
			}
			file.hadOld = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		files = append(files, file)
		return nil
	}
	if err := add("LICENSE.txt", "LICENSE.txt", false); err != nil {
		return true, err
	}
	if err := add("oups.wav", "oups.wav", true); err != nil {
		return true, err
	}
	if err := root.Mkdir("locales", 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return true, err
	}
	if info, err := root.Lstat("locales"); err != nil || !info.IsDir() {
		return true, fmt.Errorf("invalid installed locale directory: %v", err)
	}
	if err := root.Mkdir(filepath.Join(backup, "locales"), 0700); err != nil {
		return true, err
	}
	localeFiles, err := root.Open(filepath.Join(payload, "locales"))
	if err != nil {
		return true, err
	}
	locales, err := localeFiles.ReadDir(-1)
	_ = localeFiles.Close()
	if err != nil {
		return true, err
	}
	for _, entry := range locales {
		if !isPortableLocale(entry.Name()) {
			return true, fmt.Errorf("invalid staged locale: %s", entry.Name())
		}
		name := filepath.Join("locales", entry.Name())
		if err := add(name, name, false); err != nil {
			return true, err
		}
	}
	// Put the executable last so package resources are in place before launch.
	if err := add(executable, filepath.Base(target), false); err != nil {
		return true, err
	}
	for _, file := range files {
		if file.hadOld {
			if err := backupPortableFile(root, file.target, file.backup); err != nil {
				return true, err
			}
		}
	}
	installed := 0
	for _, file := range files {
		if err = os.Rename(filepath.Join(install, file.source), filepath.Join(install, file.target)); err != nil {
			break
		}
		installed++
	}
	if err == nil {
		err = launch(target)
	}
	if err == nil {
		return true, nil
	}
	var rollbackErr error
	for i := installed - 1; i >= 0; i-- {
		file := files[i]
		if file.hadOld {
			rollbackErr = errors.Join(rollbackErr, os.Rename(filepath.Join(install, file.backup), filepath.Join(install, file.target)))
		} else {
			rollbackErr = errors.Join(rollbackErr, os.Remove(filepath.Join(install, file.target)))
		}
	}
	return rollbackErr == nil, errors.Join(err, rollbackErr)
}

func backupPortableFile(root *os.Root, source, dest string) error {
	in, err := root.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
