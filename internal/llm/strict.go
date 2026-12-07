package llm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The provider is asked for strict structured output, but nothing it returns is
// trusted to follow the schema: these checks repeat the schema's shape locally
// (audit finding L-01), so a provider or adapter that stops enforcing it cannot
// slip a malformed reply through. Values (levels, enums, quotes) are checked
// afterwards by learning.Build and assess.Judge.

var errShape = errors.New("content does not match the schema")

// Every error here is in our own words. encoding/json's errors quote the reply:
// a wrong-typed number appears in full, a syntax error names the character. The
// reply is the provider's, and it can echo the user's text, so those errors are
// never wrapped or logged (audit finding R-01). What is kept is safe to log:
// the kind of problem, a byte offset, and a field name only when it is one of
// the schema's own.
func shapeError(err error, keys ...string) error {
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		return fmt.Errorf("%w: not valid JSON near byte %d", errShape, syntax.Offset)
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return fmt.Errorf("%w: the JSON ends early", errShape)
	case errors.As(err, &typ) && slices.Contains(keys, typ.Field):
		return fmt.Errorf("%w: field %q has the wrong type or is out of range", errShape, typ.Field)
	case errors.As(err, &typ):
		return fmt.Errorf("%w: a value has the wrong type or is out of range", errShape)
	}
	return fmt.Errorf("%w: the JSON could not be read", errShape)
}

// single reads content as exactly one JSON value. Anything after it other than
// white space, such as a second object, is an error.
func single(content string) (json.RawMessage, error) {
	dec := json.NewDecoder(strings.NewReader(content))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, shapeError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: unexpected content after the JSON value", errShape)
	}
	return raw, nil
}

// object decodes raw, which must be a JSON object with exactly the given keys,
// none of them null, into v. Keys are compared exactly: encoding/json alone
// would accept "Name" for "name". The typed decode
// then rejects a value of the wrong type, such as a string where a number goes.
func object(raw json.RawMessage, v any, keys ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return fmt.Errorf("%w: expected an object", errShape)
	}
	for _, k := range keys {
		value, ok := fields[k]
		switch {
		case !ok:
			return fmt.Errorf("%w: missing field %q", errShape, k)
		case bytes.Equal(bytes.TrimSpace(value), []byte("null")):
			return fmt.Errorf("%w: field %q is null", errShape, k)
		}
	}
	if len(fields) != len(keys) {
		return fmt.Errorf("%w: unexpected field", errShape)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return shapeError(err, keys...)
	}
	return nil
}

// list decodes raw, which must be a JSON array, into its elements.
func list(raw json.RawMessage) ([]json.RawMessage, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return nil, fmt.Errorf("%w: expected an array", errShape)
	}
	return items, nil
}
