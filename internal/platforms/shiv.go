/*
 * This file is part of YukkiMusic.
 *
 * YukkiMusic — A Telegram bot that streams music into group voice chats.
 * Copyright (C) 2025
 * GNU GPL v3+
 */

package platforms

import (
 "context"
 "crypto/tls"
 "errors"
 "fmt"
 "net/http"
 "os"
 "path/filepath"
 "time"

 "github.com/Laky-64/gologging"
 "github.com/amarnathcjd/gogram/telegram"
 "resty.dev/v3"

 state "main/internal/core/models"
)

const PlatformShrutiAPI state.PlatformName = "ShrutiAPI"

type ShrutiAPIPlatform struct {
 name   state.PlatformName
 apiURL string
 client *resty.Client
}

type shrutiDownloadResponse struct {
 Status        string `json:"status"`
 VideoID       string `json:"video_id"`
 DownloadToken string `json:"download_token"`
 Usage         string `json:"usage"`
}

func init() {
 Register(85, newShrutiAPIPlatform())
}

func newShrutiAPIPlatform() *ShrutiAPIPlatform {
 tr := &http.Transport{
  ForceAttemptHTTP2: false,
  TLSClientConfig: &tls.Config{
   MinVersion: tls.VersionTLS12,
  },
 }

 client := resty.New().
  SetTransport(tr).
  SetTimeout(10 * time.Second).
  SetHeader("User-Agent", "python-requests/2.31.0").
  SetHeader("Accept", "*/*").
  SetHeader("Connection", "close")

 return &ShrutiAPIPlatform{
  name:   PlatformShrutiAPI,
  apiURL: "https://shrutibots.site",
  client: client,
 }
}

func (s *ShrutiAPIPlatform) Name() state.PlatformName {
 return s.name
}

// ShrutiAPI is download-only
func (s *ShrutiAPIPlatform) IsValid(string) bool {
 return false
}

func (s *ShrutiAPIPlatform) GetTracks(string, bool) ([]*state.Track, error) {
 return nil, errors.New("shruti api is download-only")
}

func (s *ShrutiAPIPlatform) IsDownloadSupported(src state.PlatformName) bool {
 return src == PlatformYouTube
}

func (s *ShrutiAPIPlatform) Download(
 ctx context.Context,
 track *state.Track,
 _ *telegram.NewMessage,
) (string, error) {

 // Cache check
 if path, err := checkDownloadedFile(track.ID); err == nil {
  return path, nil
 }

 if err := ensureDownloadsDir(); err != nil {
  return "", err
 }

 mediaType := "audio"
 ext := ".mp3"
 if track.Video {
  mediaType = "video"
  ext = ".mp4"
 }

 filePath := filepath.Join("downloads", track.ID+ext)

 token, err := s.getDownloadToken(ctx, track.ID, mediaType)
 if err != nil {
  return "", err
 }

 if err := s.downloadStream(ctx, track.ID, mediaType, token, filePath); err != nil {
  _ = os.Remove(filePath)
  return "", err
 }

 return filePath, nil
}

// ---------------- INTERNALS ----------------

func (s *ShrutiAPIPlatform) getDownloadToken(
 ctx context.Context,
 videoID string,
 mediaType string,
) (string, error) {

 var result shrutiDownloadResponse

 fullYTURL := "https://www.youtube.com/watch?v=" + videoID

 resp, err := s.client.R().
  SetContext(ctx).
  SetQueryParams(map[string]string{
   "url":  fullYTURL,
   "type": mediaType,
  }).
  SetResult(&result).
  Get(s.apiURL + "/download")

 if err != nil {
  return "", err
 }

 if resp.StatusCode() != http.StatusOK {
  return "", fmt.Errorf("shruti api error: %d %s",
   resp.StatusCode(), resp.String())
 }

 if result.DownloadToken == "" {
  return "", errors.New("empty download token")
 }

 return result.DownloadToken, nil
}

func (s *ShrutiAPIPlatform) downloadStream(
 ctx context.Context,
 videoID string,
 mediaType string,
 token string,
 filePath string,
) error {

 timeout := 5 * time.Minute
 if mediaType == "video" {
  timeout = 10 * time.Minute
 }

 s.client.SetTimeout(timeout)

 streamURL := fmt.Sprintf(
  "%s/stream/%s?type=%s&token=%s",
  s.apiURL,
  videoID,
  mediaType,
  token,
 )

 resp, err := s.client.R().
  SetContext(ctx).
  SetOutputFileName(filePath).
  Get(streamURL)

 if err != nil {
  return err
 }

 if resp.StatusCode() != http.StatusOK {
  return fmt.Errorf("stream failed: %d", resp.StatusCode())
 }

 // basic sanity check
 if stat, err := os.Stat(filePath); err != nil || stat.Size() == 0 {
  return errors.New("downloaded file is empty")
 }

 gologging.InfoF("ShrutiAPI downloaded: %s", filePath)
 return nil
}
