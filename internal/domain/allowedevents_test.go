package domain

import (
	"testing"

	"qits.wohlben.eu/qits-eventstream-golib/eventrule"
)

// Every event of this service, and who acts on it (qits-5566).
func TestWhatMayGoOnQitsEvents(t *testing.T) {
	eventrule.Check(t, eventKeep, map[string]eventrule.Event{
		EventPeerRegistered: {Kind: eventrule.Change, ActedOnBy: "nobody found"},
		EventPeerRevoked:    {Kind: eventrule.Outcome, ActedOnBy: "qits-idp, which ends the sessions of that phone, unless the reason is MOVED"},
	})
}
