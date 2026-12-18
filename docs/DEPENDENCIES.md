# Direct dependency review

Reviewed on 2026-12-18. This inventory covers the application manifests. The release SBOMs cover the resolved dependencies, including transitive packages.

| Ecosystem and package | Current | Latest stable observed | Licence | Maintenance and decision |
| --- | --- | --- | --- | --- |
| Go · [github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5) | v5.13.0 | [v5.13.0](https://pkg.go.dev/github.com/jackc/pgx/v5?tab=versions) | [MIT](https://github.com/jackc/pgx/blob/v5.13.0/LICENSE) | Active. Releases on 2026-10-31 and 2026-11-11. The [v5 policy](https://github.com/jackc/pgx/blob/v5.13.0/README.md#version-policy) follows semantic versioning and upstream Go and PostgreSQL support windows. Keep the current pin. |
| npm · dashboard | Unavailable | Unavailable | Unassessed | Planned. This checkout lacks both `web/package.json` and `web/pnpm-lock.yaml`. The embedded `web/static/index.html` is a placeholder. |

The Go version comes from [go.mod](../go.mod). [The PostgreSQL store](../internal/store/postgres.go) imports both pgx and pgxpool from that module. The other five requirements are indirect. The Go package index and the cached tag agree on v5.13.0. The local `go list -m -u all` check could not resolve the Go proxy, so repeat it on a connected host before approval.

Once the web sources are available, inventory all dependency sections in the manifest. For each package, use `npm view "$name" dist-tags.latest time.modified repository.url` and `npm view "$name@$version" version license deprecated engines peerDependencies` for both the pinned and candidate versions. Check upstream support and licence text before changing a pin. Require the matching lockfile and both web SBOMs before approving the dashboard.
