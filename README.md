# Forest Patrol Dispatch Service

A self-contained Go backend that models a protection-station dispatcher's
workflow for allocating patrol equipment and supplies to forest-station patrol
teams. It covers the full lifecycle: a team leader submits a requisition, the
warehouse verifies inventory and registers outbound, the dispatcher assigns a
supply vehicle for delivery, rangers return equipment for on-the-spot
acceptance, and damaged gear enters a repair flow.

## Domain rules implemented

- **Valuable equipment** (infrared cameras) may only be signed out by the team
  leader in person.
- **Satellite phones** are loaned for a maximum of 48 hours.
- **Supply vehicles** must return to the station before 16:00 each day; no
  vehicle may depart in snow or wind.
- **Repair work orders** must be generated within 24 hours of a damage report.
- **Returns** are accepted and accounted on the spot; damaged returns require
  photos and a written note.
- **Resource conflicts** (same infrared camera or supply vehicle) are resolved
  by urgency, then submission time; the loser enters a waiting queue.
- **Delivery failures** (vehicle breakdown or sudden weather change) roll back
  undelivered requisitions and trigger reassignment within 30 minutes, keeping
  warehouse accounts and reality consistent.

## Project layout

```
cmd/server/        HTTP service entrypoint (port 50375)
internal/domain/   equipment, requisition, vehicle and repair aggregates + state machine
internal/persistence/  in-memory, concurrency-safe unit-of-work store
internal/app/      application service: use cases, conflict resolution, failure recovery, background duties
internal/transport/    HTTP routing and JSON handlers
internal/scheduler/    background task loop (repair orders, reassignment, SLA audits)
```

## Running

```sh
go run ./cmd/server
# listens on :50375 (override with FOREST_PATROL_ADDR)
```

## Main HTTP API

| Method | Path                          | Purpose                                  |
|--------|-------------------------------|------------------------------------------|
| POST   | /requisitions                 | submit a patrol equipment requisition    |
| GET    | /requisitions                 | list all requisitions                    |
| GET    | /requisitions/{id}            | get one requisition                      |
| POST   | /requisitions/{id}/verify     | verify inventory and allocate equipment  |
| POST   | /requisitions/{id}/outbound   | register warehouse outbound (signatory)  |
| POST   | /requisitions/{id}/assign     | assign a supply vehicle                  |
| POST   | /requisitions/{id}/deliver    | send the vehicle en route                |
| POST   | /requisitions/{id}/delivered  | mark arrival at the target station       |
| POST   | /requisitions/{id}/return     | accept return (damaged needs photos/note)|
| POST   | /requisitions/{id}/cancel     | cancel a requisition                     |
| POST   | /requisitions/{id}/breakdown  | report a vehicle breakdown mid-delivery  |
| POST   | /weather                      | update ambient weather condition         |
| GET    | /equipment                    | list equipment inventory                 |
| GET    | /vehicles                     | list supply vehicles                     |
| GET    | /healthz                      | health check                             |

### Submit example

```sh
curl -s :50375/requisitions -d '{
  "team_id":"team-1","leader_id":"leader-1","target_station":"station-north",
  "equipment_type":"infrared_camera","quantity":1,"urgency":"emergency"
}'
```

### Register outbound (leader signature for valuable gear)

```sh
curl -s :50375/requisitions/req-1/outbound -d '{"signatory_id":"leader-1"}'
```

## Docker

The Dockerfile uses a pinned `golang:1.26` build image (no `latest`) with two
stages; the final distroless image contains only the binary and `EXPOSE 50375`.
It builds for both amd64 and arm64 via buildx.

```sh
docker build -t forest-patrol .
docker run --rm -p 50375:50375 forest-patrol
```

Multi-arch build:

```sh
docker buildx build --platform linux/amd64,linux/arm64 -t forest-patrol --load .
```

## Testing

```sh
go test -timeout=120s -count=1 ./...
```

Tests are self-contained (in-memory store, injectable clock) and cover normal
paths, error paths, state transitions, concurrency, and failure recovery.
