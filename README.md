# qits-network-access-goservice

Unified Go implementation of **qits-network-access** (`qits-4248`): the WireGuard peer and node registry, private-edge gateway API, enrollment doors, and direct HTTPS ingress, shipped in a single container image alongside the static `qits-node-tunnel` node helper and `qits-access-companion` workstation companion.

## Binaries in one image

- `/work/qits-network-access-goservice` — HTTP (`:8080`) and direct TLS (`:443`) service (`cmd/qits-network-access-goservice`).
- `/work/node-tunnel/qits-node-tunnel` — static Linux node helper served by `GET /network-access/api/nodes/qits-node-tunnel` with SHA-256 `ETag` and `X-Qits-Version` (`cmd/qits-node-tunnel`).
- `/work/companion/qits-access-companion` — workstation userspace WireGuard + HTTP CONNECT proxy run by `qits network-access up` as uid `65532:65532` with `/state` (`cmd/qits-access-companion`).

## Building and testing

```bash
sqlc generate && sqlc vet
go vet ./...
go test -race -count=1 ./...
```

Contracts (`internal/contracts/`) verify:
- `docs/openapi.yml` against all registered operations (`TestOpenAPI`),
- all golden-master interactions (`TestGoldenMasters`),
- all deployed consumer pacts for `qits-network-access-service` (`TestConsumerPacts`),
- own consumer pacts for `qits-certificates-service`, `qits-events-service`, `qits-idp-service`, and `qits-system-goservice` (`TestOwnPacts`),
- outbound call coverage (`TestEveryCallHasAPact`), and
- `docs/database/networkaccess.md` + `docs/entities.json` (`TestEntityDiagram`, `TestEntityExposure`).

## The upload limit of a line

`PUT /network-access/api/private-edges/{application}/upload-limit` `{"mbit": 60, "seconds": 600}` limits what the nodes behind one
internet address send to the platform together (nodes-47): a big upload from one node at home else cuts off the others there.
`qits network-access upload-limit qits-gateway --mbit 60` sets it, `--mbit 0` ends it, and there is none at first.

- It is kept with the edge's row. The edge's own report does not change it, and deleting the row deletes it.
- The gateway gets it with its peers (`uploadLimit` in `GET …/peers`), within the open long-poll. It is part of the revision.
- With `seconds` it ends at `until`, by the clock of whoever reads it: the gateway needs no answer of this service for that.
- What it does to a connection, and how one sees it brake, is in the README of qits-gateway-service.

## Who enrolls devices for others

`POST /network-access/api/enrollments` registers a device for the owner that the caller names. Two service
clients may call it, each only with its own bearer (`dev-<application>`, no `act`):

| | qits-onboarding (`QITS_NETWORK_ACCESS_ONBOARDING_APPLICATION`) | qits-idp (`QITS_NETWORK_ACCESS_IDP_APPLICATION`, `qits-idp-goservice`), qits-5479 |
|---|---|---|
| The same owner and key again | 409 `taken` | 201 with the device that is there, whatever the name: the answer before may have been lost |
| The same owner and key, revoked | a new device | 409 `revoked`: a device that was removed does not come back by itself |
| Another conflict | 409 `taken` | 409 `name-taken`, `key-taken` or `full` |
| Hand it to another owner (`POST …/{peerId}/owner`) | yes, what it enrolled | no, and qits-onboarding cannot hand over what qits-idp enrolled |

qits-idp takes a device away as any `qits:system` client can: `GET /network-access/api/peers?owner=…&status=ACTIVE`,
then `POST /network-access/api/peers/{peerId}/revoke`.

## The entry of a device that moved to the nodes (qits-5348)

A phone moves to the network of the nodes with its id and key, and its entry here ends later. `PeerRevoked` says why an entry ended:

- `POST …/peers/{peerId}/revoke` is `REVOKED`: somebody removed the device. qits-idp signs it out and removes it at the nodes too.
- `POST …/peers/{peerId}/moved` is `MOVED`: the device is at the nodes and stays signed in. Only the clean-up after a move calls it, as a service: it takes `qits:system` and no other role, admins neither.
- `POST …/peers` refuses a token with the claim `peer_id` with 403 `other-device`: it is that of the qits app on one phone, and lives for minutes after the phone was removed.
- `revoke` on an entry that ended as `MOVED` makes it `REVOKED` and publishes `PeerRevoked` again, so a phone lost after its move is removed all the same.
