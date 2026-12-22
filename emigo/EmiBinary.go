package emigo

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

/**
* The emi binary encoding of a dto: the compiler gives every dto (and action
* request/response body) made of numbers, booleans, strings and objects of
* those AppendEmiBinary,
* MarshalEmiBinary and UnmarshalEmiBinary (lib/golang/go-binary.go; the C
* target writes the same bytes, lib/c/c-binary.go). Over http a client asks
* for it with headers:
*
*   Content-Type: application/x-emi-binary   the request body is binary
*   Accept: application/x-emi-binary         answer binary
*
* BindGinRequestBody / BindHttpRequestBody decode such a body, RenderGinResult
* / RenderHttpResult answer so when the payload has the encoding; a payload
* which has not (an error envelope, a dto with an array) falls back to json.
**/

// EmiBinaryContentType is the media type of a body in the emi binary encoding.
const EmiBinaryContentType = "application/x-emi-binary"

// EmiBinaryMarshaler is a value which can be written in the emi binary encoding.
type EmiBinaryMarshaler interface {
	MarshalEmiBinary() ([]byte, error)
}

// EmiBinaryUnmarshaler is a value which can be read from the emi binary encoding.
type EmiBinaryUnmarshaler interface {
	UnmarshalEmiBinary(data []byte) error
}

// EmiBinaryLengthError: a message is not as long as its type and has-value bits say.
type EmiBinaryLengthError struct {
	Type string
	Got  int
	Want int
}

func (e *EmiBinaryLengthError) Error() string {
	return fmt.Sprintf("emi binary %s: %d bytes, want %d", e.Type, e.Got, e.Want)
}

// ErrEmiBinaryUnsupported: a binary body was sent for a type which has no binary encoding.
var ErrEmiBinaryUnsupported = errors.New("this body has no emi binary encoding (only dtos made of numbers, booleans, strings and objects of those have one)")

// IsEmiBinaryMedia tells whether a Content-Type or Accept header value names the emi binary encoding.
func IsEmiBinaryMedia(header string) bool {
	return strings.Contains(header, EmiBinaryContentType)
}

// BindEmiBinaryBytes reads data into target, which has to be an EmiBinaryUnmarshaler.
func BindEmiBinaryBytes(data []byte, target any) error {
	u, ok := target.(EmiBinaryUnmarshaler)
	if !ok {
		return &BindDecodingError{Format: "emi-binary", Err: ErrEmiBinaryUnsupported}
	}
	if err := u.UnmarshalEmiBinary(data); err != nil {
		return &BindDecodingError{Format: "emi-binary", Err: err}
	}
	return nil
}

// ReadEmiBinaryString reads a string of the emi binary encoding at the start of data (its byte length as an
// unsigned varint, then the bytes) and returns it and the bytes it took. field names it in an error.
func ReadEmiBinaryString(data []byte, field string) (string, int, error) {
	n, k := binary.Uvarint(data)
	if k <= 0 {
		return "", 0, &EmiBinaryLengthError{Type: field, Got: len(data), Want: len(data) + 1}
	}
	if n > uint64(len(data)-k) {
		return "", 0, &EmiBinaryLengthError{Type: field, Got: len(data), Want: k + int(min(n, uint64(1<<31)))}
	}
	return string(data[k : k+int(n)]), k + int(n), nil
}
