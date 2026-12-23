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
  "$(cat .github/actions/container/keycloak.image)" \
  start-dev --import-realm
MITOSHI_TEST_KEYCLOAK_URL=http://127.0.0.1:8080 go test -count=1 -run '^TestKeycloak$' -v ./internal/server/
```

Every run makes up its own GitHub accounts, because Keycloak gives the people of the realm new ids at every import and Mitoshi links an account to one id only. So the test passes again against a database that it used before. A scenario that fails prints what the two servers wrote.

Keycloak must reach the test at `127.0.0.1` for the back-channel sign-out, which is why it shares the network of the host. The job `keycloak` of `.github/workflows/ci.yml` does the same.
