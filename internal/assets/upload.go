package assets

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/lcmaerz/1min-proxy/internal/onemin"
	"github.com/lcmaerz/1min-proxy/internal/safenet"
	"github.com/lcmaerz/1min-proxy/internal/transform"
)

type Uploader struct {
	Client         *onemin.Client
	FetchHTTP      *http.Client
	MaxUploadBytes int64
}

func (u *Uploader) ResolveImages(ctx context.Context, apiKey string, inputs []transform.ImageInput) ([]string, error) {
	paths := make([]string, 0, len(inputs))
	for idx, input := range inputs {
		var (
			fileBytes   []byte
			contentType string
			filename    string
			err         error
		)

		switch {
		case input.DataURL != "":
			fileBytes, contentType, err = transform.DecodeDataURL(input.DataURL)
			if err != nil {
				return nil, err
			}
			filename = fmt.Sprintf("image_%d%s", idx+1, fileExtensionFromContentType(contentType))
		case input.URL != "":
			fileBytes, contentType, filename, err = u.fetchRemote(ctx, input.URL)
			if err != nil {
				return nil, err
			}
		default:
			continue
		}

		if int64(len(fileBytes)) > u.MaxUploadBytes {
			return nil, fmt.Errorf("image exceeds max upload size")
		}

		uploaded, status, body, err := u.Client.UploadAsset(ctx, apiKey, filename, contentType, fileBytes)
		if err != nil {
			return nil, err
		}
		if status >= 400 {
			return nil, fmt.Errorf("asset upload failed status=%d body=%s", status, string(body))
		}
		if uploaded.FileContent.Path == "" {
			return nil, fmt.Errorf("asset upload missing fileContent.path")
		}
		paths = append(paths, uploaded.FileContent.Path)
	}
	return paths, nil
}

func (u *Uploader) UploadBytes(ctx context.Context, apiKey, filename, contentType string, fileBytes []byte) (string, int, []byte, error) {
	resp, status, body, err := u.Client.UploadAsset(ctx, apiKey, filename, contentType, fileBytes)
	if err != nil {
		return "", status, body, err
	}
	return resp.FileContent.Path, status, body, nil
}

func (u *Uploader) fetchRemote(ctx context.Context, rawURL string) ([]byte, string, string, error) {
	if err := safenet.ValidateURL(rawURL); err != nil {
		return nil, "", "", fmt.Errorf("URL not allowed")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", "", fmt.Errorf("create remote fetch request: %w", err)
	}
	resp, err := u.FetchHTTP.Do(req)
	if err != nil {
		return nil, "", "", fmt.Errorf("fetch remote image: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, "", "", fmt.Errorf("fetch remote image status: %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, u.MaxUploadBytes+1)
	fileBytes, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", "", fmt.Errorf("read remote image bytes: %w", err)
	}
	if int64(len(fileBytes)) > u.MaxUploadBytes {
		return nil, "", "", fmt.Errorf("remote image exceeds max upload size")
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	filename := fileNameFromURL(rawURL)
	if filename == "" {
		filename = "remote_image" + fileExtensionFromContentType(contentType)
	}
	return fileBytes, contentType, filename, nil
}

func fileNameFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	base := path.Base(parsed.Path)
	if base == "." || base == "/" {
		return ""
	}
	return base
}

// mediaTypeExtensions pins media types whose stdlib mime mapping varies by Go
// version and OS (e.g. audio/wav has no extension on Go 1.22).
var mediaTypeExtensions = map[string]string{
	"audio/wav":   ".wav",
	"audio/flac":  ".flac",
	"audio/webm":  ".webm",
	"audio/x-m4a": ".m4a",
}

func fileExtensionFromContentType(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ".bin"
	}
	if ext, ok := mediaTypeExtensions[mediaType]; ok {
		return ext
	}
	if strings.HasPrefix(mediaType, "image/") {
		ext, _ := mime.ExtensionsByType(mediaType)
		if len(ext) > 0 {
			return ext[0]
		}
	}
	if strings.HasPrefix(mediaType, "audio/") {
		ext, _ := mime.ExtensionsByType(mediaType)
		if len(ext) > 0 {
			return ext[0]
		}
	}
	return ".bin"
}
