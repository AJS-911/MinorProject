package middleware

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/respond"
)

const (
	maxBodyBytes         = 64 * 1024
	maxDecompressedBytes = 256 * 1024
)

var errBodyTooLarge = errors.New("request body is too large")

func LimitAndDecompress() gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes))
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			respond.Error(c, http.StatusRequestEntityTooLarge, errBodyTooLarge.Error())
			return
		}
		if err != nil {
			respond.Error(c, http.StatusBadRequest, "could not read the request body")
			return
		}

		if c.GetHeader("Content-Encoding") == "gzip" {
			body, err = gunzip(body)
			if errors.Is(err, errBodyTooLarge) {
				respond.Error(c, http.StatusRequestEntityTooLarge, err.Error())
				return
			}
			if err != nil {
				respond.Error(c, http.StatusBadRequest, "request body is not valid gzip")
				return
			}
			c.Request.Header.Del("Content-Encoding")
		}

		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Next()
	}
}

func gunzip(compressed []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	data, err := io.ReadAll(io.LimitReader(reader, maxDecompressedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDecompressedBytes {
		return nil, errBodyTooLarge
	}
	return data, nil
}
