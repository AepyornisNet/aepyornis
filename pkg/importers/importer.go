package importers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

var ErrUnsupportedProgram = errors.New("unsupported program")

type Content struct {
	Filename string
	Notes    string
	Type     string
	Content  []byte
}

type Options struct {
	Name    string
	Type    string
	Headers http.Header
}

func Import(program string, opts Options, body io.ReadCloser) (*Content, error) {
	defer body.Close()

	switch program {
	case "generic":
		return importGeneric(opts, body)
	case "fitotrack":
		return importFitotrack(opts, body)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedProgram, program)
	}
}
