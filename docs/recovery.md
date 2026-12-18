# Recovery

Two ways back in. Neither one needs the projects to be recreated by hand.

## A new server from off-site copies

The bucket holds zip files of each project. It does not hold the panel admin password or `master.key`.

1. Install myOpenBase on the new machine and point the wildcard DNS record at it.
2. Open `https://studio.<domain>/setup` and create the admin. The password needs at least 12 characters.
3. On Server, enter the same bucket, access key, and secret, then Test bucket.
4. Create a project with the same slug as the one you are bringing back. Wait until it is running.
5. On that project's Backups page, use Upload a copy for a zip from the bucket, or wait until the panel lists the copies it fetched. Restore that copy and type the project name.
6. The records, files, and tables come back. myOpenBase writes the new project's superuser into the restored database, so the password on Connect is the new one, not the password from the old server.
7. Point each app at `https://<slug>.<domain>` again.

If the bucket was never set up, use a zip you downloaded earlier and upload that instead. A raw `data.db` file is not a backup the panel can restore.

## Locked out of the panel

Projects stay on disk. This only replaces the panel admin.

The bucket and the VPSDime nightly backup cover different things. The bucket has the checked zips of each project's database and files. The nightly backup has the rest of the container: `pb_hooks`, `pb_public`, migrations, the panel database, and `master.key`. Use the nightly backup when the server itself is gone. Use the bucket when one project needs to be put back.

1. Stop myOpenBase so it is not using `meta.db`. On the server that is `systemctl stop myopenbase`.
2. Run:

```bash
myopenbase reset-admin --data-dir /var/lib/myopenbase
```

On this machine, from the project folder:

```bash
./bin/myopenbase reset-admin --dev
```

3. The command prints a setup link with a token. Open that link and create the admin again. The password needs at least 12 characters.
4. Start myOpenBase. The projects are still there. Start any that were running before.

Do not delete `data/projects` or the off-site bucket to get back into the panel.
