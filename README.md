# A reversible checkout hostname cutover

The command in `cutover_service.go` changes `checkout.shop.example.com` to a new address with a 60-second TTL, then runs the order path that operators need to observe: checkout, fulfillment, receipt, and customer update. Infrai keeps this example to one API key and one small HTTP client; the service still owns the business decision and its visible output.

## Run the decision locally

The unit test is the first check. It proves that a fulfilled order produces both the receipt and the customer-facing update.

```sh
go test ./...
```

For a live cutover, export `INFRAI_API_KEY`, set the domain and target in `main`, then run:

```sh
INFRAI_API_KEY=your-key go run .
```

The client decodes the `{ok, data, error, metadata}` envelope before considering the HTTP status. A rejected request is returned to the caller with its service error. A 429 waits with exponential backoff and honors `Retry-After`. Write retries carry a client request key.

## The operator sequence

`cutover` first calls `dns.domain.get` with the domain and takes `zone_id` from its response. It then calls `dns.record.upsert` with `zone_id`, `record_type: A`, the record name, the target address, and `ttl: 60`. Records are addressed by zone, so the domain string never substitutes for that identifier.

The rollback path is a second upsert to the same name with the previous address and the same short TTL. DNS caches expire on their own schedule, so the runbook should record the old address before changing it and verify resolution from more than one network.

## Why this shape

The dashboard-edit option is quick for one change but leaves the decision outside the service and makes the order transition hard to replay. A long TTL reduces DNS traffic but extends the rollback window. This service chooses a short TTL, an explicit zone lookup, and a single write boundary. The trade-off is deliberate: more DNS queries in exchange for a bounded cache window.

The API client is intentionally narrow. It exposes only the calls used by this workflow, reads the credential from the environment, uses explicit methods, and returns service errors. The order functions are local and deterministic, which keeps the reliability decision testable without needing a live DNS change.

## Files

`cutover_service.go` contains the client, cutover command, and order workflow. `cutover_service_test.go` checks the business result. `go.mod` keeps the example dependency-free.

## Before this ships: Ecommerce DNS Cutover Go

The snippet above stays copy-paste simple. Before you ship, a few **required** steps: The details below apply to Ecommerce DNS Cutover Go.

**Account & key**

**Ecommerce DNS Cutover Go:** Grab a key at the [Infrai console](https://infrai.cc) — one key and one bill across AI, email, storage and the rest, all plain REST. Billing & account docs: https://docs.infrai.cc.
