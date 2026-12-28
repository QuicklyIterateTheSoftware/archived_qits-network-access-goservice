package domain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"qits.wohlben.eu/qits-integrations-golib/db"
	"qits.wohlben.eu/qits-network-access-goservice/internal/store"
)

// EdgeReport is one PUT /private-edges/{application} payload.
type EdgeReport struct {
	Application   string
	PublicKey     string
	PublicAddress string
	ListenPort    *int32
	TunnelAddress string
	TunnelCIDR    string
	DNSAddress    string
	MTU           *int32
	Domain        string
	RoutedCIDRs   []string
	ReportedAt    *time.Time
}

// PrivateEdges validates, stores, and deletes reported private edge rows.
type PrivateEdges struct {
	Pool *db.Pool
	Log  *slog.Logger
	Now  func() time.Time
}

func (e *PrivateEdges) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC().Truncate(time.Microsecond)
	}
	return time.Now().UTC().Truncate(time.Microsecond)
}

func (e *PrivateEdges) log() *slog.Logger {
	if e.Log != nil {
		return e.Log
	}
	return slog.Default()
}

// Report validates and upserts an edge report at this server's clock.
func (e *PrivateEdges) Report(ctx context.Context, r EdgeReport) error {
	problems := EdgeFieldsProblems(
		r.PublicKey,
		r.PublicAddress,
		r.ListenPort,
		r.TunnelAddress,
		r.TunnelCIDR,
		r.DNSAddress,
		r.MTU,
		r.Domain,
	)
	if !IsName(r.Application) {
		problems = append(problems, "the application is not a DNS label")
	}
	if len(problems) > 0 {
		return BadRequest("the report is unusable: " + strings.Join(problems, "; "))
	}
	routed, err := ValidateRoutedCidrs(r.RoutedCIDRs, r.TunnelCIDR)
	if err != nil {
		return err
	}
	q := store.New(e.Pool)
	err = q.UpsertPrivateEdge(ctx, store.UpsertPrivateEdgeParams{
		Application:   r.Application,
		PublicKey:     r.PublicKey,
		PublicAddress: r.PublicAddress,
		ListenPort:    *r.ListenPort,
		TunnelAddress: r.TunnelAddress,
		TunnelCidr:    r.TunnelCIDR,
		DnsAddress:    r.DNSAddress,
		Mtu:           *r.MTU,
		Domain:        r.Domain,
		AnnouncedAt:   pgTime(e.now()),
		RoutedCidrs:   RoutedCidrsColumn(routed),
	})
	if err != nil {
		return err
	}
	routedDesc := "nothing beyond its address"
	if len(routed) > 0 {
		routedDesc = strings.Join(routed, ", ")
	}
	e.log().Info("the private edge reported itself",
		"application", r.Application,
		"publicAddress", r.PublicAddress,
		"listenPort", *r.ListenPort,
		"reportedAt", r.ReportedAt,
		"routed", routedDesc,
	)
	return nil
}

// The bounds of an upload limit. A lower one would keep a full table of connections waiting for minutes.
const (
	MinUploadMbit    = 10
	MaxUploadMbit    = 10000
	MaxUploadSeconds = 86400
)

// LimitUploads sets what the nodes behind one internet address may send together over application's edge: mbit, 0 for no limit, for
// seconds or, when that is nil, until the next change. The edge reads it with its peers.
func (e *PrivateEdges) LimitUploads(ctx context.Context, application string, mbit, seconds *int32) (*PrivateEdge, error) {
	switch {
	case !IsName(application):
		return nil, BadRequest("the application is not a DNS label")
	case mbit == nil || *mbit != 0 && (*mbit < MinUploadMbit || *mbit > MaxUploadMbit):
		return nil, BadRequest(fmt.Sprintf("mbit is %d to %d, or 0 for no limit", MinUploadMbit, MaxUploadMbit))
	case seconds != nil && (*seconds < 1 || *seconds > MaxUploadSeconds):
		return nil, BadRequest(fmt.Sprintf("seconds is 1 to %d; without it the limit stays", MaxUploadSeconds))
	}
	p := store.SetUploadLimitParams{Application: application}
	if *mbit != 0 {
		p.UploadMbit = mbit
		if seconds != nil {
			p.UploadUntil = pgTime(e.now().Add(time.Duration(*seconds) * time.Second))
		}
	}
	q := store.New(e.Pool)
	if n, err := q.SetUploadLimit(ctx, p); err != nil || n == 0 {
		return nil, err
	}
	return e.of(ctx, application)
}

// UploadLimit is the limit in force on application's edge; nil is none.
func (e *PrivateEdges) UploadLimit(ctx context.Context, application string) (*UploadLimit, error) {
	edge, err := e.of(ctx, application)
	if err != nil || edge == nil {
		return nil, err
	}
	return edge.UploadLimit(e.now()), nil
}

func (e *PrivateEdges) of(ctx context.Context, application string) (*PrivateEdge, error) {
	row, err := store.New(e.Pool).GetPrivateEdge(ctx, application)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	edge := edgeFromStore(row)
	return &edge, nil
}

// Remove deletes application's row; returns false when no row existed.
func (e *PrivateEdges) Remove(ctx context.Context, application string) (bool, error) {
	if !IsName(application) {
		return false, BadRequest("the application is not a DNS label")
	}
	q := store.New(e.Pool)
	n, err := q.DeletePrivateEdge(ctx, application)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
