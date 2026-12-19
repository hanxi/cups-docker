// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
)

// OPC producers sometimes vary the case of the part name and its .rels name.
func findArchivePart(files map[string]*zip.File, name string) (*zip.File, error) {
	if part := files[name]; part != nil {
		return part, nil
	}
	var match *zip.File
	for candidate, part := range files {
		if !strings.EqualFold(candidate, name) {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("%w: ambiguous package part %q", ErrInvalidOfficeDocument, name)
		}
		match = part
	}
	return match, nil
}

func checkedArchive(src io.ReaderAt, size int64) (map[string]*zip.File, error) {
	archive, err := zip.NewReader(src, size)
	if err != nil {
		return nil, ErrInvalidOfficeDocument
	}
	if len(archive.File) > 4096 {
		return nil, ErrOfficeTooLarge
	}
	files := make(map[string]*zip.File, len(archive.File))
	var total uint64
	for _, file := range archive.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if !filepathInArchive(file.Name) || files[file.Name] != nil {
			return nil, ErrInvalidOfficeDocument
		}
		if file.UncompressedSize64 > maxExpanded-total {
			return nil, ErrOfficeTooLarge
		}
		total += file.UncompressedSize64
		files[file.Name] = file
	}
	return files, nil
}

func filepathInArchive(name string) bool {
	return name != "." && !path.IsAbs(name) && path.Clean(name) == name &&
		name != ".." && !strings.HasPrefix(name, "../") && !strings.Contains(name, "\\")
}

func readFile(ctx context.Context, file *zip.File, limit int64) ([]byte, error) {
	if file == nil {
		return nil, ErrInvalidOfficeDocument
	}
	if file.UncompressedSize64 > uint64(limit) {
		return nil, ErrOfficeTooLarge
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, reader}, limit+1))
	if int64(len(data)) > limit {
		return nil, ErrOfficeTooLarge
	}
	return data, err
}

func archivePath(base, ref string) (string, bool) {
	target, err := url.Parse(ref)
	if err != nil || target.IsAbs() || target.Host != "" || target.Path == "" || path.IsAbs(target.Path) {
		return "", false
	}
	name := path.Join(path.Dir(base), target.Path)
	return name, filepathInArchive(name)
}
