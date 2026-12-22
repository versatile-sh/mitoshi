# Test values

`mitoshi-test-realm.json` is a realm for one test, `TestKeycloak` in `internal/server`. Every name, password, client secret and one-time code seed in it was made up for that test, is public, and opens nothing. Never import it into a real server.

The address `@mitoshi.test` uses a domain that is reserved for tests, so no mail can reach anybody.

| Person | Group | Realm role | Used for |
| --- | --- | --- | --- |
| `ada` | `platform` | `ci-owner` | the role `admin`, a changed group, sign-out from both sides |
| `vera` | `quality` | `ci-viewer` | the role `viewer`, a sign-in without a second factor |
| `tess` | `quality` | `ci-viewer` | a sign-in with a one-time code |
| `otto` | `sales` | none | a person outside the groups |
| `dora` | `quality` | `ci-viewer` | a person who is disabled |
| `root` | none | administrator of this realm | the test changes groups, people and keys as this person |

Run it against a server that you started:

```sh
docker run --rm --network host \
  --volume "$PWD/internal/server/testdata/keycloak/mitoshi-test-realm.json:/opt/keycloak/data/import/mitoshi-test-realm.json:ro" \
  quay.io/keycloak/keycloak:26.8.4@sha256:2fb894a2f22d48cecaf538fa7c552e6cbd8958dbd4f39f5c2718fbdf37778b17 \
  start-dev --import-realm
MITOSHI_TEST_KEYCLOAK_URL=http://127.0.0.1:8080 go test -count=1 -run '^TestKeycloak$' -v ./internal/server/
```

Keycloak must reach the test at `127.0.0.1` for the back-channel sign-out, which is why it shares the network of the host. The job `keycloak` of `.github/workflows/ci.yml` does the same.
