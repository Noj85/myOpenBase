# Deploy myOpenBase on VPSDime

The panel and every project share one Linux server. The studio is `https://studio.myopenbase.com`. Each project is `https://<name>.myopenbase.com`.

The domain you registered is `www.myopenbase.com`. The setting myOpenBase wants is the base name, `myopenbase.com`. `www` and the bare domain are not the studio.

## What is still missing

Three things are not in this repository, and the install stops without them.

1. An SSH key. The server should refuse password login.
2. An S3-compatible bucket from another provider. VPSDime nightly backups are not this bucket.
3. The list of PocketBase apps to move, each with its PocketBase version and whether it has `pb_hooks` or `pb_public`.

## Order the server

On the VPSDime order form:

- Plan: Linux6GB, Dallas, $7 a month.
- Tab: Operating systems. Choose Ubuntu 24.04.
- Leave the Applications tab alone. Coolify binds ports 80 and 443, and myOpenBase needs both for its own certificates.
- Add Nightly Backups, $5 a month. Leave extra CPU, disk, and bandwidth off.

On Access, add an SSH public key and turn off root password login if the form offers it.

### Make the SSH key

On the Mac:

```bash
ls ~/.ssh/id_ed25519.pub
```

If that file exists, that is the public key. If it does not:

```bash
ssh-keygen -t ed25519 -C "myopenbase" -f ~/.ssh/id_ed25519
```

Press Enter for an empty passphrase only if you accept that. Then copy the public key, the file ending in `.pub`, into the VPSDime key field:

```bash
pbcopy < ~/.ssh/id_ed25519.pub
```

Never paste the file without `.pub`. That one is the private key.

After the server exists, write down its IPv4 address. Log in with:

```bash
ssh -i ~/.ssh/id_ed25519 root@THE_IP
```

## First login

On the server, before installing myOpenBase:

```bash
apt-get update
apt-get upgrade -y
apt-get install -y unattended-upgrades
dpkg-reconfigure -f noninteractive unattended-upgrades
```

Confirm password login is refused. In `/etc/ssh/sshd_config`, `PasswordAuthentication` and `KbdInteractiveAuthentication` are both `no`. Then:

```bash
sshd -t && systemctl reload ssh
ss -lnt
```

Before myOpenBase is installed, only port 22 should listen. After it is installed, 80 and 443 listen as well. Nothing else should answer from outside.

## DNS at GoDaddy

In GoDaddy, open DNS for `myopenbase.com` and add two A records, both pointing at the server IP.

| Type | Name | Value |
| --- | --- | --- |
| A | studio | the server IP |
| A | * | the server IP |

Leave the existing `www` and `@` records as they are. They are not the panel. Wait until both names answer with the server IP before the first install. A certificate is issued the first time a browser opens each name.

## Build the bundle on the Mac

The GitHub repository is private, so the server cannot download a release by itself. From this project folder:

```bash
make release-linux
```

That writes `build/myopenbase-linux-amd64.tar.gz`. Copy it up and unpack it:

```bash
scp build/myopenbase-linux-amd64.tar.gz root@THE_IP:/root/
ssh root@THE_IP
tar -xzf myopenbase-linux-amd64.tar.gz
cd myopenbase
sudo ./install.sh --domain myopenbase.com --acme-email you@myopenbase.com --binary ./myopenbase
```

Use a real address for `--acme-email`. Let's Encrypt uses it if a certificate has to be recovered. The script keeps an existing `/etc/myopenbase/myopenbase.env` and does not overwrite it.

The script waits until the server has written a setup link, then prints it. Open that link and create the admin. The password needs at least 12 characters. After that, the studio is `https://studio.myopenbase.com`.

On Account, choose Set up authenticator and turn it on before you put a real project on the server. The Server page should say both names point at this server. If it does not, the note names the lookup that failed.

A later binary replaces the program and restarts it, and leaves the settings file alone:

```bash
sudo ./install.sh --upgrade --binary ./myopenbase
```

## If the service does not start

VPSDime runs LXC containers. The install script tries the file protections first and relaxes `ProtectSystem`, `ProtectHome`, and `PrivateTmp` only if systemd answers 226. If the journal complains about `MemoryMax`, add this drop-in and start again:

```bash
sudo mkdir -p /etc/systemd/system/myopenbase.service.d
sudo tee /etc/systemd/system/myopenbase.service.d/limits.conf <<'EOF'
[Service]
MemoryMax=infinity
EOF
sudo systemctl daemon-reload
sudo systemctl restart myopenbase
```

## Off-site copies

On Server, fill in the bucket and choose Test bucket before Save bucket. Any S3-compatible endpoint works, including Backblaze B2 and Cloudflare R2.

The two copies cover different things.

- The bucket keeps the last 30 checked zips of each project's database and files. Restoring one project uses these.
- The VPSDime nightly backup is a copy of the whole container: `pb_hooks`, `pb_public`, migrations, the panel database, and `master.key`. The bucket does not have those. Restoring the nightly backup is for a lost server, not for one bad project.

## Alerts and uptime

On Server, under Alerts, either set a webhook or an SMTP mailbox. Leave both blank and nothing is sent. One message goes out per event each hour, when a project stops by itself, a copy fails, or the disk is tight.

A webhook can be a private topic in the ntfy app, such as `https://ntfy.sh/a-long-unguessable-name`. For mail, use the host, port 587, the user, an app password, and the address the message comes from and goes to.

The server cannot tell you when the server itself is down. Add a free check at UptimeRobot for `https://studio.myopenbase.com/api/health`, every five minutes.

## Disk

The Server page shows how much space is free and warns when it is under 15 percent. This plan has 30 GB. Checked copies and the files a project serves are what fill it. Delete copies you no longer need, or add storage on the VPSDime order. Adding storage keeps the same address.

## Updating myOpenBase

On the Mac, from this project folder:

```bash
git pull
make release-linux
scp build/myopenbase-linux-amd64.tar.gz root@THE_IP:/root/
```

On the server:

```bash
tar -xzf myopenbase-linux-amd64.tar.gz
cd myopenbase
sudo ./install.sh --upgrade --binary ./myopenbase
```

The settings file is left as it is. The Server page shows the version that is running, which is the git description of the build.

## Restoring a VPSDime nightly backup

Use this when the server itself is gone, or when `master.key`, the panel database, hooks, or public files are gone. For one project's records and files, restore a copy from Backups instead.

1. In the VPSDime panel, open the nightly backups and restore the files you need into place. `master.key` and the panel database live in `/var/lib/myopenbase`. A project's hooks and public files live in `/var/lib/myopenbase/projects/<name>`.
2. Stop myOpenBase before you replace those files: `systemctl stop myopenbase`.
3. Start it again and sign in. If the panel database was replaced, the admin is the one from that night.
4. Open each project and confirm it is running. A project whose copy in the bucket is newer than the nightly file can be restored from Backups after that.

## Rehearse before real data

Do this once, with a throwaway project, before uploading anyone's database.

1. Create a project. Wait until its address loads and the certificate is valid.
2. On Backups, save a copy, then restore it and type the project name.
3. Run `systemctl restart myopenbase`. The project should come back running.
4. Reboot the server. SSH back in and confirm the studio and the project load.
5. Point a project at a command that exits immediately, or stop its process in a loop, and confirm the panel stops retrying and shows why. Delete that project when you are done.

Then move the smallest real app, using the migration guide.
