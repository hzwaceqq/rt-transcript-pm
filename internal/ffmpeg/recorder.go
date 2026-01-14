package ffmpeg

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type MediaManager struct {
	tempDir string
}

func NewMediaManager() *MediaManager {
	base, _ := os.Getwd()
	dir := filepath.Join(base, "temp_streams", fmt.Sprintf("sess_%d", time.Now().Unix()))

	if err := os.MkdirAll(dir, 0755); err != nil {
		slog.Error("Failed to create temp dir", "err", err)
	}

	return &MediaManager{tempDir: dir}
}

func (m *MediaManager) GetDirectURL(ctx context.Context, publicURL string) (string, error) {
	formatSelector := "best[height<=480][acodec!=none]/best[acodec!=none]/best"

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-g",
		"-f", formatSelector,
		"--force-ipv4",
		publicURL,
	)

	var outBuf bytes.Buffer
	var errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("yt-dlp failed: %s | stderr: %s", err, errBuf.String())
	}

	output := strings.TrimSpace(outBuf.String())
	lines := strings.Split(output, "\n")
	if len(lines) == 0 || lines[0] == "" {
		return "", fmt.Errorf("yt-dlp returned empty url")
	}

	finalURL := lines[0]
	if len(lines) > 1 {
		slog.Warn("yt-dlp returned multiple URLs (video+audio separated?), picking first", "url", finalURL)
	}

	return finalURL, nil
}

func (m *MediaManager) StartAudioPipe(ctx context.Context, streamURL string) (io.ReadCloser, error) {
	args := []string{
		"-loglevel", "error",
		"-reconnect", "1",
		"-reconnect_streamed", "1",
		"-reconnect_on_network_error", "1",
		"-reconnect_delay_max", "5",
		"-user_agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"-i", streamURL,
		"-vn",
		"-f", "mp3",
		"-ac", "1",
		"-ar", "16000",
		"-",
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stderr = os.Stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("pipe error: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ffmpeg start error: %w", err)
	}

	return stdout, nil
}

func (m *MediaManager) StartRecorder(ctx context.Context, streamURL string) {
	args := []string{
		"-loglevel", "error",
		"-reconnect", "1",
		"-reconnect_streamed", "1",
		"-reconnect_on_network_error", "1",
		"-user_agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		"-i", streamURL,
		"-c", "copy",
		"-f", "segment",
		"-segment_time", "2",
		"-segment_wrap", "30",
		"-reset_timestamps", "1",
		filepath.Join(m.tempDir, "chunk_%03d.mp4"),
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stderr = os.Stderr

	go func() {
		if err := cmd.Run(); err != nil {
			if ctx.Err() == nil {
				slog.Error("Recorder crashed", "err", err)
			}
		}
	}()
}

func (m *MediaManager) CreateClip(outFile string) error {
	matches, _ := filepath.Glob(filepath.Join(m.tempDir, "chunk_*.mp4"))

	sort.Slice(matches, func(i, j int) bool {
		fi, _ := os.Stat(matches[i])
		fj, _ := os.Stat(matches[j])
		return fi.ModTime().Before(fj.ModTime())
	})

	if len(matches) > 8 {
		matches = matches[len(matches)-8:]
	}

	if len(matches) == 0 {
		return fmt.Errorf("no chunks found")
	}

	listPath := filepath.Join(m.tempDir, "list.txt")
	var sb strings.Builder
	for _, f := range matches {
		sb.WriteString(fmt.Sprintf("file '%s'\n", f))
	}

	if err := os.WriteFile(listPath, []byte(sb.String()), 0644); err != nil {
		return err
	}

	cmd := exec.Command("ffmpeg",
		"-f", "concat",
		"-safe", "0",
		"-i", listPath,
		"-c", "copy",
		"-y", outFile,
	)

	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("concat failed: %v | %s", err, errBuf.String())
	}

	return nil
}

func (m *MediaManager) Cleanup() {
	os.RemoveAll(m.tempDir)
}
