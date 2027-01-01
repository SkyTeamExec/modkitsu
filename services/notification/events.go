package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogv1 "github.com/UnknowUser0/modkitsu/api/proto/catalog/v1"
	communityv1 "github.com/UnknowUser0/modkitsu/api/proto/community/v1"
	"github.com/UnknowUser0/modkitsu/platform/event"
)

// Kinds a person chooses about.
const (
	kindVersion  = "new_version"
	kindComment  = "comment"
	kindDecision = "decision"
	kindSecurity = "security"
	kindRevenue  = "revenue"
	kindServer   = "server"
	kindFriend   = "friend"
)

var kinds = []string{kindVersion, kindComment, kindDecision, kindSecurity, kindRevenue, kindServer, kindFriend}

const pageSize = 500

type versionData struct {
	ProjectID uuid.UUID  `json:"project_id"`
	VersionID *uuid.UUID `json:"version_id"`
	Restored  bool       `json:"restored"`
	Decision  string     `json:"decision"`
	// The approval of the project says it for all its versions.
	WithProject bool `json:"with_project"`
}

// notice is what people are told: kind decides whose preference counts, key
// makes it once.
type notice struct{ kind, key, message, link string }

func decode[T any](e event.Envelope) (d T, err error) {
	if err = json.Unmarshal(e.Data, &d); err != nil {
		err = fmt.Errorf("decode %s: %w", e.Type, err)
	}
	return d, err
}

// project asks catalog; nil means it is gone, and so is the news.
func (n *notifier) project(ctx context.Context, project uuid.UUID, version *uuid.UUID) (*catalogv1.ProjectAccess, error) {
	req := &catalogv1.GetProjectAccessRequest{ProjectId: project.String()}
	if version != nil {
		req.VersionId = version.String()
	}
	p, err := n.catalog.GetProjectAccess(ctx, req)
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	return p, err
}

// onPublished tells the followers. A restored version is not news.
func (n *notifier) onPublished(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[versionData](e)
	if err != nil || d.Restored || d.VersionID == nil {
		return err
	}
	p, err := n.project(ctx, d.ProjectID, d.VersionID)
	if err != nil || p == nil || (p.Visibility != "public" && p.Visibility != "unlisted") {
		// ponytail: the first version of a draft project tells nobody, but then
		// nobody can follow a draft.
		return err
	}
	news := notice{kindVersion, "version:" + d.VersionID.String(), p.Title + " " + p.VersionNumber + " is out",
		"/projects/" + p.Slug + "/download?version=" + d.VersionID.String()}
	return n.paged(ctx, tx, news, func(after string) ([]string, error) {
		r, err := n.community.ListFollowers(ctx, &communityv1.ListFollowersRequest{ProjectId: d.ProjectID.String(), After: after, Limit: pageSize})
		return r.GetUserIds(), err
	})
}

// onBlocked warns who downloaded a version that turned out to be malicious.
func (n *notifier) onBlocked(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[versionData](e)
	if err != nil || d.VersionID == nil {
		return err
	}
	p, err := n.project(ctx, d.ProjectID, d.VersionID)
	if err != nil || p == nil {
		return err
	}
	news := notice{kindSecurity, "blocked:" + d.VersionID.String(),
		"Malicious file found in " + p.Title + " " + p.VersionNumber + ". You downloaded it: delete the file and check your computer.",
		"/projects/" + p.Slug}
	return n.paged(ctx, tx, news, func(after string) ([]string, error) {
		r, err := n.catalog.ListDownloaders(ctx, &catalogv1.ListDownloadersRequest{VersionId: d.VersionID.String(), After: after, Limit: pageSize})
		return r.GetUserIds(), err
	})
}

var decisions = map[string]string{
	"approved": "was approved", "rejected": "was rejected", "returned": "needs changes before it can be published",
	"hidden": "was hidden by moderators", "restored": "is visible again",
}

// onFriend tells who was asked, once for each who asks, however often they take it back and ask again.
// Names stay with identity, so that deleting an account needs no search in the text here.
func (n *notifier) onFriend(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		FromID string `json:"from_id"`
		ToID   string `json:"to_id"`
	}](e)
	if err != nil {
		return err
	}
	// The link names who asks, so that the inbox can answer.
	return n.tell(ctx, tx, notice{kindFriend, "friend:" + d.FromID, "Somebody asks to be your friend", "/friends?from=" + d.FromID}, []string{d.ToID})
}

// onAnswered takes the notice of a request away, once it was accepted, declined or taken back.
func (n *notifier) onAnswered(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		FromID string `json:"from_id"`
		ToID   string `json:"to_id"`
	}](e)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM deliveries WHERE user_id = $1 AND dedup_key = $2", d.ToID, "friend:"+d.FromID); err != nil {
		return err
	}
	return announce(ctx, tx, topicsOf("user", []string{d.ToID})...)
}

// onInvited tells somebody that a friend wants to play. community sends it for friends only.
func (n *notifier) onInvited(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		ToID string `json:"to_id"`
		Kind string `json:"kind"`
		Code string `json:"code"`
	}](e)
	if err != nil {
		return err
	}
	news := notice{kindFriend, "event:" + e.ID.String(), "A friend invites you to their server", "/play/" + url.PathEscape(d.Code)}
	if d.Kind == "world" {
		news.message, news.link = "A friend invites you into their world", "/friends?world="+url.QueryEscape(d.Code)
	}
	return n.tell(ctx, tx, news, []string{d.ToID})
}

// onDecision tells the project's team what moderation decided.
func (n *notifier) onDecision(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[versionData](e)
	if err != nil || decisions[d.Decision] == "" || d.WithProject {
		return err // in_review is not a decision
	}
	version := d.VersionID
	if d.Decision == "hidden" || d.Decision == "restored" {
		version = nil // about the whole project
	}
	p, err := n.project(ctx, d.ProjectID, version)
	if err != nil || p == nil {
		return err
	}
	what, link := p.Title, "/dashboard/"+p.Slug
	if version != nil {
		what, link = p.Title+" "+p.VersionNumber, link+"/versions/"+version.String()
	}
	return n.tell(ctx, tx, notice{kindDecision, "event:" + e.ID.String(), what + " " + decisions[d.Decision], link}, p.MemberIds)
}

// onComment tells the project's team, except whoever wrote it. Names and text
// stay with community, so that deleting an account needs no search here.
func (n *notifier) onComment(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		CommentID uuid.UUID `json:"comment_id"`
		ProjectID uuid.UUID `json:"project_id"`
		AuthorID  uuid.UUID `json:"author_id"`
	}](e)
	if err != nil {
		return err
	}
	p, err := n.project(ctx, d.ProjectID, nil)
	if err != nil || p == nil {
		return err
	}
	team := make([]string, 0, len(p.MemberIds))
	for _, id := range p.MemberIds {
		if id != d.AuthorID.String() {
			team = append(team, id)
		}
	}
	return n.tell(ctx, tx, notice{kindComment, "comment:" + d.CommentID.String(), "New comment on " + p.Title,
		"/projects/" + p.Slug + "/comments"}, team)
}

func (n *notifier) onSettled(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		Period  string   `json:"period"`
		UserIDs []string `json:"user_ids"`
	}](e)
	if err != nil {
		return err
	}
	return n.tell(ctx, tx, notice{kindRevenue, "settled:" + d.Period, "Revenue for " + d.Period + " has been settled", "/revenue"}, d.UserIDs)
}

// onPayout tells somebody that their withdrawal was sent, or why it is back in their balance.
func (n *notifier) onPayout(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		PayoutID uuid.UUID `json:"payout_id"`
		UserID   string    `json:"user_id"`
		Decision string    `json:"decision"`
		Amount   int64     `json:"amount_micros"`
	}](e)
	if err != nil {
		return err
	}
	what := fmt.Sprintf("Your withdrawal of $%.2f was sent", float64(d.Amount)/1e6)
	if d.Decision != "paid" {
		what = fmt.Sprintf("Your withdrawal of $%.2f was not sent and is back in your balance", float64(d.Amount)/1e6)
	}
	return n.tell(ctx, tx, notice{kindRevenue, "payout:" + d.PayoutID.String(), what, "/revenue/transactions"}, []string{d.UserID})
}

// onAlert tells people about their Minecraft servers. The event names no server:
// the link opens it.
func (n *notifier) onAlert(ctx context.Context, tx pgx.Tx, e event.Envelope) error {
	d, err := decode[struct {
		Alert    string    `json:"alert"`
		ServerID uuid.UUID `json:"server_id"`
		Reason   string    `json:"reason"`
		UserIDs  []string  `json:"user_ids"`
	}](e)
	if err != nil {
		return err
	}
	what, link := "", "/servers/"+d.ServerID.String()
	switch d.Alert {
	case "crashed":
		what = "Your Minecraft server crashed and is not running"
		if d.Reason == "memory" {
			what = "Your Minecraft server ran out of memory and is not running"
		}
	case "installed":
		what = "Your Minecraft server is installed and ready to start"
	case "install_failed":
		what = "Your Minecraft server could not be installed"
	case "node_offline":
		what, link = "One of your nodes went offline", "/nodes"
	case "join_request":
		what, link = "Somebody asks to join your Minecraft server", link+"/members"
	case "join_accepted":
		what = "You were let in: you can now join the Minecraft server you asked for"
	case "plan_due":
		what, link = "Your server plan ends in a week. Pay the next period to keep it", "/settings/plan"
	case "plan_overdue":
		what, link = "Your server plan has ended. It goes on for three more days, so that you can still pay", "/settings/plan"
	case "plan_ended":
		what, link = "Your server plan has ended and you are on the free one. Nothing was deleted", "/settings/plan"
	default:
		return nil // of a newer fleet
	}
	return n.tell(ctx, tx, notice{kindServer, "event:" + e.ID.String(), what, link}, d.UserIDs)
}

// paged tells a long list of people, committing page by page: one transaction
// for all of them would outlast the handler and tell nobody. A retry goes on
// after the last page committed; tell makes a repeated page harmless.
func (n *notifier) paged(ctx context.Context, tx pgx.Tx, news notice, next func(after string) ([]string, error)) error {
	var after string
	if err := n.pool.QueryRow(ctx, "SELECT after FROM fanouts WHERE key = $1", news.key).Scan(&after); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	for {
		ids, err := next(after)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			_, err = tx.Exec(ctx, "DELETE FROM fanouts WHERE key = $1", news.key)
			return err
		}
		after = ids[len(ids)-1]
		if err := pgx.BeginFunc(ctx, n.pool, func(page pgx.Tx) error {
			if err := n.tell(ctx, page, news, ids); err != nil {
				return err
			}
			_, err := page.Exec(ctx, "INSERT INTO fanouts (key, after) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET after = $2", news.key, after)
			return err
		}); err != nil {
			return err
		}
	}
}

// tell queues news for people, on the channels each of them left on.
func (n *notifier) tell(ctx context.Context, tx pgx.Tx, news notice, users []string) error {
	// Holds off a deletion until this commits; see event.Erase.
	if _, err := event.Erased(ctx, tx); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO deliveries (user_id, channel, dedup_key, kind, message, link, status)
		SELECT u, c.channel, $3, $2, $4, $5, CASE c.channel WHEN 'inbox' THEN 'sent' ELSE 'pending' END
		FROM unnest($1::uuid[]) u CROSS JOIN (VALUES ('inbox'), ('email')) c(channel)
		LEFT JOIN preferences p ON p.user_id = u AND p.kind = $2
		WHERE (CASE c.channel WHEN 'inbox' THEN coalesce(p.inbox, true) ELSE $6 AND coalesce(p.email, $2 = 'security') END)
			AND NOT EXISTS (SELECT 1 FROM deleted_users d WHERE d.user_id = u)
		ON CONFLICT (user_id, channel, dedup_key) DO NOTHING`,
		users, news.kind, news.key, news.message, news.link, n.novu != nil)
	if err != nil {
		return err
	}
	return announce(ctx, tx, topicsOf("user", users)...)
}

func (n *notifier) eraseUser(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	for _, query := range []string{
		"DELETE FROM deliveries WHERE user_id = $1",
		"DELETE FROM preferences WHERE user_id = $1",
	} {
		if _, err := tx.Exec(ctx, query, user); err != nil {
			return err
		}
	}
	if n.novu == nil {
		return nil
	}
	_, err := tx.Exec(ctx, "INSERT INTO novu_erasures (user_id) VALUES ($1) ON CONFLICT DO NOTHING", user)
	return err
}
