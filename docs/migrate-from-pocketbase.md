# Move a PocketBase app into myOpenBase

Move one app at a time. Start with the smallest. Keep the old server stopped but intact for a week after the new one is in use.

Each app becomes a project. Its public address will be `https://<name>.myopenbase.com`. A custom domain per project is not available. Update the app to call the project address.

## On the Mac, before the server

1. From the old PocketBase, download a backup zip. Use the admin backup, not a loose copy of `data.db`.
2. Note the PocketBase version the app is running. The project on myOpenBase must be that version or a newer one. The only version this panel has been tested with is 0.40.6.
3. Note whether the app has `pb_hooks`, `pb_public`, or `pb_migrations`. The zip restores the database and uploaded files. It does not replace hooks, public files, or migrations that already sit beside the database.
4. If you want a dry run, create a project in the local studio at `http://studio.localhost:8090`, upload the zip on Backups, and restore it there first. Delete that local project when you are satisfied.

## On the studio

1. Create the project. Pick the same PocketBase version, or a newer one. Wait until it is running.
2. On Overview, open Bring in data from an existing PocketBase. That lands on Backups with the upload open.
3. Upload the zip. The dialog shows how far the upload has got. Then restore it and type the project name.
4. If the app has hooks, public files, or migrations, copy those directories over SSH into the project folder on the server:

```bash
scp -r pb_hooks pb_public pb_migrations root@THE_IP:/var/lib/myopenbase/projects/THE_NAME/
ssh root@THE_IP chown -R myopenbase:myopenbase /var/lib/myopenbase/projects/THE_NAME
```

Restart the project from the studio after the copy. Skip any directory the app does not have.

5. Open the project address and sign in. Check a record, a file link, and a realtime page if the app uses one.
6. In the app's PocketBase settings, update OAuth redirect URLs to `https://<name>.myopenbase.com`.
7. Point the app at `https://<name>.myopenbase.com`.
8. Stop the old PocketBase. Do not delete it yet. After a week of normal use, delete it.

The restored database gets a new superuser written by myOpenBase. The password on the project's Connect page is the one to use, not the password from the old server.

If a restore fails, the panel puts the previous data back and leaves the project stopped with the error on screen. Read that error as it is written. Do not guess a friendlier cause.
