package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newEchoRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/", LimitAndDecompress(), func(c *gin.Context) {
		body, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, string(body))
	})
	return router
}

func gzipData(t *testing.T, data []byte) []byte {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	return buffer.Bytes()
}

func send(router *gin.Engine, body []byte, gzipped bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	if gzipped {
		request.Header.Set("Content-Encoding", "gzip")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestLimitAndDecompress(t *testing.T) {
	router := newEchoRouter()
	payload := []byte(`{"events":[]}`)

	tests := []struct {
		name       string
		body       []byte
		gzipped    bool
		wantStatus int
		wantBody   string
	}{
		{"plain body", payload, false, http.StatusOK, string(payload)},
		{"gzip body", gzipData(t, payload), true, http.StatusOK, string(payload)},
		{"raw body too large", bytes.Repeat([]byte("a"), maxBodyBytes+1), false, http.StatusRequestEntityTooLarge, ""},
		{"decompressed body too large", gzipData(t, bytes.Repeat([]byte("a"), maxDecompressedBytes+1)), true, http.StatusRequestEntityTooLarge, ""},
		{"invalid gzip", []byte("definitely not gzip"), true, http.StatusBadRequest, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(router, tt.body, tt.gzipped)
			if response.Code != tt.wantStatus {
				t.Fatalf("status: got %d, want %d", response.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && response.Body.String() != tt.wantBody {
				t.Fatalf("body: got %q, want %q", response.Body.String(), tt.wantBody)
			}
		})
	}
}
