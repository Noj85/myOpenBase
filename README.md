# myOpenBase

Databases without the drama.

myOpenBase runs many PocketBase projects on one machine. The studio is the panel. Each project is its own PocketBase, on its own address.

## Run it locally

```bash
cd web && npm install
make dev
```

Open `http://studio.localhost:8090`. The first start prints a setup link in the log. The password needs at least 12 characters.

If you are locked out, stop the server and run `go run ./cmd/myopenbase reset-admin --dev`. It prints a new setup link. Projects on disk stay where they are.

## Run it on a server

The production shape is a VPSDime Linux6GB in Dallas, Ubuntu 24.04, with the domain `myopenbase.com` at GoDaddy. The studio is `https://studio.myopenbase.com`.

The steps, including the SSH key, DNS, and the off-site bucket, are in [docs/deploy-vpsdime.md](docs/deploy-vpsdime.md). Moving an existing PocketBase app is in [docs/migrate-from-pocketbase.md](docs/migrate-from-pocketbase.md). Getting back in after a lost server or a lost password is in [docs/recovery.md](docs/recovery.md).
