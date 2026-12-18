package download

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/storage"
	"github.com/Azure/run-command-extension-linux/pkg/blobutil"
	"github.com/Azure/run-command-extension-linux/pkg/errorutil"
	"github.com/go-kit/kit/log"
)

type clarificationTransport func(*http.Request) (*http.Response, error)

func (f clarificationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type clarificationDownloader struct{ err error }

func (d clarificationDownloader) GetRequest() (*http.Request, error) {
	if d.err != nil {
		return nil, d.err
	}
	return http.NewRequest("GET", "https://example.test/script", nil)
}

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("mock read failure") }
func (failingBody) Close() error             { return nil }

func requireDownloadCode(t *testing.T, want int, err error) {
	t.Helper()
	got, ok := errorutil.Find(err)
	if !ok || got != want {
		t.Fatalf("clarification = %d, %v (%v), want %d", got, ok, err, want)
	}
}

func TestDownloadClarifications(t *testing.T) {
	client := httpClient
	t.Cleanup(func() { httpClient = client })
	_, err := Download(clarificationDownloader{errors.New("mock request failure")})
	requireDownloadCode(t, errorutil.CreateDownloadRequest, err)
	httpClient = &http.Client{Transport: clarificationTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("mock transport failure")
	})}
	_, err = Download(clarificationDownloader{})
	requireDownloadCode(t, errorutil.DownloadRequest, err)
	httpClient.Transport = clarificationTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})
	_, err = Download(clarificationDownloader{})
	requireDownloadCode(t, errorutil.DownloadHTTPStatus, err)
	ctx := log.NewContext(log.NewNopLogger())
	_, err = SaveTo(ctx, clarificationDownloader{}, filepath.Join(t.TempDir(), "missing", "script"), 0600)
	requireDownloadCode(t, errorutil.CreateDownloadFile, err)
	httpClient.Transport = clarificationTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: failingBody{}, Header: make(http.Header)}, nil
	})
	_, err = SaveTo(ctx, clarificationDownloader{}, filepath.Join(t.TempDir(), "script"), 0600)
	requireDownloadCode(t, errorutil.WriteDownloadFile, err)

	_, err = (blobDownload{accountName: "account", accountKey: "%", blob: blobutil.AzureBlobRef{StorageBase: "core.windows.net"}}).getURL()
	requireDownloadCode(t, errorutil.StorageClient, err)
	originalSAS := blobSASURI
	t.Cleanup(func() { blobSASURI = originalSAS })
	blobSASURI = func(storage.BlobStorageClient, string, string, time.Time, string) (string, error) {
		return "", errors.New("mock SAS failure")
	}
	_, err = (blobDownload{accountName: "account", accountKey: "a2V5", blob: blobutil.AzureBlobRef{StorageBase: "core.windows.net", Container: "container", Blob: "script"}}).getURL()
	requireDownloadCode(t, errorutil.StorageSAS, err)
}

func TestDownloadRetriesPreserveClarification(t *testing.T) {
	sleep := ActualSleep
	t.Cleanup(func() { ActualSleep = sleep })
	ActualSleep = func(_ time.Duration) {}
	_, err := SaveTo(log.NewContext(log.NewNopLogger()), clarificationDownloader{errors.New("request failure")}, filepath.Join(t.TempDir(), "script"), os.FileMode(0600))
	requireDownloadCode(t, errorutil.CreateDownloadRequest, err)
}
