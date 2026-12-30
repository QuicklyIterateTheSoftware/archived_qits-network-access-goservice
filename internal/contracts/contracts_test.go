package contracts_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pact-foundation/pact-go/v2/models"
	"github.com/pact-foundation/pact-go/v2/provider"

	certificatesgoldenmasters "qits.wohlben.eu/qits-certificates-golden-masters"
	eventsgoldenmasters "qits.wohlben.eu/qits-events-golden-masters"
	"qits.wohlben.eu/qits-eventstream-golib"
	idpgoldenmasters "qits.wohlben.eu/qits-idp-golden-masters"
	"qits.wohlben.eu/qits-integrations-golib/auth"
	"qits.wohlben.eu/qits-integrations-golib/contracts"
	"qits.wohlben.eu/qits-integrations-golib/tlscert"
	"qits.wohlben.eu/qits-network-access-goservice/internal/api"
	"qits.wohlben.eu/qits-network-access-goservice/internal/bus"
	"qits.wohlben.eu/qits-network-access-goservice/internal/certificate"
	"qits.wohlben.eu/qits-network-access-goservice/internal/testkit"
)

func TestMain(m *testing.M) {
	contracts.RoleFindingsFail = true
	testkit.Main(m)
}

func start(t *testing.T) (*testkit.Env, *states) {
	env := testkit.Start(t, testkit.Options{})
	return env, newStates(t, env)
}

func TestOpenAPI(t *testing.T) {
	env, _ := start(t)
	contracts.CheckOpenAPI(t, contracts.OpenAPIOptions{
		Register: func(m contracts.Mux) {
			env.Handler.RegisterDocumented(api.Mux(m))
			// The routes api.New adds beside the operations.
			for _, path := range []string{"health", "health/", "openapi"} {
				m.Handle("/network-access/q/"+path, env.Handler)
			}
		},
	})
}

func TestConsumerPacts(t *testing.T) {
	env, s := start(t)
	handlers := models.StateHandlers{}
	var currentCaller string
	for name, setup := range s.handlers() {
		setup := setup
		handlers[name] = func(setUp bool, _ models.ProviderState) (models.ProviderStateResponse, error) {
			if !setUp {
				return nil, nil
			}
			res := setup()
			currentCaller = res.defaultCaller
			return models.ProviderStateResponse(res.params), nil
		}
	}
	contracts.Verify(t, contracts.Options{
		Golden: golden(t, env, s),
		Request: provider.VerifyRequest{
			ProviderBaseURL: env.URL,
			StateHandlers:   handlers,
			RequestFilter: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					caller := currentCaller
					p := r.URL.Path
					switch {
					case strings.HasPrefix(p, "/network-access/api/private-edges/") && !strings.HasSuffix(p, "/upload-limit") && (r.Method == http.MethodPut || strings.HasSuffix(p, "/peers")):
						caller = "qits-gateway"
					case strings.HasSuffix(p, "/moved"): // only a service may
						caller = "qits-idp-goservice"
					case strings.HasPrefix(p, "/network-access/api/enrollments"):
						if caller == "" {
							caller = "qits-idp-goservice"
						}
					}
					r.Header.Set("Authorization", s.bearerForApp(caller))
					next.ServeHTTP(w, r)
				})
			},
		},
	})
}

func ownPacts(t *testing.T) []contracts.ConsumerPact {
	return contracts.Merge(t,
		contracts.IdpPact(t, idpgoldenmasters.FS, contracts.IdpCalls{
			Discover:        auth.PactDiscover,
			JWKS:            auth.PactJWKS,
			Mint:            auth.PactMint,
			Grant:           auth.PactGrant,
			IntrospectToken: auth.PactIntrospectToken,
		}),
		contracts.EventsPact(t, eventsgoldenmasters.FS, contracts.EventsCalls{
			Publish:  eventstream.PactPublish,
			Body:     eventstream.PactEventBody,
			Newest:   eventstream.PactNewest,
			After:    eventstream.PactAfter,
			PageSize: eventstream.PactPageSize,
			Listeners: []contracts.CatchUpListener{
				{
					ConsumerID:      bus.TargetDeletedConsumerID,
					Names:           []string{bus.EventTargetDeleted},
					ReplayFromEpoch: true,
				},
				{
					ConsumerID:      bus.UserDeletedConsumerID,
					Names:           []string{bus.EventUserDeleted},
					ReplayFromEpoch: true,
				},
				{
					ConsumerID: certificate.ListenerID,
					Names:      certificate.Events,
				},
			},
		}),
		contracts.CertificatesPact(t, certificatesgoldenmasters.FS, contracts.CertificatesCalls{
			Fetch: tlscert.PactFetch,
		}),
		targetDeletedPact(t),
		userDeletedPact(t),
		certificateEventsPact(t),
	)
}

func TestOwnPacts(t *testing.T) {
	for _, p := range ownPacts(t) {
		p.Run(t)
	}
}

func TestEveryCallHasAPact(t *testing.T) {
	contracts.Guard(t, contracts.GuardOptions{
		Pacts: ownPacts(t),
		Excluded: map[string]string{
			"cmd/qits-node-tunnel.joiner.post": "Remote node CLI helper calling this service's own POST /network-access/api/nodes/{targetId}/join, not a server outbound call",
		},
	})
}
