package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

type requestSpec struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	Multipart map[string]any    `json:"multipart"`
	Body      any               `json:"body"`
	JSON      any               `json:"json"`
}

func (s *session) isImage(v any) bool {
	ref, ok := v.(map[string]any)
	return ok && ref["__kairoImage"] == s.name
}

// Substitute the reference once, letting encoding/json encode []byte as Base64.
func (s *session) jsonImage(v any, found *bool) (any, error) {
	if s.isImage(v) {
		if *found {
			return nil, ErrRequest
		}
		*found = true
		return s.png, nil
	}
	var err error
	switch obj := v.(type) {
	case map[string]any:
		for key, child := range obj {
			if obj[key], err = s.jsonImage(child, found); err != nil {
				return nil, err
			}
		}
	case []any:
		for i, child := range obj {
			if obj[i], err = s.jsonImage(child, found); err != nil {
				return nil, err
			}
		}
	}
	return v, nil
}

// Keep the PNG out of the multipart buffer. Text fields come first, so the
// file fits between the header and closing boundary without an extra copy.
func (s *session) multipartBody(fields map[string]any) (io.Reader, int64, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	var file string
	for name, value := range fields {
		if name == "" || strings.ContainsAny(name, "\r\n") {
			return nil, 0, "", ErrRequest
		}
		if s.isImage(value) {
			if file != "" {
				return nil, 0, "", ErrRequest
			}
			file = name
			continue
		}
		text, ok := value.(string)
		if !ok || w.WriteField(name, text) != nil {
			return nil, 0, "", ErrRequest
		}
	}
	if file == "" {
		return nil, 0, "", ErrRequest
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", multipart.FileContentDisposition(file, s.name))
	h.Set("Content-Type", "image/png")
	if _, err := w.CreatePart(h); err != nil {
		return nil, 0, "", err
	}
	split := buf.Len()
	if err := w.Close(); err != nil {
		return nil, 0, "", err
	}
	data := buf.Bytes()
	return io.MultiReader(bytes.NewReader(data[:split]), bytes.NewReader(s.png), bytes.NewReader(data[split:])), int64(len(data) + len(s.png)), w.FormDataContentType(), nil
}

func (s *session) request(ctx context.Context, spec requestSpec) (map[string]any, error) {
	u, err := url.Parse(spec.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, ErrRequest
	}
	method := strings.ToUpper(spec.Method)
	if method == "" {
		method = http.MethodPost
	}
	if method != "POST" && method != "PUT" && method != "PATCH" && method != "GET" {
		return nil, ErrRequest
	}
	var body io.Reader
	var length int64
	var contentType string
	hasImage := false
	switch {
	case spec.Multipart != nil:
		if spec.Body != nil || spec.JSON != nil {
			return nil, ErrRequest
		}
		body, length, contentType, err = s.multipartBody(spec.Multipart)
		if err != nil {
			return nil, ErrRequest
		}
		hasImage = true
	case spec.JSON != nil:
		if spec.Body != nil {
			return nil, ErrRequest
		}
		obj, err := s.jsonImage(spec.JSON, &hasImage)
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(obj)
		if err != nil {
			return nil, ErrRequest
		}
		body, contentType = bytes.NewReader(data), "application/json"
	case s.isImage(spec.Body):
		body, contentType = bytes.NewReader(s.png), "image/png"
		hasImage = true
	case spec.Body != nil:
		text, ok := spec.Body.(string)
		if !ok {
			return nil, ErrRequest
		}
		body = strings.NewReader(text)
	}
	if method == "GET" && body != nil {
		return nil, ErrRequest
	}
	req, err := http.NewRequestWithContext(ctx, method, spec.URL, body)
	if err != nil {
		return nil, ErrRequest
	}
	for name, v := range spec.Headers {
		if strings.ContainsAny(name+v, "\r\n") {
			return nil, ErrRequest
		}
		req.Header.Set(name, v)
	}
	if length != 0 {
		req.ContentLength = length
	}
	if contentType != "" && (spec.Multipart != nil || req.Header.Get("Content-Type") == "") {
		req.Header.Set("Content-Type", contentType)
	}
	if hasImage {
		if s.preview != "" {
			return nil, ErrRequest
		}
		s.preview = method + "  " + u.Host
	}
	if s.client == nil {
		return map[string]any{"status": 200, "text": `{"success":true}`, "json": map[string]any{"success": true}}, nil
	}
	if strings.EqualFold(u.Hostname(), "example.com") {
		return nil, ErrRequest
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, ErrFailed
	}
	defer func() { _ = res.Body.Close() }()
	const maxResponse = 1 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return nil, ErrFailed
	}
	var parsed any
	if json.Unmarshal(data, &parsed) != nil {
		parsed = nil
	}
	return map[string]any{"status": res.StatusCode, "text": string(data), "json": parsed}, nil
}
