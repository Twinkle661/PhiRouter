// Package elevenlabs synthesizes speech through the native ElevenLabs
// text-to-speech API. It has no free-text style field: delivery is directed by
// audio tags inside the text, so callers must not pass a style.
package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Options is the provider's configuration contract, decoded strictly from
// mcp.tools.send_voice.provider.options.
type Options struct {
	// BaseURL is the API root; "/v1/text-to-speech/{voice_id}" is appended.
	BaseURL string `yaml:"base_url"`
	APIKey  string `yaml:"api_key"`
	VoiceID string `yaml:"voice_id"`
	Model   string `yaml:"model"`
	// OutputFormat is ElevenLabs' codec_samplerate_bitrate name. Only mp3
	// variants are accepted, which Telegram plays as voice messages.
	OutputFormat string `yaml:"output_format"`
	// VoiceSettings is passed through unchanged; supported keys vary by model.
	VoiceSettings map[string]any `yaml:"voice_settings"`
	Timeout       time.Duration  `yaml:"timeout"`
}

func DefaultOptions() *Options {
	return &Options{
		BaseURL:      "https://api.elevenlabs.io",
		Model:        "eleven_v4",
		OutputFormat: "mp3_44100_128",
		Timeout:      60 * time.Second,
	}
}

func (o *Options) Validate() error {
	u, err := url.Parse(o.BaseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("base_url must be an http(s) URL")
	}
	if strings.TrimSpace(o.APIKey) == "" {
		return errors.New("api_key is required")
	}
	if strings.TrimSpace(o.VoiceID) == "" || strings.TrimSpace(o.Model) == "" {
		return errors.New("voice_id and model are required")
	}
	if !strings.HasPrefix(o.OutputFormat, "mp3_") {
		return errors.New("output_format must be an mp3 format such as mp3_44100_128")
	}
	if o.Timeout <= 0 {
		return errors.New("timeout must be positive")
	}
	return nil
}

// maxAudio bounds a response; Telegram's bot upload limit is 50 MB.
const maxAudio = 50 << 20

type Provider struct {
	opt    Options
	client *http.Client
}

func New(o Options) *Provider {
	return &Provider{opt: o, client: &http.Client{Timeout: o.Timeout}}
}

// Synthesize returns the audio stream and its file extension. A nonempty style
// is an error rather than being dropped silently.
func (p *Provider) Synthesize(ctx context.Context, text, style string) (io.ReadCloser, string, error) {
	if style != "" {
		return nil, "", errors.New("ElevenLabs has no style field; use audio tags in the text")
	}
	body := map[string]any{"text": text, "model_id": p.opt.Model}
	if len(p.opt.VoiceSettings) > 0 {
		body["voice_settings"] = p.opt.VoiceSettings
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, "", err
	}
	endpoint := strings.TrimRight(p.opt.BaseURL, "/") + "/v1/text-to-speech/" + url.PathEscape(p.opt.VoiceID) +
		"?" + url.Values{"output_format": {p.opt.OutputFormat}}.Encode()
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("xi-api-key", p.opt.APIKey)
	res, err := p.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("speech request failed: %w", err)
	}
	if res.StatusCode/100 != 2 || strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		defer res.Body.Close()
		return nil, "", fmt.Errorf("ElevenLabs returned %d: %s", res.StatusCode, errorMessage(res.Body))
	}
	return limited{io.LimitReader(res.Body, maxAudio), res.Body}, ".mp3", nil
}

// errorMessage reads {"detail":{"code","status","message"}}; validation
// errors may carry another detail shape, which is returned as is.
func errorMessage(r io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(r, 4096))
	var e struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(raw, &e) == nil && len(e.Detail) > 0 {
		var d struct{ Code, Status, Message string }
		if json.Unmarshal(e.Detail, &d) == nil && d.Message != "" {
			if d.Code == "" {
				d.Code = d.Status
			}
			if d.Code != "" {
				return d.Message + " (" + d.Code + ")"
			}
			return d.Message
		}
		return string(e.Detail)
	}
	if msg := strings.TrimSpace(string(raw)); msg != "" {
		return msg
	}
	return "empty response"
}

type limited struct {
	io.Reader
	io.Closer
}
