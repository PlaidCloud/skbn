package skbn

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"
)

func TestUploadToGcs(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		wantErr bool
	}{
		{"rejected upload returns error", http.StatusForbidden, true},
		{"accepted upload returns nil", http.StatusOK, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			var body atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				b, _ := io.ReadAll(r.Body)
				body.Store(string(b))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if _, err := w.Write([]byte("{}")); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()
			ctx := context.Background()
			client, err := storage.NewClient(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			if err != nil {
				t.Fatal(err)
			}
			err = UploadToGcs(ctx, client, "bucket/obj", "obj", strings.NewReader("payload"))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !strings.Contains(err.Error(), "403") {
				t.Fatalf("err = %v, want the 403 response", err)
			}
			if !tc.wantErr {
				if got, _ := body.Load().(string); !strings.Contains(got, "payload") {
					t.Fatalf("uploaded body %q does not contain the payload", got)
				}
			}
			if n := requests.Load(); n != 1 {
				t.Fatalf("requests = %d, want 1 (Close failure must not retry)", n)
			}
		})
	}
}

// failingReader yields data, then one error, then EOF, like a source whose
// stream breaks partway and whose remainder a retry would copy.
type failingReader struct {
	data   string
	failed bool
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.data != "" {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	if !r.failed {
		r.failed = true
		return 0, errors.New("stream broke")
	}
	return 0, io.EOF
}

func TestUploadToGcsSourceFailsMidStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte("{}")); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	client, err := storage.NewClient(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	err = UploadToGcs(ctx, client, "bucket/obj", "obj", &failingReader{data: "partial"})
	if err == nil || !strings.Contains(err.Error(), "stream broke") {
		t.Fatalf("err = %v, want the stream error, not a truncated upload reported as success", err)
	}
}
