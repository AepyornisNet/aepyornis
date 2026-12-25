package converters

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

func parseZip(content []byte) ([]*model.Workout, error) {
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

		c, err := readFileFromZip(zipFile)
		if err != nil {
			return nil, err
		}

		workouts, err := ParseCollection(zipFile.Name, c)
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

func readFileFromZip(zf *zip.File) ([]byte, error) {
	f, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return io.ReadAll(f)
}
