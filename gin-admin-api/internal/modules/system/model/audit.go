package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
)

type JSONDocument []byte

func (j JSONDocument) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	if !json.Valid(j) {
		return nil, errors.New("invalid JSON document")
	}
	return []byte(j), nil
}

func (j *JSONDocument) Scan(value any) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("JSON document must be bytes")
	}
	*j = append((*j)[:0], bytes...)
	return nil
}
