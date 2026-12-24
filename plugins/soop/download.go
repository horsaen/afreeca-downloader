package soop

import (
	"bufio"
	"fmt"
	"horsaen/afreeca-downloader/tools"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	maxPlaylistFailures = 6
	maxSegmentRetries   = 4
	pollInterval        = 3 * time.Second
	retryBaseDelay      = 2 * time.Second
	maxRetryDelay       = 10 * time.Second
	segmentRetryDelay   = 1 * time.Second
)

func isPermanentPlaylistStatus(statusCode int) bool {
	return statusCode >= http.StatusBadRequest &&
		statusCode < http.StatusInternalServerError &&
		statusCode != http.StatusTooManyRequests
}

func isPermanentSegmentStatus(statusCode int) bool {
	return statusCode == http.StatusUnauthorized ||
		statusCode == http.StatusForbidden ||
		statusCode == http.StatusGone
}

func backoffDelay(failures int) time.Duration {
	delay := retryBaseDelay * time.Duration(failures)
	if delay > maxRetryDelay {
		return maxRetryDelay
	}
	return delay
}

func fetchPlaylistSegments(streamURL string) ([]string, bool, int, error) {
	res, err := httpClient.Get(streamURL)
	if err != nil {
		return nil, false, 0, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		io.Copy(io.Discard, res.Body)
		return nil, false, res.StatusCode, fmt.Errorf("playlist returned %s", res.Status)
	}

	scanner := bufio.NewScanner(res.Body)
	segments := make([]string, 0)
	endList := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "#EXT-X-ENDLIST" {
			endList = true
			continue
		}
		if strings.HasSuffix(line, ".TS") {
			segments = append(segments, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, false, res.StatusCode, err
	}

	return segments, endList, res.StatusCode, nil
}

func downloadSegmentWithRetry(segURL string, out io.Writer, attempts int, baseDelay time.Duration) (int64, int, error) {
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	var lastStatus int
	for attempt := 0; attempt < attempts; attempt++ {
		res, err := httpClient.Get(segURL)
		if err == nil {
			status := res.StatusCode
			if status == http.StatusOK {
				data, readErr := io.ReadAll(res.Body)
				res.Body.Close()
				if readErr == nil {
					n, writeErr := out.Write(data)
					return int64(n), status, writeErr
				}
				err = readErr
			} else {
				io.Copy(io.Discard, res.Body)
				res.Body.Close()
				err = fmt.Errorf("segment returned %s", res.Status)
				if isPermanentSegmentStatus(status) {
					return 0, status, err
				}
			}
			lastStatus = status
		}

		lastErr = err
		if attempt < attempts-1 && baseDelay > 0 {
			time.Sleep(baseDelay * time.Duration(attempt+1))
		}
	}

	return 0, lastStatus, lastErr
}

func ConcurrentDownload(index int, user []string, bjid, broadNo, base, stream string, updates chan<- tools.ConcurrentRow) bool {
	return recordStream(
		bjid,
		broadNo,
		base,
		stream,
		func(bytes int64, elapsed time.Duration, file string) {
			user[2] = tools.FormatBytes(bytes)
			user[3] = tools.FormatTime(elapsed)
			user[4] = file
			updates <- tools.SnapshotConcurrentRow(index, user)
		},
		func(_ int, err error) {
			user[2] = "ERROR"
			user[3] = "RETRYING"
			user[4] = tools.FormatShortError(err)
			updates <- tools.SnapshotConcurrentRow(index, user)
		},
	)
}

func Download(bjid, broad_no, base, stream string) {
	ok := recordStream(
		bjid,
		broad_no,
		base,
		stream,
		func(bytes int64, elapsed time.Duration, file string) {
			fmt.Printf("\rDownloading to %s || %s @ %s      \x1b[?25l", file, tools.FormatTime(elapsed), tools.FormatBytes(bytes))
		},
		func(attempt int, err error) {
			fmt.Printf("\nStream error (%d/%d): %s\n", attempt, maxPlaylistFailures, tools.FormatShortError(err))
		},
	)
	if !ok {
		fmt.Println("\nStream has ended, resuming polling.")
		Start(bjid)
	}
}

func recordStream(bjid, broadNo, base, stream string, onProgress func(int64, time.Duration, string), onRetry func(int, error)) bool {
	path := fmt.Sprintf("downloads/soop/%s", bjid)
	file := fmt.Sprintf("%s-%s-%s-soop.ts", bjid, broadNo, time.Now().Format("200601021504"))
	if err := os.MkdirAll(path, os.ModePerm); err != nil {
		onRetry(1, err)
		return false
	}

	out, err := os.OpenFile(path+"/"+file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		onRetry(1, err)
		return false
	}
	defer out.Close()

	var bytes int64
	if info, statErr := out.Stat(); statErr == nil {
		bytes = info.Size()
	}

	var prevSegments []string
	startTime := time.Now()
	consecutiveFailures := 0

	for {
		currentSegments, endList, statusCode, err := fetchPlaylistSegments(stream)
		if err != nil {
			if isPermanentPlaylistStatus(statusCode) {
				return false
			}

			consecutiveFailures++
			onRetry(consecutiveFailures, err)
			if consecutiveFailures >= maxPlaylistFailures {
				return false
			}

			time.Sleep(backoffDelay(consecutiveFailures))
			continue
		}

		if len(currentSegments) == 0 {
			return false
		}

		segmentFailed := false

		for _, line := range currentSegments {
			if slices.Contains(prevSegments, line) {
				continue
			}

			n, segStatus, segErr := downloadSegmentWithRetry(base+line, out, maxSegmentRetries, segmentRetryDelay)
			if segErr != nil {
				if isPermanentSegmentStatus(segStatus) {
					return false
				}

				consecutiveFailures++
				onRetry(consecutiveFailures, segErr)
				if consecutiveFailures >= maxPlaylistFailures {
					return false
				}

				segmentFailed = true
				break
			}

			bytes += n
			onProgress(bytes, time.Since(startTime), file)
			prevSegments = append(prevSegments, line)
		}

		if segmentFailed {
			time.Sleep(backoffDelay(consecutiveFailures))
			continue
		}

		if endList {
			return false
		}

		consecutiveFailures = 0
		prevSegments = currentSegments
		time.Sleep(pollInterval)
	}
}

func DownloadPlaylist(manifest string) {
	outPath := "downloads/soop/vods/" + time.Now().Format("200601021504") + ".mp4"
	downloadVodPlaylist(manifest, "downloads/soop/vods", outPath)
}

func DownloadPlaylistVod(manifest, bjid string) {
	dir := "downloads/soop/" + bjid + "/vods"
	outPath := dir + "/" + time.Now().Format("20060102150405") + ".mp4"
	downloadVodPlaylist(manifest, dir, outPath)
}

func downloadVodPlaylist(manifest, outDir, outPath string) {
	m3uURL := strings.Replace(manifest, ".smil", ".mp4", -1)
	os.MkdirAll(outDir, os.ModePerm)
	res, err := tools.GetWithRetry(httpClient, m3uURL, maxSegmentRetries, segmentRetryDelay)
	if err != nil {
		log.Fatal(err)
	}

	base, _ := url.Parse(m3uURL)
	sc := bufio.NewScanner(res.Body)

	var initURL string
	var segments []string

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())

		if strings.HasPrefix(line, "#EXT-X-MAP:") {
			uri := extractQuotedValue(line)
			full, _ := base.Parse(uri)
			initURL = full.String()
			continue
		}

		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}

		full, _ := base.Parse(line)
		segments = append(segments, full.String())
	}
	if err := sc.Err(); err != nil {
		res.Body.Close()
		log.Fatal(err)
	}
	res.Body.Close()

	if initURL == "" {
		fmt.Println("playlist missing EXT-X-MAP (init.m4s)")
		return
	}

	out, err := os.Create(outPath)
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()

	fmt.Println("Downloading init.m4s")
	if _, _, err := downloadSegmentWithRetry(initURL, out, maxSegmentRetries, segmentRetryDelay); err != nil {
		log.Fatal(err)
	}

	for i, seg := range segments {
		if _, _, err := downloadSegmentWithRetry(seg, out, maxSegmentRetries, segmentRetryDelay); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("\rDownloading segment %d/%d", i+1, len(segments))
	}
}

// helper slop
func extractQuotedValue(s string) string {
	start := strings.Index(s, "\"")
	end := strings.LastIndex(s, "\"")
	if start == -1 || end == -1 || end <= start {
		return ""
	}
	return s[start+1 : end]
}
