# Changing this installation's config

There are two ways to change the config, and they can be mixed:

- `mse configure`, from a terminal on any machine of the installation. Its menu covers the settings and secrets below (General, Backups, VPN, Healthchecks, App logins, and rotating the internal API keys) and checks them: the time zone must exist, the port must be a port, the Portainer password must have 12 characters, and a `b2:` repository needs its B2 keys. It updates the config first, then commits and pushes what it changed.
- Editing the files in this repository by hand. Every setting is a file here, so nothing needs the configuration tool.

Either way, a change reaches the apps at the next `mse apply`, or at each machine's nightly update.

## Plain files

Edit these with any editor.

| File | What it holds |
|---|---|
| `config.yml` | `config`: the version of this config's format, which is the engine's major version; a new major changes it. Not edited by hand. |
| `installation.env` | `TZ` (a time zone such as `Europe/London`), `JELLYFIN_ADMIN_USER`, `RESTIC_REPOSITORY` (an absolute folder path, `b2:<bucket>:<folder>` for Backblaze B2, or any other repository restic takes, such as `sftp:` or `s3:`, with its credentials added to `secrets/backup.sops.env`). `INSTALLATION_NAME` is fixed once the installation exists: its directory, repository, backups and healthchecks are named after it. The config's git remote says where it is kept. Keys and comments added by hand are kept by `mse configure`: `MEDIA_SERVER_HOST` sets the name the app addresses use, `HOMEPAGE_ALLOWED_HOSTS` adds names the landing page answers to, comma separated (for example a Tailscale name), next to this machine's own, and `HOMEPAGE_PORT` moves the landing page off port 80 when something else uses it. `VPN_PORT_FORWARDING=yes` (ProtonVPN only, under VPN in `mse configure`) forwards a port from the VPN to Deluge: gluetun gets `+pmp` added to the OpenVPN user, and `mse forward-port` keeps Deluge listening on the forwarded port. |
| `images.yml` | The image of every service, pinned to a digest. Renovate updates them. The landing page (`homepage`) runs only while its image is listed here. |
| `apps.yml` | Jellyfin's server name and libraries, Deluge's settings and plugins, Seerr's libraries and quality profiles, Bazarr's subtitle languages. Media and download paths are the ones every app sees inside its `/data` mount: `/data/media/movies`, `/data/media/tvshows`, `/data/downloads`. |
| `prowlarr.yml` | Prowlarr's indexers, the FlareSolverr proxy and the links to Sonarr and Radarr. |
| `configarr/config.yml` | Sonarr's and Radarr's quality profiles, custom formats, root folders (`/data/media/tvshows`, `/data/media/movies`), download client and naming, applied by Configarr. `!secret NAME` refers to a key in `secrets/apps.sops.env`; Configarr is given only the keys referred to. |
| `compose.override.yml` | Optional additions or changes to the engine's compose file, for example an extra volume. |

## Image updates

Renovate proposes a pull request for each image update in `images.yml`, and for the actions this repository's workflow uses.

- **Minor, patch and digest updates merge themselves** once the `check` workflow has passed on the pull request: `mse check-config` with the newest `mse` of this config's schema. Each machine applies them at its next nightly update.
- **Major updates wait** for a person to review and merge them.
- **A pull request whose check fails stays open**, and so does one with no checks at all.
- **To stop an update,** close its pull request; Renovate won't propose that version again. To stop updates merging themselves altogether, remove the rule with `"automerge": true` from `renovate.json`.
- **To undo one,** revert its merge; the next `mse apply` goes back to the previous image. If the app changed its database in between, restore the apps backup from before it as well.
- **A config made before this** gets it by copying `.github/workflows/check.yml` and the `automerge` rule in `renovate.json` from the engine's `config-template/`, and writing the engine's repository (`owner/name`) where the workflow names it.

## The landing page

The page at `http://<machine>` comes from the files in `homepage/`, in Homepage's own format ([its documentation](https://gethomepage.dev/configs/)). A new installation starts with a copy of the engine's default page there; from then on these files are the page, used as written, so anything Homepage offers can be changed:

| File | Holds |
|---|---|
| `homepage/settings.yaml` | title, theme, colour, layout and the other settings |
| `homepage/services.yaml` | the groups and tiles |
| `homepage/widgets.yaml` | the widgets along the top |
| `homepage/bookmarks.yaml` | bookmarks |
| `homepage/custom.css` | styles, for example `html { font-size: 20px; }` for bigger text |
| `homepage/images/` | images the page serves at `/images/<file>`: for example `background: /images/background.svg` or `favicon: /images/favicon.png` in `settings.yaml`, or an `icon:` of a tile |

A file that is missing comes from the engine's default page. `@INSTALLATION_NAME@`, `@HOST@` (this machine's address), `@ENGINE_VERSION@` and `@ENGINE_URL@` (the engine version's page on GitHub) are filled in. Anything named `Healthchecks`, a tile or a group, is left out while no read-only healthchecks.io API key is set. With the key, `@HEALTHCHECK_BACKUP_APPS@`, `@HEALTHCHECK_BACKUP_MEDIA@`, `@HEALTHCHECK_CHECK_BACKUP@`, `@HEALTHCHECK_UPDATE@`, `@HEALTHCHECK_CLEAN_DOWNLOADS@`, `@HEALTHCHECK_FORWARD_PORT@` and `@HEALTHCHECK_SEARCH_MISSING@` become the name of that check, the one this machine pings (on a machine that is not the main, its own update, clean-downloads, forward-port and search-missing checks), as in the default page's `https://healthchecks.io/api/v3/checks/?slug=@HEALTHCHECK_BACKUP_APPS@`; a tile naming a check healthchecks does not have yet is left out (in a tile with several widgets, only that check's widget, and the tile once none is left), and so is a group left with no tiles. The default page shows the checks as one `Healthchecks` tile at the top of its `Status` group, one row per check, with the tile's title linking to healthchecks.io.

While changing these files, `mse stack restart homepage` redraws the page and an open page reloads itself; `mse apply` does the same along with the rest of the config. Homepage is restarted only when the images change, since Homepage serves only the images it found when it started. Commit the files once the page looks right. The page's port is `HOMEPAGE_PORT` in `installation.env`, under General in `mse configure`.

## Secrets

The files in `secrets/` are encrypted with SOPS for the key in `.sops.yaml`. Open one with:

```
sops secrets/vpn.sops.env
```

SOPS decrypts it into your editor and encrypts it again when you save. It needs SOPS 3.12 or newer, the first to read the post-quantum age keys (`AGE-SECRET-KEY-PQ-1…`) `mse setup` makes for a new installation, and this installation's secrets key, which it reads from `~/.config/sops/age/keys.txt` (or the file in `SOPS_AGE_KEY_FILE`). Never save a decrypted copy inside this repository.

| File | Keys |
|---|---|
| `secrets/vpn.sops.env` | `VPN_SERVICE_PROVIDER`, `OPENVPN_USER`, `OPENVPN_PASSWORD`, `SERVER_COUNTRIES`. Any other gluetun setting can be added here too; `mse configure` keeps keys it does not manage. |
| `secrets/backup.sops.env` | `RESTIC_PASSWORD`, and for B2 `B2_ACCOUNT_ID` and `B2_ACCOUNT_KEY`. |
| `secrets/healthchecks.sops.env` | `HEALTHCHECKS_PING_KEY`, empty to turn the pings off. `HEALTHCHECKS_API_KEY` (optional): a read-only API key of the same healthchecks.io project, to show the checks' status on the landing page. `HEALTHCHECKS_MANAGE_KEY` (optional): a read-write API key of the same project; with it, `mse apply` on a machine with systemd sets up the checks' schedules and descriptions (see the engine's docs/BACKUP.md). |
| `secrets/apps.sops.env` | `JELLYFIN_ADMIN_PASSWORD`, `DELUGE_WEB_PASSWORD`, `PORTAINER_ADMIN_PASSWORD` (at least 12 characters), and the internal `SONARR_API_KEY`, `RADARR_API_KEY` and `PROWLARR_API_KEY`. |

The internal API keys connect the apps to each other. Change one with Rotate keys in `mse configure` rather than by hand; the next `mse apply` gives the app its new key and rewires every app that uses it.

Deluge's web password is applied at every update. Jellyfin's and Portainer's admin passwords are used when those apps are first set up; to change one later, change it in the app as well as here.

## Applying a change

`mse configure` commits what it changes and pushes it; if the push fails, it says so, keeps the commit and gives the command to push it. It doesn't apply the change on the machine it runs on: it ends by saying so, with `mse apply` to apply it there straight away. A machine that joined the installation can push because its deploy key for the config has write access. For a change made by hand, commit it:

```
git -C ~/<name>/config commit -am "What changed"
```

For a config kept on GitHub, push the commit. Every machine of the installation applies it at its next daily update (`mse update --apply`), or straight away with `mse update --apply`. For a local-only config, run `mse apply`.

`mse update` refuses to run while the config has changes that are not committed, and lists them. `mse update --apply` pulls the config and applies it, and `mse apply` applies the config as it is on disk, to try a change before committing it.
