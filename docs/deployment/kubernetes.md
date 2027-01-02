# Kubernetes

Each [role](README.md#roles) runs on its own: migrations as a Job, and a Deployment each for the web server, queue workers and scheduler. They share their settings through one Secret.

## Manifests

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: hectic
---
apiVersion: v1
kind: Secret
metadata:
  name: hectic
  namespace: hectic
stringData:
  APP_KEY: base64:replace-me
  APP_URL: https://hectic.example.com
  DATABASE_URL: postgres://hectic:replace-me@postgres:5432/hectic
  TRUSTED_PROXIES: 10.0.0.0/8
---
apiVersion: batch/v1
kind: Job
metadata:
  name: hectic-migrate
  namespace: hectic
spec:
  backoffLimit: 3
  template:
    spec:
      restartPolicy: OnFailure
      containers:
        - name: migrate
          image: ghcr.io/dvjn/hectic:latest
          args: ["migrate", "--force"]
          envFrom:
            - secretRef: { name: hectic }
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: hectic-web
  namespace: hectic
spec:
  replicas: 2
  selector:
    matchLabels: { app: hectic-web }
  template:
    metadata:
      labels: { app: hectic-web }
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: web
          image: ghcr.io/dvjn/hectic:latest
          args: ["serve"]
          envFrom:
            - secretRef: { name: hectic }
          ports:
            - name: http
              containerPort: 8000
          readinessProbe:
            httpGet: { path: /up, port: http }
          livenessProbe:
            httpGet: { path: /up, port: http }
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: hectic-worker
  namespace: hectic
spec:
  replicas: 2
  selector:
    matchLabels: { app: hectic-worker }
  template:
    metadata:
      labels: { app: hectic-worker }
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: worker
          image: ghcr.io/dvjn/hectic:latest
          args: ["queue:work"]
          envFrom:
            - secretRef: { name: hectic }
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: hectic-scheduler
  namespace: hectic
spec:
  replicas: 1
  selector:
    matchLabels: { app: hectic-scheduler }
  template:
    metadata:
      labels: { app: hectic-scheduler }
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: scheduler
          image: ghcr.io/dvjn/hectic:latest
          args: ["schedule:work"]
          envFrom:
            - secretRef: { name: hectic }
---
apiVersion: v1
kind: Service
metadata:
  name: hectic
  namespace: hectic
spec:
  selector: { app: hectic-web }
  ports:
    - name: http
      port: 80
      targetPort: http
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: hectic
  namespace: hectic
spec:
  tls:
    - hosts: [hectic.example.com]
      secretName: hectic-tls
  rules:
    - host: hectic.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: hectic
                port: { name: http }
```

Replace the Secret's values, add the `OIDC_*` settings if the instance signs in through its own provider, point `DATABASE_URL` at your Postgres, and generate `APP_KEY` with `echo "base64:$(openssl rand -base64 32)"`. The Ingress uses your cluster's default ingress class and expects a certificate in `hectic-tls`.

## Upgrading

For each new version, delete the finished Job, since its template can't change, then apply the manifests with the new image tag:

```sh
kubectl -n hectic delete job hectic-migrate --ignore-not-found
kubectl apply -f hectic.yaml
```

The Deployments roll out while the Job runs. To migrate strictly first, apply the Job on its own and wait for it (`kubectl -n hectic wait --for=condition=complete job/hectic-migrate`) before applying the rest.
