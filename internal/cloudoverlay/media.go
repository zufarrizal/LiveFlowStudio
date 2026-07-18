package cloudoverlay

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const maximumMediaChunk = int64(1 << 20)

var (
	videoAssetName   = regexp.MustCompile(`^[a-f0-9]{64}\.(mp4|webm|ogv|m4v)$`)
	pictureAssetName = regexp.MustCompile(`^[a-f0-9]{64}\.(png|jpg|jpeg|gif|webp)$`)
)

type MediaRequest struct {
	Type      string `json:"type"`
	RequestID string `json:"requestId"`
	Kind      string `json:"kind"`
	AssetID   string `json:"assetId"`
	Range     string `json:"range"`
	MaxBytes  int64  `json:"maxBytes"`
}

type MediaResponse struct {
	Type         string `json:"type"`
	RequestID    string `json:"requestId"`
	Status       int    `json:"status"`
	ContentType  string `json:"contentType,omitempty"`
	ContentRange string `json:"contentRange,omitempty"`
	Data         []byte `json:"data,omitempty"`
	Error        string `json:"error,omitempty"`
}

type MediaHandler func(MediaRequest) MediaResponse

func ReadVideoAsset(request MediaRequest, directory string) MediaResponse {
	return readMediaAsset(request, directory, "video", videoAssetName)
}

func ReadPictureAsset(request MediaRequest, directory string) MediaResponse {
	return readMediaAsset(request, directory, "picture", pictureAssetName)
}

func readMediaAsset(request MediaRequest, directory, kind string, assetPattern *regexp.Regexp) MediaResponse {
	response := MediaResponse{Type: "media.response", RequestID: request.RequestID}
	assetID := strings.ToLower(strings.TrimSpace(request.AssetID))
	if request.Kind != kind || !assetPattern.MatchString(assetID) || filepath.Base(assetID) != assetID {
		response.Status = http.StatusBadRequest
		response.Error = "invalid local " + kind + " asset"
		return response
	}
	directory = filepath.Clean(strings.TrimSpace(directory))
	if directory == "" || directory == "." {
		response.Status = http.StatusServiceUnavailable
		response.Error = "local " + kind + " directory is unavailable"
		return response
	}
	file, err := os.Open(filepath.Join(directory, assetID))
	if err != nil {
		response.Status = http.StatusNotFound
		response.Error = "local " + kind + " was not found"
		return response
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		response.Status = http.StatusNotFound
		response.Error = "local " + kind + " is unavailable"
		return response
	}

	maxBytes := request.MaxBytes
	if maxBytes <= 0 || maxBytes > maximumMediaChunk {
		maxBytes = maximumMediaChunk
	}
	start, end, partial, err := mediaRange(request.Range, info.Size(), maxBytes)
	if err != nil {
		response.Status = http.StatusRequestedRangeNotSatisfiable
		response.ContentRange = fmt.Sprintf("bytes */%d", info.Size())
		response.Error = err.Error()
		return response
	}
	length := end - start + 1
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		response.Status = http.StatusInternalServerError
		response.Error = "seek local " + kind
		return response
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(file, data); err != nil {
		response.Status = http.StatusInternalServerError
		response.Error = "read local " + kind
		return response
	}
	contentType := mime.TypeByExtension(filepath.Ext(assetID))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	response.Status = http.StatusOK
	if partial {
		response.Status = http.StatusPartialContent
		response.ContentRange = fmt.Sprintf("bytes %d-%d/%d", start, end, info.Size())
	}
	response.ContentType = contentType
	response.Data = data
	return response
}

func mediaRange(header string, size, maxBytes int64) (int64, int64, bool, error) {
	if size <= 0 {
		return 0, 0, false, errors.New("media is empty")
	}
	header = strings.TrimSpace(header)
	start, end := int64(0), size-1
	partial := false
	if header != "" {
		if !strings.HasPrefix(strings.ToLower(header), "bytes=") || strings.Contains(header, ",") {
			return 0, 0, false, errors.New("unsupported byte range")
		}
		parts := strings.SplitN(strings.TrimSpace(header[len("bytes="):]), "-", 2)
		if len(parts) != 2 {
			return 0, 0, false, errors.New("invalid byte range")
		}
		if parts[0] == "" {
			suffix, err := strconv.ParseInt(parts[1], 10, 64)
			if err != nil || suffix <= 0 {
				return 0, 0, false, errors.New("invalid byte range")
			}
			if suffix > size {
				suffix = size
			}
			start = size - suffix
		} else {
			parsedStart, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil || parsedStart < 0 || parsedStart >= size {
				return 0, 0, false, errors.New("byte range is outside the media")
			}
			start = parsedStart
			if parts[1] != "" {
				parsedEnd, err := strconv.ParseInt(parts[1], 10, 64)
				if err != nil || parsedEnd < start {
					return 0, 0, false, errors.New("invalid byte range")
				}
				end = min(parsedEnd, size-1)
			}
		}
		partial = true
	}
	if end-start+1 > maxBytes {
		end = start + maxBytes - 1
		partial = true
	}
	return start, end, partial, nil
}
