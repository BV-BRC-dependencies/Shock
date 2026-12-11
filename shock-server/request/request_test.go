package request

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MG-RAST/Shock/shock-server/conf"
)

// trickleReader hands over at most n bytes per Read. That is what a request
// body looks like from inside the server once nginx stops buffering it: the
// client's own pacing reaches us, rather than nginx delivering a complete
// body at local speed.
type trickleReader struct {
	r io.Reader
	n int
}

func (t *trickleReader) Read(p []byte) (int, error) {
	if len(p) > t.n {
		p = p[:t.n]
	}
	return t.r.Read(p)
}

func buildMultipart(t *testing.T, fields map[string]string, files map[string]string) (contentType string, body []byte) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatalf("writing field %s: %v", name, err)
		}
	}
	for name, content := range files {
		part, err := writer.CreateFormFile(name, name)
		if err != nil {
			t.Fatalf("creating file part %s: %v", name, err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatalf("writing file part %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing multipart writer: %v", err)
	}
	return writer.FormDataContentType(), buf.Bytes()
}

func parse(t *testing.T, bytesPerRead int, fields map[string]string, files map[string]string) (map[string]string, map[string]string, error) {
	t.Helper()
	conf.Conf["temp-path"] = t.TempDir()
	contentType, body := buildMultipart(t, fields, files)

	var reader io.Reader = bytes.NewReader(body)
	if bytesPerRead > 0 {
		reader = &trickleReader{r: bytes.NewReader(body), n: bytesPerRead}
	}
	request := httptest.NewRequest("PUT", "/node/aabbccdd", reader)
	request.Header.Set("Content-Type", contentType)

	params, formFiles, err := ParseMultipartForm(request)
	checksums := map[string]string{}
	for name, formFile := range formFiles {
		checksums[name] = formFile.Checksum["md5"]
	}
	return params, checksums, err
}

// The baseline: a body that arrives all at once parses correctly. This is what
// nginx produced when it buffered request bodies.
func TestParseMultipartFormWithAWholeBody(t *testing.T) {
	value := strings.Repeat("0123456789", 40)
	params, _, err := parse(t, 0, map[string]string{"attributes_str": value}, nil)
	if err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	if params["attributes_str"] != value {
		t.Errorf("param is %d bytes, want %d", len(params["attributes_str"]), len(value))
	}
}

// And the case that matters now: the same body delivered a byte at a time.
// A param is read with a single part.Read into a 32 KiB buffer, with no loop,
// so a short read truncates the value silently.
func TestParseMultipartFormWithATrickledBody(t *testing.T) {
	value := strings.Repeat("0123456789", 40)
	params, _, err := parse(t, 1, map[string]string{"attributes_str": value}, nil)
	if err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	if params["attributes_str"] != value {
		t.Errorf("param truncated to %d bytes, want %d: %q",
			len(params["attributes_str"]), len(value), params["attributes_str"])
	}
}

// Every uploaded file must be checksummed, not just the one named "upload":
// the chunks of a parts upload are named by their part number, and parts.json
// keeps a slot for each chunk's md5.
func TestParseMultipartFormChecksumsEveryFile(t *testing.T) {
	const chunk = "chunk one"
	want := fmt.Sprintf("%x", md5.Sum([]byte(chunk)))

	_, checksums, err := parse(t, 0, nil, map[string]string{"upload": "whole file", "1": chunk})
	if err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	if checksums["upload"] == "" {
		t.Error("no md5 recorded for the upload")
	}
	if checksums["1"] != want {
		t.Errorf("md5 for part 1 = %q, want %q", checksums["1"], want)
	}
}

// The old single-Read also broke out of the parsing loop, so everything after
// the first param was dropped: a chunk PUT that carries both "parts" and the
// chunk itself would have stored the param and silently discarded the data.
func TestParseMultipartFormKeepsParsingAfterAParam(t *testing.T) {
	params, checksums, err := parse(t, 0,
		map[string]string{"parts": "close"},
		map[string]string{"1": "chunk one"})
	if err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	if params["parts"] != "close" {
		t.Errorf("params = %v, want parts=close", params)
	}
	if _, present := checksums["1"]; !present {
		t.Error("the file part after the param was dropped")
	}
}

func TestParseMultipartFormRejectsAnOversizedParam(t *testing.T) {
	_, _, err := parse(t, 0, map[string]string{"attributes_str": strings.Repeat("x", maxParamSize+1)}, nil)
	if err == nil {
		t.Fatal("an oversized param was accepted")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Errorf("error = %v, want it to name the size problem", err)
	}
}

// An empty value is a value. The old code treated a zero-length read as a
// reason to stop parsing the request.
func TestParseMultipartFormKeepsAnEmptyParam(t *testing.T) {
	params, _, err := parse(t, 0, map[string]string{"all": ""}, nil)
	if err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	if _, present := params["all"]; !present {
		t.Errorf("an empty param was dropped: %v", params)
	}
}
