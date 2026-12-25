package converters

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

const (
	maxZipDepth      = 2
	maxZipEntries    = 100
	maxZipEntryBytes = 25 << 20  // 25 MiB per entry
	maxZipTotalBytes = 100 << 20 // 100 MiB cumulative decompressed bytes
)

var (
	ErrArchiveTooDeep        = errors.New("zip archive exceeds maximum nesting depth")
	ErrArchiveTooManyEntries = errors.New("zip archive exceeds maximum entry count")
	ErrArchiveTooLarge       = errors.New("zip archive exceeds maximum decompressed size")
)

type zipBudget struct {
	depth      int
	entries    int
	totalBytes int64
}

func parseZip(content []byte) ([]*model.Workout, error) {
	return parseZipWithBudget(content, &zipBudget{})
}

func parseZipWithBudget(content []byte, budget *zipBudget) ([]*model.Workout, error) {
	if budget.depth >= maxZipDepth {
		return nil, ErrArchiveTooDeep
	}
	budget.depth++
	defer func() { budget.depth-- }()

	zipReader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}

	result := []*model.Workout{}

	// Read supported files from zip archive, skipping directories and unsupported entries.
	for _, zipFile := range zipReader.File {
		if zipFile.FileInfo().IsDir() {
			continue
		}

		budget.entries++
		if budget.entries > maxZipEntries {
			return nil, ErrArchiveTooManyEntries
		}

		remaining := maxZipTotalBytes - budget.totalBytes
		if remaining <= 0 {
			return nil, ErrArchiveTooLarge
		}
		entryLimit := min(int64(maxZipEntryBytes), remaining)

		c, err := readFileFromZip(zipFile, entryLimit)
		if err != nil {
			return nil, err
		}
		budget.totalBytes += int64(len(c))

		var workouts []*model.Workout
		if strings.ToLower(path.Ext(zipFile.Name)) == ".zip" {
			workouts, err = parseZipWithBudget(c, budget)
		} else {
			workouts, err = ParseCollection(zipFile.Name, c)
		}
		if err != nil {
			if errors.Is(err, ErrUnsupportedFile) {
				continue
			}
			return nil, err
		}

		result = append(result, workouts...)
	}

	return result, nil
}

func readFileFromZip(zf *zip.File, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = maxZipEntryBytes
	}
	f, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s", ErrArchiveTooLarge, zf.Name)
	}
	return data, nil
}
