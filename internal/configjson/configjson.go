// Package configjson decodes configuration JSON while reporting compatibility
// warnings separately from errors that prevent loading.
package configjson

import (
	"bytes"
	"encoding/json"
	"io"
)

// Unmarshal populates dst using the usual encoding/json rules. Invalid JSON and
// incompatible field types are errors. Fields that strict decoding would reject
// are warnings, so callers can continue accepting older configurations.
//
// At most one warning is returned per call. Custom UnmarshalJSON methods control
// their own validation; opaque JSON fields need a separate call when decoded.
func Unmarshal[T any](data []byte, dst *T) (warning error, err error) {
	if err := json.Unmarshal(data, dst); err != nil {
		return nil, err
	}
	return validate[T](data), nil
}

// Decode reads one JSON value into dst and reports warnings as Unmarshal does.
// Like json.Decoder.Decode, it allows trailing content. It buffers bytes read
// during decoding so strict validation does not need to read the input again.
func Decode[T any](r io.Reader, dst *T) (warning error, err error) {
	var buf bytes.Buffer
	dec := json.NewDecoder(io.TeeReader(r, &buf))
	if err := dec.Decode(dst); err != nil {
		return nil, err
	}
	return validate[T](buf.Bytes()[:dec.InputOffset()]), nil
}

func validate[T any](data []byte) error {
	// Use a fresh value so validation does not apply custom unmarshalling twice
	// to dst or append to existing slices and maps.
	var strict T
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(&strict)
}
