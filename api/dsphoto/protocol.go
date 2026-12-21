package dsphoto

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	codeUnknown            = 100
	codeBadRequest         = 101
	codeNoSuchAPI          = 102
	codeNoSuchMethod       = 103
	codeUnsupportedVersion = 104
	codeNoPermission       = 105
	codeSessionTimeout     = 106
)

const maxFormBody = 64 << 10

type params struct {
	query  url.Values
	form   url.Values
	merged url.Values
}

type errorBody struct {
	Code int `json:"code"`
}

type responseEnvelope struct {
	Success bool       `json:"success"`
	Data    any        `json:"data,omitempty"`
	Error   *errorBody `json:"error,omitempty"`
}

func setJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		body = []byte(`{"success":false,"error":{"code":100}}`)
		status = http.StatusOK
	}
	setJSONHeaders(w)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeSuccess(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, responseEnvelope{Success: true, Data: data})
}

func writeError(w http.ResponseWriter, code int) {
	setResultCode(w, code)
	writeJSON(w, http.StatusOK, responseEnvelope{Success: false, Error: &errorBody{Code: code}})
}

func writeErrorMethodAware(w http.ResponseWriter, r *http.Request, code int) {
	if r.Method == http.MethodHead {
		setResultCode(w, code)
		setJSONHeaders(w)
		w.WriteHeader(http.StatusOK)
		return
	}
	writeError(w, code)
}

func writeHTTPError(w http.ResponseWriter, status, code int) {
	setResultCode(w, code)
	writeJSON(w, status, responseEnvelope{Success: false, Error: &errorBody{Code: code}})
}

func requestParams(r *http.Request, allowPost bool) (params, int) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return params{}, codeBadRequest
	}
	p := params{query: query, form: url.Values{}, merged: url.Values{}}
	for k, v := range query {
		p.merged[k] = append([]string(nil), v...)
	}

	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return p, 0
	case http.MethodPost:
		if !allowPost {
			return params{}, codeBadRequest
		}
		ct := r.Header.Get("Content-Type")
		if ct != "" {
			mediaType, _, err := mime.ParseMediaType(ct)
			if err != nil || !strings.EqualFold(mediaType, "application/x-www-form-urlencoded") {
				return params{}, codeBadRequest
			}
		}
		if r.Body == nil {
			return p, 0
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, maxFormBody+1))
		if err != nil || len(data) > maxFormBody {
			return params{}, codeBadRequest
		}
		form, err := url.ParseQuery(string(data))
		if err != nil {
			return params{}, codeBadRequest
		}
		p.form = form
		for k, v := range form {
			p.merged[k] = append([]string(nil), v...)
		}
		return p, 0
	default:
		return params{}, codeBadRequest
	}
}

func parseCall(p params, expectedAPI string, methods []string) (string, int) {
	if p.merged.Get("api") == "" {
		return "", codeBadRequest
	}
	if p.merged.Get("api") != expectedAPI {
		return "", codeNoSuchAPI
	}
	method := p.merged.Get("method")
	if method == "" {
		return "", codeBadRequest
	}
	known := false
	for _, m := range methods {
		if method == m {
			known = true
			break
		}
	}
	if !known {
		return "", codeNoSuchMethod
	}
	version := p.merged.Get("version")
	v, err := strconv.Atoi(version)
	if err != nil || v != 1 {
		return "", codeUnsupportedVersion
	}
	return method, 0
}
