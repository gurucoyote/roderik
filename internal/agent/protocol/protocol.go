package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const Version = 1

var (
	ErrInvalidVersion = errors.New("invalid version")
	ErrMissingID      = errors.New("missing id")
	ErrMissingAction  = errors.New("missing action")
	ErrMissingSuccess = errors.New("missing success")
	ErrMissingError   = errors.New("missing error")
)

type Request struct {
	Version int             `json:"version"`
	ID      string          `json:"id"`
	Action  string          `json:"action"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (r Request) Validate() error {
	if r.Version != Version {
		return ErrInvalidVersion
	}
	if r.ID == "" {
		return ErrMissingID
	}
	if r.Action == "" {
		return ErrMissingAction
	}
	return nil
}

type Response struct {
	Version int             `json:"version"`
	ID      string          `json:"id"`
	Success *bool           `json:"success"`
	Data    json.RawMessage `json:"data,omitempty"`
	Error   string          `json:"error,omitempty"`
}

func (r Response) Validate() error {
	if r.Version != Version {
		return ErrInvalidVersion
	}
	if r.ID == "" {
		return ErrMissingID
	}
	if r.Success == nil {
		return ErrMissingSuccess
	}
	if !*r.Success && r.Error == "" {
		return ErrMissingError
	}
	return nil
}

func DecodeRequest(line []byte) (Request, error) {
	var req Request
	if err := decodeStrict(line, &req); err != nil {
		return Request{}, fmt.Errorf("decode request: %w", err)
	}
	if err := req.Validate(); err != nil {
		return Request{}, err
	}
	return req, nil
}

func DecodeResponse(line []byte) (Response, error) {
	var resp Response
	if err := decodeStrict(line, &resp); err != nil {
		return Response{}, fmt.Errorf("decode response: %w", err)
	}
	if err := resp.Validate(); err != nil {
		return Response{}, err
	}
	return resp, nil
}

func EncodeRequest(w io.Writer, req Request) error {
	if err := req.Validate(); err != nil {
		return err
	}
	return encodeLine(w, req)
}

func EncodeResponse(w io.Writer, resp Response) error {
	if err := resp.Validate(); err != nil {
		return err
	}
	return encodeLine(w, resp)
}

func encodeLine(w io.Writer, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := w.Write(payload); err != nil {
		return err
	}
	_, err = w.Write([]byte("\n"))
	return err
}

func decodeStrict(line []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("extra data")
		}
		return err
	}
	return nil
}
