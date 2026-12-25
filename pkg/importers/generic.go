package importers

import (
	"cmp"
	"io"
)

func importGeneric(opts Options, body io.ReadCloser) (*Content, error) {
	name := cmp.Or(opts.Name, "workout.gpx")
	t := cmp.Or(opts.Type, "auto")

	b, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}

	g := &Content{
		Filename: name,
		Content:  b,
		Type:     t,
	}

	return g, nil
}
