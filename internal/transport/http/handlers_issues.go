package http

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
	"go-bug-tracker/internal/events"
	"go-bug-tracker/internal/flags"
	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/participants"
	"go-bug-tracker/internal/sentry"
)

type issueView struct {
	ID                string `json:"id"`
	ShortID           int64  `json:"short_id"`
	Title             string `json:"title"`
	Type              string `json:"type"`
	Value             string `json:"value"`
	Culprit           string `json:"culprit"`
	Level             string `json:"level"`
	Priority          string `json:"priority"`
	Platform          string `json:"platform,omitempty"`
	Status            string `json:"status"`
	Substatus         string `json:"substatus,omitempty"`
	ArchiveUntilCount int64  `json:"archive_until_count,omitempty"`
	IsMuted           bool   `json:"is_muted"`
	AssigneeID        string `json:"assignee_id,omitempty"`
	TimesSeen         int64  `json:"times_seen"`
	UsersSeen         int64  `json:"users_seen"`
	FirstSeen         string `json:"first_seen"`
	LastSeen          string `json:"last_seen"`
	FirstRelease      string `json:"first_release,omitempty"`
	LastRelease       string `json:"last_release,omitempty"`
	ResolvedInRelease string `json:"resolved_in_release,omitempty"`
}

func toIssueView(i issues.Issue) issueView {
	return issueView{
		ID: i.ID, ShortID: i.ShortID, Title: i.Title(), Type: i.Type, Value: i.Value,
		Culprit: i.Culprit, Level: i.Level, Priority: i.Priority, Platform: i.Platform,
		Status: i.Status, Substatus: i.Substatus, ArchiveUntilCount: i.ArchiveUntilCount, IsMuted: i.IsMuted,
		AssigneeID: i.AssigneeID, TimesSeen: i.TimesSeen, UsersSeen: i.UsersSeen,
		FirstSeen: i.FirstSeen.UTC().Format(time.RFC3339), LastSeen: i.LastSeen.UTC().Format(time.RFC3339),
		FirstRelease: i.FirstRelease, LastRelease: i.LastRelease,
		ResolvedInRelease: i.ResolvedInRelease,
	}
}

func (s *Server) handleListIssues(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit"))
	// Absolute epoch-ms range (since/until) takes precedence; otherwise fall back
	// to the relative period_days window. until=0 means "open-ended / up to now".
	var sinceMS, untilMS int64
	if v, _ := strconv.ParseInt(c.Query("since"), 10, 64); v > 0 {
		sinceMS = v
	} else if days, _ := strconv.Atoi(c.Query("period_days")); days > 0 {
		sinceMS = time.Now().AddDate(0, 0, -days).UnixMilli()
	}
	if v, _ := strconv.ParseInt(c.Query("until"), 10, 64); v > 0 {
		untilMS = v
	}
	minUsers, _ := strconv.ParseInt(c.Query("min_users"), 10, 64)
	// `assigned:<user>` needs a user lookup, so resolve it here (transport owns
	// the auth seam) and strip it from the free-text query the repo parses.
	query, assignTokens := issues.SplitAssigned(c.Query("query"))
	af := s.resolveAssigned(c, assignTokens)
	list, next, err := s.issues.List(c.UserContext(), c.Params("id"), issues.ListFilter{
		Status:             c.Query("status"),
		Substatus:          c.Query("substatus"),
		Query:              query,
		AssignedTo:         af.AssignedTo,
		AssignedNot:        af.AssignedNot,
		Unassigned:         af.Unassigned,
		AssignedAny:        af.AssignedAny,
		Environment:        c.Query("environment"),
		Priority:           c.Query("priority"),
		MinUsers:           minUsers,
		RegressedInRelease: c.Query("regressed_in"),
		SinceMS:            sinceMS,
		UntilMS:            untilMS,
		Sort:               c.Query("sort"),
		Limit:              limit,
		Cursor:             c.Query("cursor"),
	})
	if err != nil {
		return err
	}
	views := make([]issueView, 0, len(list))
	for _, i := range list {
		views = append(views, toIssueView(i))
	}
	var nextCursor any
	if next != "" {
		nextCursor = next
	}
	return c.JSON(fiber.Map{
		"data": views,
		"meta": fiber.Map{"page": fiber.Map{"next": nextCursor}},
	})
}

func (s *Server) handleGetIssue(c *fiber.Ctx) error {
	i, err := s.issues.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, issues.ErrIssueNotFound) {
			return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
		}
		return err
	}
	return ok(c, toIssueView(*i))
}

type neighborsView struct {
	OlderID  string `json:"older_id,omitempty"`
	NewerID  string `json:"newer_id,omitempty"`
	OldestID string `json:"oldest_id,omitempty"`
	LatestID string `json:"latest_id,omitempty"`
	Index    int    `json:"index"`
	Total    int    `json:"total"`
}

type eventView struct {
	ID          string               `json:"id"`
	EventID     string               `json:"event_id"`
	IssueID     string               `json:"issue_id"`
	Timestamp   string               `json:"timestamp"`
	Level       string               `json:"level"`
	Platform    string               `json:"platform"`
	Environment string               `json:"environment,omitempty"`
	Release     string               `json:"release,omitempty"`
	Data        json.RawMessage      `json:"data"`
	Neighbors   *neighborsView       `json:"neighbors,omitempty"`
	Grouping    *issues.GroupingInfo `json:"grouping,omitempty"`
}

func toEventView(e *events.Event) eventView {
	data := json.RawMessage(e.Data)
	if len(data) == 0 {
		data = json.RawMessage("null")
	}
	return eventView{
		ID: e.ID, EventID: e.EventID, IssueID: e.IssueID,
		Timestamp: e.Timestamp.UTC().Format(time.RFC3339), Level: e.Level, Platform: e.Platform,
		Environment: e.Environment, Release: e.Release, Data: data,
	}
}

// withGrouping attaches the "why grouped" breakdown, recomputed from the stored
// payload under the project's server-side grouping config (so it matches how the
// digest actually grouped). Best-effort: a parse failure just omits it.
func (s *Server) withGrouping(c *fiber.Ctx, e *events.Event, v eventView) eventView {
	if se, err := sentry.ParseEvent([]byte(e.Data)); err == nil {
		g := issues.NewGrouper(s.db).Describe(c.UserContext(), e.ProjectID, se)
		v.Grouping = &g
	}
	return v
}

// withNeighbors attaches event-to-event navigation to a view (best-effort: a
// neighbor lookup failure just omits navigation rather than failing the read).
func (s *Server) withNeighbors(c *fiber.Ctx, issueID string, e *events.Event, v eventView) eventView {
	n, err := s.events.Neighbors(c.UserContext(), issueID, e)
	if err != nil {
		return v
	}
	v.Neighbors = &neighborsView{
		OlderID: n.OlderID, NewerID: n.NewerID, OldestID: n.OldestID,
		LatestID: n.LatestID, Index: n.Index, Total: n.Total,
	}
	return v
}

func issueUserID(c *fiber.Ctx) string {
	if u := currentUser(c); u != nil {
		return u.ID
	}
	return ""
}

// assignedFilter is the resolved assignee narrowing from `assigned:` tokens.
type assignedFilter struct {
	AssignedTo  string
	AssignedNot string
	Unassigned  bool
	AssignedAny bool
}

// resolveAssigned turns parsed `assigned:` tokens into id-based filters. "me" is
// the current user; "none"/"unassigned" means no assignee; anything else is
// matched against users by id, email, or display name (an unresolved name yields
// a non-matching id so the result is empty, which is the intuitive outcome).
func (s *Server) resolveAssigned(c *fiber.Ctx, toks []issues.AssignToken) assignedFilter {
	var af assignedFilter
	if len(toks) == 0 {
		return af
	}
	var users []auth.User
	usersLoaded := false
	resolve := func(v string) string {
		if !usersLoaded {
			users, _ = s.auth.ListUsers(c.UserContext())
			usersLoaded = true
		}
		for _, u := range users {
			if u.ID == v || strings.EqualFold(u.Email, v) || strings.EqualFold(u.DisplayName, v) {
				return u.ID
			}
		}
		return "\x00none\x00" // sentinel: matches no real id → empty result
	}
	for _, t := range toks {
		switch t.Value {
		case "none", "unassigned", "nobody":
			if t.Negate {
				af.AssignedAny = true
			} else {
				af.Unassigned = true
			}
		case "me":
			id := issueUserID(c)
			if t.Negate {
				af.AssignedNot = id
			} else {
				af.AssignedTo = id
			}
		default:
			id := resolve(t.Value)
			if t.Negate {
				af.AssignedNot = id
			} else {
				af.AssignedTo = id
			}
		}
	}
	return af
}

func (s *Server) handleResolveIssue(c *fiber.Ctx) error {
	var body struct {
		InNextRelease bool `json:"in_next_release"`
	}
	_ = c.BodyParser(&body)
	resolve := s.issues.Resolve
	if body.InNextRelease {
		resolve = s.issues.ResolveInNextRelease
	}
	i, err := resolve(c.UserContext(), c.Params("id"), issueUserID(c))
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleMuteIssue(c *fiber.Ctx) error {
	var body struct {
		Until *string `json:"until"`
	}
	_ = c.BodyParser(&body)
	var until *time.Time
	if body.Until != nil && *body.Until != "" {
		if t, err := time.Parse(time.RFC3339, *body.Until); err == nil {
			until = &t
		}
	}
	i, err := s.issues.Mute(c.UserContext(), c.Params("id"), issueUserID(c), until)
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleUnmuteIssue(c *fiber.Ctx) error {
	i, err := s.issues.Unmute(c.UserContext(), c.Params("id"), issueUserID(c))
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

// handleArchiveIssue archives an issue under a reopen condition. Body (all
// optional): {"until":"<RFC3339>"} | {"until_count":N} | {"forever":true};
// the default (empty body) archives until the issue escalates.
func (s *Server) handleArchiveIssue(c *fiber.Ctx) error {
	var body struct {
		Until      *string `json:"until"`
		UntilCount *int64  `json:"until_count"`
		Forever    bool    `json:"forever"`
	}
	_ = c.BodyParser(&body)
	var opts issues.ArchiveOpts
	switch {
	case body.Forever:
		opts.Forever = true
	case body.Until != nil && *body.Until != "":
		if t, err := time.Parse(time.RFC3339, *body.Until); err == nil {
			opts.Until = &t
		} else {
			return apiErr(fiber.StatusBadRequest, "bad_request", "invalid until timestamp")
		}
	case body.UntilCount != nil && *body.UntilCount > 0:
		opts.UntilCount = body.UntilCount
	}
	i, err := s.issues.Archive(c.UserContext(), c.Params("id"), issueUserID(c), opts)
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

// handleReviewIssue matures a new issue to ongoing (manual triage).
func (s *Server) handleReviewIssue(c *fiber.Ctx) error {
	i, err := s.issues.MarkReviewed(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleAssignIssue(c *fiber.Ctx) error {
	var body struct {
		UserID *string `json:"user_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	assignee := ""
	if body.UserID != nil {
		assignee = *body.UserID
	}
	if assignee != "" {
		if _, err := s.auth.GetUser(c.UserContext(), assignee); err != nil {
			return apiErr(fiber.StatusUnprocessableEntity, "invalid_assignee", "user not found")
		}
	}
	i, err := s.issues.Assign(c.UserContext(), c.Params("id"), assignee)
	if err != nil {
		return mapIssueError(err)
	}
	if assignee != "" {
		_ = s.participants.Subscribe(c.UserContext(), c.Params("id"), assignee, participants.ReasonAssigned)
	}
	return ok(c, toIssueView(*i))
}

func (s *Server) handleListEnvironments(c *fiber.Ctx) error {
	envs, err := s.issues.Environments(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	if envs == nil {
		envs = []string{}
	}
	return ok(c, envs)
}

// handleListTagValues returns a project's distinct values for a tag key
// (search-box value completion). Optional ?q= prefix-filters; ?limit= caps.
func (s *Server) handleListTagValues(c *fiber.Ctx) error {
	key, err := url.PathUnescape(c.Params("key"))
	if err != nil {
		key = c.Params("key")
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	vals, err := s.issues.TagValues(c.UserContext(), c.Params("id"), key, c.Query("q"), limit)
	if err != nil {
		return err
	}
	if vals == nil {
		vals = []string{}
	}
	return ok(c, vals)
}

// handleListTagKeys returns the distinct tag keys present for a project
// (search-box key completion). Optional ?q= prefix-filters; ?limit= caps.
func (s *Server) handleListTagKeys(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit"))
	keys, err := s.issues.TagKeys(c.UserContext(), c.Params("id"), c.Query("q"), limit)
	if err != nil {
		return err
	}
	if keys == nil {
		keys = []string{}
	}
	return ok(c, keys)
}

func (s *Server) handleSetPriority(c *fiber.Ctx) error {
	var body struct {
		Priority string `json:"priority"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	i, err := s.issues.SetPriority(c.UserContext(), c.Params("id"), body.Priority)
	if err != nil {
		return mapIssueError(err)
	}
	return ok(c, toIssueView(*i))
}

// handleBatchIssueStats returns sparkline buckets for the issues named in `ids`
// (comma-separated), keyed by issue id — one round trip for a whole list page.
func (s *Server) handleBatchIssueStats(c *fiber.Ctx) error {
	idsParam := strings.TrimSpace(c.Query("ids"))
	if idsParam == "" {
		return ok(c, fiber.Map{})
	}
	ids := strings.Split(idsParam, ",")
	if len(ids) > 100 {
		ids = ids[:100]
	}
	hours, _ := strconv.Atoi(c.Query("hours"))
	stats, err := s.issues.BatchStats(c.UserContext(), ids, hours)
	if err != nil {
		return err
	}
	out := make(map[string][]bucketView, len(stats))
	for id, buckets := range stats {
		views := make([]bucketView, 0, len(buckets))
		for _, b := range buckets {
			views = append(views, bucketView{TS: b.TS.UTC().Format(time.RFC3339), Count: b.Count})
		}
		out[id] = views
	}
	return ok(c, out)
}

type tagValueView struct {
	Value string  `json:"value"`
	Count int64   `json:"count"`
	Pct   float64 `json:"pct"`
}

type tagKeyView struct {
	Key    string         `json:"key"`
	Total  int64          `json:"total"`
	Unique int            `json:"unique"`
	Values []tagValueView `json:"values"`
}

// handleIssueTags returns the tag value distribution for an issue (percent
// breakdown per key, top values first).
func (s *Server) handleIssueTags(c *fiber.Ctx) error {
	top, _ := strconv.Atoi(c.Query("top"))
	keys, err := s.issues.TagDistribution(c.UserContext(), c.Params("id"), top)
	if err != nil {
		return err
	}
	out := make([]tagKeyView, 0, len(keys))
	for _, k := range keys {
		vals := make([]tagValueView, 0, len(k.Values))
		for _, v := range k.Values {
			vals = append(vals, tagValueView{Value: v.Value, Count: v.Count, Pct: v.Pct})
		}
		out = append(out, tagKeyView{Key: k.Key, Total: k.Total, Unique: k.Unique, Values: vals})
	}
	return ok(c, out)
}

type seriesPointView struct {
	StartMS int64 `json:"start_ms"`
	Events  int64 `json:"events"`
	Users   int64 `json:"users"`
}

// handleIssueSeries returns the per-issue events + distinct-users time series
// over a selectable window (defaults to the last 14 days; hourly buckets for
// short windows, daily for long ones).
func (s *Server) handleIssueSeries(c *fiber.Ctx) error {
	since, until, step, gran := resolveWindow(c)
	pts, err := s.issues.Series(c.UserContext(), c.Params("id"), since, until, step)
	if err != nil {
		return err
	}
	out := make([]seriesPointView, 0, len(pts))
	for _, p := range pts {
		out = append(out, seriesPointView{StartMS: p.StartMS, Events: p.Events, Users: p.Users})
	}
	return ok(c, fiber.Map{"granularity": gran, "points": out})
}

type turningPointView struct {
	Kind    string `json:"kind"`
	Release string `json:"release,omitempty"`
	At      string `json:"at"`
}

func (s *Server) handleIssueActivity(c *fiber.Ctx) error {
	tps, err := s.issues.Activity(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	views := make([]turningPointView, 0, len(tps))
	for _, tp := range tps {
		views = append(views, turningPointView{
			Kind: tp.Kind, Release: tp.Release, At: tp.At.UTC().Format(time.RFC3339),
		})
	}
	return ok(c, views)
}

type bucketView struct {
	TS    string `json:"ts"`
	Count int64  `json:"count"`
}

func (s *Server) handleIssueStats(c *fiber.Ctx) error {
	hours, _ := strconv.Atoi(c.Query("hours"))
	buckets, err := s.issues.Stats(c.UserContext(), c.Params("id"), hours)
	if err != nil {
		return err
	}
	views := make([]bucketView, 0, len(buckets))
	for _, b := range buckets {
		views = append(views, bucketView{TS: b.TS.UTC().Format(time.RFC3339), Count: b.Count})
	}
	return ok(c, views)
}

func mapIssueError(err error) error {
	switch {
	case errors.Is(err, issues.ErrIssueNotFound):
		return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
	case errors.Is(err, issues.ErrInvalidPriority):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_priority", "priority must be high, medium, or low")
	}
	return err
}

func (s *Server) handleLatestEvent(c *fiber.Ctx) error {
	issueID := c.Params("id")
	e, err := s.events.LatestForIssue(c.UserContext(), issueID)
	if err != nil {
		if errors.Is(err, events.ErrEventNotFound) {
			return apiErr(fiber.StatusNotFound, "event_not_found", "no events for this issue")
		}
		return err
	}
	return ok(c, s.withGrouping(c, e, s.withNeighbors(c, issueID, e, toEventView(e))))
}

type suspectCommitView struct {
	SHA          string   `json:"sha"`
	AuthorName   string   `json:"author_name"`
	AuthorEmail  string   `json:"author_email"`
	Message      string   `json:"message"`
	MatchedFiles []string `json:"matched_files"`
}

// handleSuspectCommits blames the likely-causing commit(s): for the issue's
// first-seen release, the commits whose changed files match the issue's in-app
// stack frames.
func (s *Server) handleSuspectCommits(c *fiber.Ctx) error {
	iss, err := s.issues.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, issues.ErrIssueNotFound) {
			return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
		}
		return err
	}
	empty := []suspectCommitView{}
	if iss.FirstRelease == "" {
		return ok(c, empty)
	}
	rel, err := s.releases.ByVersion(c.UserContext(), iss.ProjectID, iss.FirstRelease)
	if err != nil {
		return ok(c, empty) // unknown release → no suspects
	}
	// Collect the in-app frame files from the latest event.
	var frameFiles []string
	if e, err := s.events.LatestForIssue(c.UserContext(), iss.ID); err == nil {
		if se, perr := sentry.ParseEvent([]byte(e.Data)); perr == nil {
			frameFiles = inAppFrameFiles(se)
		}
	}
	suspects, err := s.releases.SuspectCommits(c.UserContext(), rel.ID, frameFiles)
	if err != nil {
		return err
	}
	views := make([]suspectCommitView, 0, len(suspects))
	for _, sc := range suspects {
		views = append(views, suspectCommitView{
			SHA: sc.SHA, AuthorName: sc.AuthorName, AuthorEmail: sc.AuthorEmail,
			Message: sc.Message, MatchedFiles: sc.MatchedFiles,
		})
	}
	return ok(c, views)
}

// inAppFrameFiles collects the filenames of in-app frames across an event's
// exceptions (used to match suspect commits).
func inAppFrameFiles(e *sentry.Event) []string {
	var files []string
	seen := map[string]bool{}
	if e.Exception == nil {
		return files
	}
	for _, ex := range e.Exception.Values {
		if ex.Stacktrace == nil {
			continue
		}
		for _, f := range ex.Stacktrace.Frames {
			if f.InApp != nil && !*f.InApp {
				continue
			}
			name := f.Filename
			if name == "" {
				name = f.AbsPath
			}
			if name != "" && !seen[name] {
				seen[name] = true
				files = append(files, name)
			}
		}
	}
	return files
}

type suspectFlagView struct {
	Flag      string `json:"flag"`
	OldResult string `json:"old_result"`
	NewResult string `json:"new_result"`
	ChangedAt string `json:"changed_at"`
}

// handleSuspectFlags surfaces feature-flag changes that happened just before the
// issue first appeared — a recent flag flip is a likely cause.
func (s *Server) handleSuspectFlags(c *fiber.Ctx) error {
	iss, err := s.issues.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, issues.ErrIssueNotFound) {
			return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
		}
		return err
	}
	changes, err := flags.NewStore(s.db).SuspectChanges(c.UserContext(), iss.ProjectID, iss.FirstSeen.UnixMilli())
	if err != nil {
		return err
	}
	views := make([]suspectFlagView, 0, len(changes))
	for _, ch := range changes {
		views = append(views, suspectFlagView{
			Flag: ch.Flag, OldResult: ch.OldResult, NewResult: ch.NewResult,
			ChangedAt: ch.ChangedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return ok(c, views)
}

// handleSimilarIssues returns issues that look related to this one (heuristic).
func (s *Server) handleSimilarIssues(c *fiber.Ctx) error {
	sims, err := s.issues.Similar(c.UserContext(), c.Params("id"), 5)
	if err != nil {
		if errors.Is(err, issues.ErrIssueNotFound) {
			return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
		}
		return err
	}
	views := make([]issueView, 0, len(sims))
	for _, i := range sims {
		views = append(views, toIssueView(i))
	}
	return ok(c, views)
}

// handleMergeIssues folds the given source issues into this issue (admin).
func (s *Server) handleMergeIssues(c *fiber.Ctx) error {
	var body struct {
		SourceIDs []string `json:"source_ids"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	merged, err := s.issues.Merge(c.UserContext(), c.Params("id"), body.SourceIDs)
	if err != nil {
		switch {
		case errors.Is(err, issues.ErrIssueNotFound):
			return apiErr(fiber.StatusNotFound, "issue_not_found", "issue not found")
		case errors.Is(err, issues.ErrMergeInvalid):
			return apiErr(fiber.StatusUnprocessableEntity, "merge_invalid", "issues must be distinct and in the same project")
		}
		return err
	}
	s.recordAudit(c, "issue.merge", "issue", c.Params("id"), "")
	return ok(c, toIssueView(*merged))
}

// handleIssueEvent returns a specific event of an issue (for event-to-event
// navigation) with its neighbor ids.
func (s *Server) handleIssueEvent(c *fiber.Ctx) error {
	issueID := c.Params("id")
	e, err := s.events.GetForIssue(c.UserContext(), issueID, c.Params("eventId"))
	if err != nil {
		if errors.Is(err, events.ErrEventNotFound) {
			return apiErr(fiber.StatusNotFound, "event_not_found", "event not found")
		}
		return err
	}
	return ok(c, s.withGrouping(c, e, s.withNeighbors(c, issueID, e, toEventView(e))))
}
