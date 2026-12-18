# mitoshi Helm chart

Runs the mitoshi team server. The chart creates a Deployment, Service, ConfigMap, a NetworkPolicy and, when enabled, an Ingress. It creates no Secret and renders no secret value.

There is no published release yet, so build the image from `deploy/Dockerfile`, push it to your registry and set `image.repository` and `image.tag`.

```sh
kubectl create secret generic mitoshi-env \
  --from-literal=MITOSHI_WEBHOOK_SECRET="$WEBHOOK_SECRET" \
  --from-literal=MITOSHI_CLIENT_SECRET="$CLIENT_SECRET" \
  --from-literal=MITOSHI_SESSION_KEY="$(openssl rand -hex 32)" \
  --from-literal=PGPASSWORD="$DB_PASSWORD"
kubectl create secret generic mitoshi-github-app --from-file=private-key.pem=./app-key.pem
helm install mitoshi ./deploy/helm/mitoshi -f my-values.yaml
```

Every value is documented in [values.yaml](values.yaml). The values you must set: `config.publicURL`, `config.store`, `config.repos`, `config.github.appID`, `config.github.installationID`, `config.github.clientID` and `ingress.host`. Registering the GitHub App and the rest of the setup: [docs/DEPLOY.md](../../../docs/DEPLOY.md).
