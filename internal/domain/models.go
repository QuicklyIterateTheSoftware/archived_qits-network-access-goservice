package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qits.wohlben.eu/qits-network-access-goservice/internal/store"
)

type PeerKind string

const (
	PeerKindDevice PeerKind = "DEVICE"
	PeerKindNode   PeerKind = "NODE"
)

type PeerManagement string

const (
	ManagementPlatform PeerManagement = "PLATFORM"
	// ManagementClient: a qits client keeps the config current itself: the CLI's companion of
	// `qits network-access up`, or the qits Android app. Formerly "CLI", still accepted on input.
	ManagementClient PeerManagement = "CLIENT"
	ManagementManual PeerManagement = "MANUAL"
)

type PeerStatus string

const (
	StatusActive  PeerStatus = "ACTIVE"
	StatusRevoked PeerStatus = "REVOKED"
)

type RevokeReason string

const (
	ReasonRevoked     RevokeReason = "REVOKED"
	ReasonUserDeleted RevokeReason = "USER_DELETED"
	ReasonNodeDeleted RevokeReason = "NODE_DELETED"
	ReasonReplaced    RevokeReason = "REPLACED"
	// ReasonMoved: nobody removed the device, it is at the nodes now (qits-5348). qits-idp keeps it signed in for
	// this reason alone, so nothing but Moved may give it.
	ReasonMoved RevokeReason = "MOVED"
)

// Peer is one WireGuard peer row (na_peer).
type Peer struct {
	ID                string
	Kind              PeerKind
	Management        PeerManagement
	Name              string
	PublicKey         string
	TunnelIP          string
	OwnerUserID       *string
	TargetID          *string
	Status            PeerStatus
	CreatedAt         time.Time
	CreatedBy         string
	RevokedAt         *time.Time
	RevokedBy         *string
	RevokeReason      *RevokeReason
	ConfigRoutedCIDRs *string
	Enrolled          bool
}

// Node is one joined qits-system target row (na_node).
type Node struct {
	TargetID     string
	Name         string
	CreatedAt    time.Time
	LastJoinedAt *time.Time
	DeletedAt    *time.Time
}

// PrivateEdge is one reported private edge row (na_private_edge).
type PrivateEdge struct {
	Application   string
	PublicKey     string
	PublicAddress string
	ListenPort    int32
	TunnelAddress string
	TunnelCIDR    string
	DNSAddress    string
	MTU           int32
	Domain        string
	AnnouncedAt   time.Time
	EventID       *string
	RoutedCIDRs   *string
	UploadMbit    *int32
	UploadUntil   *time.Time
}

// UploadLimit is what the nodes behind one internet address may send together, until Until when that is set.
type UploadLimit struct {
	Mbit  int32
	Until *time.Time
}

// UploadLimit is the one in force at now; nil is none.
func (e PrivateEdge) UploadLimit(now time.Time) *UploadLimit {
	if e.UploadMbit == nil || e.UploadUntil != nil && !now.Before(*e.UploadUntil) {
		return nil
	}
	return &UploadLimit{Mbit: *e.UploadMbit, Until: e.UploadUntil}
}

// ActiveSet is the ACTIVE peer list sorted by id and its content revision hash.
type ActiveSet struct {
	Revision string
	Peers    []Peer
}

// UserNames resolves a subject to its readable display name for PeerRegistered.
type UserNames interface {
	Of(subject string) *string
}

func pgUUID(s string) (pgtype.UUID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("invalid uuid %q: %w", s, err)
	}
	return pgtype.UUID{Bytes: u, Valid: true}, nil
}

func pgUUIDPtr(s *string) (pgtype.UUID, error) {
	if s == nil {
		return pgtype.UUID{}, nil
	}
	return pgUUID(*s)
}

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return uuid.UUID(u.Bytes).String()
}

func uuidStringPtr(u pgtype.UUID) *string {
	if !u.Valid {
		return nil
	}
	s := uuid.UUID(u.Bytes).String()
	return &s
}

func pgTime(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC().Truncate(time.Microsecond), Valid: true}
}

func pgTimePtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgTime(*t)
}

func timePtr(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time.UTC().Truncate(time.Microsecond)
	return &t
}

func revokeReasonPtr(s *string) *RevokeReason {
	if s == nil {
		return nil
	}
	r := RevokeReason(*s)
	return &r
}

func nodeFromStore(n store.NaNode) Node {
	return Node{
		TargetID:     uuidString(n.TargetID),
		Name:         n.Name,
		CreatedAt:    n.CreatedAt.Time.UTC().Truncate(time.Microsecond),
		LastJoinedAt: timePtr(n.LastJoinedAt),
		DeletedAt:    timePtr(n.DeletedAt),
	}
}

func edgeFromStore(e store.NaPrivateEdge) PrivateEdge {
	return PrivateEdge{
		Application:   e.Application,
		PublicKey:     e.PublicKey,
		PublicAddress: e.PublicAddress,
		ListenPort:    e.ListenPort,
		TunnelAddress: e.TunnelAddress,
		TunnelCIDR:    e.TunnelCidr,
		DNSAddress:    e.DnsAddress,
		MTU:           e.Mtu,
		Domain:        e.Domain,
		AnnouncedAt:   e.AnnouncedAt.Time.UTC().Truncate(time.Microsecond),
		EventID:       uuidStringPtr(e.EventID),
		RoutedCIDRs:   e.RoutedCidrs,
		UploadMbit:    e.UploadMbit,
		UploadUntil:   timePtr(e.UploadUntil),
	}
}

func peerFromGetRow(r store.GetPeerRow) Peer {
	return Peer{
		ID:                uuidString(r.ID),
		Kind:              PeerKind(r.Kind),
		Management:        PeerManagement(r.Management),
		Name:              r.Name,
		PublicKey:         r.PublicKey,
		TunnelIP:          r.TunnelIp,
		OwnerUserID:       r.OwnerUserID,
		TargetID:          uuidStringPtr(r.TargetID),
		Status:            PeerStatus(r.Status),
		CreatedAt:         r.CreatedAt.Time.UTC().Truncate(time.Microsecond),
		CreatedBy:         r.CreatedBy,
		RevokedAt:         timePtr(r.RevokedAt),
		RevokedBy:         r.RevokedBy,
		RevokeReason:      revokeReasonPtr(r.RevokeReason),
		ConfigRoutedCIDRs: r.ConfigRoutedCidrs,
		Enrolled:          r.Enrolled,
	}
}

func peerFromListRow(r store.ListPeersRow) Peer {
	return peerFromGetRow(store.GetPeerRow(r))
}

func peerFromActiveIDRow(r store.ListActivePeersByIDRow) Peer {
	return peerFromGetRow(store.GetPeerRow(r))
}

func peerFromActiveNodeRow(r store.GetActiveNodePeerRow) Peer {
	return peerFromGetRow(store.GetPeerRow(r))
}

func peerFromOwnerDeviceRow(r store.ListActiveDevicePeersOfOwnerRow) Peer {
	return peerFromGetRow(store.GetPeerRow(r))
}

func peerFromOwnerKeyRow(r store.ListDevicePeersOfOwnerAndKeyRow) Peer {
	return peerFromGetRow(store.GetPeerRow(r))
}
