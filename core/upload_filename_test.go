package larkcore_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	agent "github.com/larksuite/oapi-sdk-go/v3/service/agent/v1"
)

type uploadReader struct{ *strings.Reader }

func (uploadReader) Name() string { return "original.txt" }

type uploadClient struct {
	t        *testing.T
	fileName string
	fields   map[string]string
}

func (c *uploadClient) Do(req *http.Request) (*http.Response, error) {
	defer func() {
		if err := req.Body.Close(); err != nil {
			c.t.Errorf("close upload body: %v", err)
		}
	}()
	reader, err := req.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if part.FormName() == "file" {
			c.fileName = part.FileName()
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return nil, err
		}
		c.fields[part.FormName()] = string(data)
		if err := part.Close(); err != nil {
			return nil, err
		}
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"code":0}`)),
	}, nil
}

func TestAgentUploadFilename(t *testing.T) {
	for _, tc := range []struct {
		name          string
		filename      string
		wantFile      string
		omitFilename  bool
		unnamedReader bool
	}{
		{name: "explicit", filename: "report.txt", wantFile: "original.txt"},
		{name: "unicode", filename: "中文报告.txt", wantFile: "original.txt"},
		{name: "unset", omitFilename: true, wantFile: "original.txt"},
		{name: "empty", wantFile: "original.txt"},
		{name: "unnamed reader", unnamedReader: true, filename: "report.txt", wantFile: "unknown-file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &uploadClient{t: t, fields: make(map[string]string)}
			service := agent.New(&larkcore.Config{
				AppId:        "test",
				HttpClient:   client,
				Logger:       larkcore.NewDefaultLogger(larkcore.LogLevelError),
				Serializable: &larkcore.DefaultSerialization{},
			})
			var file io.Reader = uploadReader{Reader: strings.NewReader("contents")}
			if tc.unnamedReader {
				file = strings.NewReader("contents")
			}
			body := agent.NewCreateFileReqBodyBuilder().File(file).Uuid("request-id")
			if !tc.omitFilename {
				body.Filename(tc.filename)
			}
			req := agent.NewCreateFileReqBuilder().Body(body.Build()).Build()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if _, err := service.File.Create(ctx, req, larkcore.WithUserAccessToken(t.Name())); err != nil {
				t.Fatal(err)
			}
			if client.fileName != tc.wantFile {
				t.Fatalf("file part name = %q, want %q", client.fileName, tc.wantFile)
			}
			if name, ok := client.fields["filename"]; name != tc.filename || ok == tc.omitFilename {
				t.Fatalf("unexpected filename field %q (present: %t)", name, ok)
			}
			if client.fields["file"] != "contents" || client.fields["uuid"] != "request-id" {
				t.Fatal("multipart fields mismatch")
			}
		})
	}
}
