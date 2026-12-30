package loader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	loaderUserAgent    = "NaviServer/1.0 (https://github.com/andre-carbajal/NaviServer)"
	maxLoaderBodyBytes = 16 << 20
	apiStatusErrorFmt  = "API responded with status %d"
)

// sharedLoaderClient reuses http.DefaultTransport's connection pool across requests
// while preserving compatibility with test transport overrides.
var sharedLoaderClient = &http.Client{Timeout: 5 * time.Minute}

func requestGet(ctx context.Context, url string) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", loaderUserAgent)
	return sharedLoaderClient.Do(req)
}

func fetchJSON(ctx context.Context, url string, dst any) error {
	resp, err := requestGet(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(apiStatusErrorFmt, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxLoaderBodyBytes)).Decode(dst)
}

func downloadLoaderFile(ctx context.Context, url, dest string) error {
	return downloadVerifiedLoaderFile(ctx, url, dest, "")
}

func downloadVerifiedLoaderFile(ctx context.Context, url, dest, expectedSHA256 string) error {
	verifyHash := expectedSHA256 != ""
	if verifyHash && !validSHA256(expectedSHA256) {
		return fmt.Errorf("invalid SHA-256 checksum")
	}

	resp, err := requestGet(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("error downloading file: status %d", resp.StatusCode)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = out.Close()
			_ = os.Remove(dest)
		}
	}()

	var writer io.Writer = out
	var hash hash.Hash
	if verifyHash {
		hash = sha256.New()
		writer = io.MultiWriter(out, hash)
	}

	if _, err := io.Copy(writer, resp.Body); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if verifyHash && !strings.EqualFold(expectedSHA256, hex.EncodeToString(hash.Sum(nil))) {
		return fmt.Errorf("downloaded file SHA-256 mismatch")
	}
	keep = true
	return nil
}
