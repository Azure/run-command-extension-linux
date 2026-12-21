package blobutil

import (
	"testing"

	"github.com/Azure/run-command-extension-linux/pkg/errorutil"
)

func TestBlobClarifications(t *testing.T) {
	for _, tt := range []struct {
		url  string
		code int
	}{
		{"%", errorutil.InvalidBlobURL},
		{"ftp://account.blob.core.windows.net/script", errorutil.UnsupportedBlobScheme},
		{"https://localhost/script", errorutil.InvalidBlobHost},
		{"https://account.file.core.windows.net/script", errorutil.InvalidBlobHostFormat},
		{"https://account.blob./script", errorutil.MissingBlobEndpoint},
		{"https://account.blob.core.windows.net/", errorutil.MissingBlobName},
	} {
		t.Run(tt.url, func(t *testing.T) {
			_, err := ParseBlobURL(tt.url)
			code, ok := errorutil.Find(err)
			if !ok || code != tt.code {
				t.Fatalf("got %d, %v (%v), want %d", code, ok, err, tt.code)
			}
		})
	}
}
