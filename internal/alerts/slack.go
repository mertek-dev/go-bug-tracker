package alerts

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SlackEnabled reports whether the server has Slack OAuth credentials.
func (s *Service) SlackEnabled() bool { return s.slackID != "" && s.slackSecret != "" }

func (s *Service) slackRedirectURI() string { return s.baseURL + "/api/slack/oauth/callback" }

// SlackAuthorizeURL builds the OAuth install URL. We request chat:write (post +
// update messages for interactive actions) and incoming-webhook (so the install
// picks a target channel and returns its id).
func (s *Service) SlackAuthorizeURL(state string) string {
	q := url.Values{}
	q.Set("client_id", s.slackID)
	q.Set("scope", "chat:write,incoming-webhook")
	q.Set("redirect_uri", s.slackRedirectURI())
	q.Set("state", state)
	return "https://slack.com/oauth/v2/authorize?" + q.Encode()
}

// SignState returns "<projectID>.<hmac>" so the OAuth callback can trust the
// project id it round-trips through Slack (CSRF/tamper guard).
func (s *Service) SignState(projectID string) string {
	return projectID + "." + s.stateMAC(projectID)
}

// VerifyState validates a signed state and returns the project id.
func (s *Service) VerifyState(state string) (string, bool) {
	i := strings.LastIndex(state, ".")
	if i <= 0 {
		return "", false
	}
	projectID, sig := state[:i], state[i+1:]
	if hmac.Equal([]byte(sig), []byte(s.stateMAC(projectID))) {
		return projectID, true
	}
	return "", false
}

func (s *Service) stateMAC(projectID string) string {
	mac := hmac.New(sha256.New, []byte(s.slackSign+s.slackSecret))
	mac.Write([]byte("slack-state:" + projectID))
	return hex.EncodeToString(mac.Sum(nil))
}

// slackOAuthResponse is the subset of oauth.v2.access we use.
type slackOAuthResponse struct {
	OK          bool   `json:"ok"`
	Error       string `json:"error"`
	AccessToken string `json:"access_token"`
	Team        struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"team"`
	IncomingWebhook struct {
		Channel   string `json:"channel"`
		ChannelID string `json:"channel_id"`
	} `json:"incoming_webhook"`
}

// ConnectSlack exchanges an OAuth code for a workspace token and creates a Slack
// channel for the project targeting the channel chosen during install.
func (s *Service) ConnectSlack(ctx context.Context, projectID, code string) (Channel, error) {
	if !s.SlackEnabled() {
		return Channel{}, errors.New("slack not configured")
	}
	form := url.Values{}
	form.Set("client_id", s.slackID)
	form.Set("client_secret", s.slackSecret)
	form.Set("code", code)
	form.Set("redirect_uri", s.slackRedirectURI())

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://slack.com/api/oauth.v2.access", strings.NewReader(form.Encode()))
	if err != nil {
		return Channel{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.http.Do(req)
	if err != nil {
		return Channel{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	var or slackOAuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&or); err != nil {
		return Channel{}, err
	}
	if !or.OK {
		return Channel{}, fmt.Errorf("slack oauth: %s", or.Error)
	}
	cfg := SlackConfig{
		AccessToken: or.AccessToken,
		TeamID:      or.Team.ID,
		TeamName:    or.Team.Name,
		ChannelID:   or.IncomingWebhook.ChannelID,
		ChannelName: or.IncomingWebhook.Channel,
	}
	raw, _ := json.Marshal(cfg)
	name := strings.TrimSpace(or.Team.Name + " " + or.IncomingWebhook.Channel)
	if name == "" {
		name = "Slack"
	}
	return s.CreateChannel(ctx, projectID, ChannelInput{
		Type: ChannelSlack, Name: name, Config: raw, Enabled: true,
	})
}

// VerifySlackRequest validates a Slack request signature (X-Slack-Signature with
// the v0 scheme) against the signing secret, rejecting stale timestamps.
func (s *Service) VerifySlackRequest(timestamp, signature string, body []byte) bool {
	if s.slackSign == "" || timestamp == "" || signature == "" {
		return false
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || absInt64(time.Now().Unix()-ts) > 300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(s.slackSign))
	mac.Write([]byte("v0:" + timestamp + ":"))
	mac.Write(body)
	expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// SlackRespond posts a replacement message to an interaction's response_url
// (used to update the original message after a button action).
func (s *Service) SlackRespond(ctx context.Context, responseURL, text string) error {
	body, _ := json.Marshal(map[string]any{"replace_original": true, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, responseURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return nil
}

// sendSlack posts a Block Kit message via chat.postMessage using the workspace
// bot token. Issue alerts carry interactive resolve/ignore buttons.
func (s *Service) sendSlack(ctx context.Context, ch Channel, ev Event) (string, error) {
	var cfg SlackConfig
	_ = unmarshalConfig(ch.Config, &cfg)
	if cfg.AccessToken == "" || cfg.ChannelID == "" {
		return cfg.ChannelName, errors.New("slack workspace not connected")
	}
	payload := map[string]any{
		"channel": cfg.ChannelID,
		"text":    subjectFor(ev, s.projectNameOr(ctx, ev.ProjectID), ""),
		"blocks":  s.buildSlackBlocks(ev),
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://slack.com/api/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return cfg.ChannelName, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+cfg.AccessToken)
	resp, err := s.http.Do(req)
	if err != nil {
		return cfg.ChannelName, err
	}
	defer func() { _ = resp.Body.Close() }()
	var r struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return cfg.ChannelName, err
	}
	if !r.OK {
		return cfg.ChannelName, fmt.Errorf("slack: %s", r.Error)
	}
	return cfg.ChannelName, nil
}

// buildSlackBlocks renders a Block Kit message. Issue triggers add an actions
// block (Resolve / Ignore / View); the button value carries projectID|issueID.
func (s *Service) buildSlackBlocks(ev Event) []map[string]any {
	header := subjectFor(ev, s.projectNameOr(context.Background(), ev.ProjectID), "")
	blocks := []map[string]any{
		{
			"type": "section",
			"text": map[string]any{"type": "mrkdwn", "text": "*" + header + "*"},
		},
	}
	if ctxLine := slackContext(ev); ctxLine != "" {
		blocks = append(blocks, map[string]any{
			"type":     "context",
			"elements": []map[string]any{{"type": "mrkdwn", "text": ctxLine}},
		})
	}
	isIssue := ev.Trigger == TriggerNewIssue || ev.Trigger == TriggerRegression || ev.Trigger == TriggerUnmute
	if isIssue && ev.IssueID != "" {
		value := ev.ProjectID + "|" + ev.IssueID
		actions := []map[string]any{
			{
				"type":      "button",
				"action_id": "resolve",
				"text":      map[string]any{"type": "plain_text", "text": "Resolve"},
				"style":     "primary",
				"value":     value,
			},
			{
				"type":      "button",
				"action_id": "ignore",
				"text":      map[string]any{"type": "plain_text", "text": "Ignore"},
				"value":     value,
			},
		}
		if url := s.issueURL(ev); url != "" {
			actions = append(actions, map[string]any{
				"type": "button",
				"text": map[string]any{"type": "plain_text", "text": "View"},
				"url":  url,
			})
		}
		blocks = append(blocks, map[string]any{"type": "actions", "elements": actions})
	}
	return blocks
}

func slackContext(ev Event) string {
	switch ev.Trigger {
	case TriggerMonitorFail:
		return ev.Detail
	case TriggerVolumeSpike:
		return ev.Detail
	default:
		parts := []string{}
		if ev.Culprit != "" {
			parts = append(parts, ev.Culprit)
		}
		if ev.Level != "" {
			parts = append(parts, "level: "+ev.Level)
		}
		return strings.Join(parts, " · ")
	}
}
