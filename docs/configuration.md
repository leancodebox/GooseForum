# GooseForum Configuration

[中文](configuration_ZH.md) | [English](configuration.md)

This document describes the main GooseForum configuration options. On startup, GooseForum checks for `config.toml` in its working directory and creates a default configuration if the file does not exist.

## Configuration File Structure

The configuration uses TOML and contains these main sections:

- `[app]`: Application settings
- `[server]`: Server settings
- `[authsession]`: Login session lifetime
- `[cache]`: Replaceable business cache backend
- `[db]`: Database settings
- File storage is managed in the admin console.
- `[log]`: Logging

## Configuration Options

### [app] Application Settings

```toml
[app]
env = "production"              # Environment: local, production
debug = false                   # Optional debug override
cdn_url = ""                    # CDN URL
```

- `env`: Controls environment-dependent loading behavior. Use `production` for production deployments.
- `debug`: Optional override. When omitted, debug mode defaults to enabled in `local` and disabled in other environments. Enabling it provides more detailed log output.
- `cdn_url`: CDN URL for static assets.

### [server] Server Settings

```toml
[server]
url = "http://localhost"        # Base site URL
port = 5234                     # Listening port
readHeaderTimeoutSeconds = 10   # Request header timeout
readTimeoutSeconds = 60         # Full request timeout, including upload bodies
writeTimeoutSeconds = 60        # Response write timeout
idleTimeoutSeconds = 120        # Keep-Alive idle timeout
```

- `url`: Used to generate URLs for features such as RSS and sitemaps.
- `port`: The template sets 5234. An existing file without this key retains the 8080 fallback.
- All timeout values are in seconds; `0` disables a timeout. Slow uploads must finish within `readTimeoutSeconds`.

### [authsession] Login Sessions

```toml
[authsession]
validTime = 604800 # Sliding session lifetime in seconds
```

- `validTime`: Session lifetime; defaults to 604800 seconds (7 days). Active sessions renew when less than one day remains. Existing `jwtopt.validTime` values remain supported for older configurations.
- Authentication reads session and account state from the database. Concurrent requests may share a batch query. Stop old instances that cache authentication results before upgrading so they cannot serve revoked sessions.

### [cache] Cache Settings

```toml
[cache]
driver = "memory"
```

`memory` is the default. To share business caches across GooseForum instances, use the same
Redis 7.4 or newer endpoint and prefix on every instance.

```toml
[cache]
driver = "redis"

[cache.redis]
url = "redis://127.0.0.1:6379/0"
prefix = "gooseforum"
```

The example URL and prefix are the defaults. Use a distinct prefix per forum or environment.
The URL accepts authentication and `rediss://` for TLS. The app checks the selected backend
at startup. Changing it requires a restart. The selected backend applies to business
caches, unseen-topic state, and activation email resend quotas.
The `memory` mode keeps unseen-topic state and resend quotas on disk in Badger.
After switching to Redis and restarting, the app uses the reading progress and resend quotas already in Redis. An empty Redis starts with fresh progress and quotas.

**Redis upgrades** from the previous shared authorization cache or grouped key format require a coordinated cutover. Drain traffic and stop all old nodes, workers and CLI writers before starting the new version. Mixed versions can honor revoked permissions. Pending MFA challenges may require a new login. Before rollback, stop all writers and let old authorization and authentication keys expire or remove them selectively. The previous role cache lasts up to ten minutes. Preserve reading history and quotas.

Client events and configuration broadcasts follow `cache.driver`. The default `memory` driver delivers events locally. The `redis` driver uses `cache.redis.url` and `cache.redis.prefix` for cross-instance delivery. Deployments that previously enabled Redis only for broadcasts must set `cache.driver = "redis"` to retain cross-instance delivery after upgrading.

Client events use the `v1` Pub/Sub channel. When upgrading from a build using `v2`, update all instances together to keep cross-instance notifications working.

### [db] Database Settings

```toml
[db]
migration = "on"                         # Database migrations: on, off
backupSqlite = true                      # Enable scheduled SQLite backups
backupDir = "./storage/databasebackup/"  # Backup directory
keep = 7                                 # Number of backups to retain
spec = "0 3 * * *"                       # Backup schedule (cron expression)
```

- `migration`: Enables database migrations. With `off`, `serve` skips automatic migration and the explicit `migrate` command exits with an error. Back up both databases. Run one upgrade process with `on` before starting other nodes with `off`; check its exit status and HTTP readiness. If migration history is missing or invalid, stop and check against the backup. Do not manually set the latest version.
- `backupSqlite`: Enables automatic SQLite backups.
- `backupDir`: Directory for backup files.
- `keep`: Number of backup files to retain.
- `spec`: Cron expression; the default runs backups daily at 03:00.

#### [db.default] Primary Database

```toml
[db.default]
connection = "sqlite"                # Database type: sqlite, mysql, postgres
path = "./storage/database/sqlite.db" # SQLite database path
url = "user:pass@tcp(host:3306)/db?charset=utf8mb4&parseTime=True&loc=Local" # MySQL DSN
maxIdleConnections = 3               # Maximum idle connections
maxOpenConnections = 5               # Maximum open connections
maxLifeSeconds = 300                 # Maximum connection lifetime in seconds
```

SQLite example:

```toml
[db.default]
connection = "sqlite"
path = "./storage/database/sqlite.db"
```

MySQL example:

```toml
[db.default]
connection = "mysql"
url = "username:password@tcp(localhost:3306)/gooseforum?charset=utf8mb4&parseTime=True&loc=Local"
maxIdleConnections = 10
maxOpenConnections = 20
maxLifeSeconds = 3600
```

PostgreSQL example:

```toml
[db.default]
connection = "postgres"
url = "host=localhost port=5432 user=gooseforum password=secret dbname=gooseforum sslmode=disable TimeZone=Asia/Shanghai"
maxIdleConnections = 10
maxOpenConnections = 20
maxLifeSeconds = 3600
```

`postgresql` is also accepted as the connection name. The `url` setting may use
either PostgreSQL keyword/value format (shown above) or a `postgres://` URL.

### File storage

Use **Settings → File storage** in the admin console to select separate destinations for new images and attachments. Database storage works out of the box. S3 images can use a public bucket domain or CDN prefix. Leave the public URL empty to serve images through the forum. For attachments, configure a separate private S3 bucket or OpenList directory. Downloads go through the forum's access checks.

New S3 image connections default to **Via server**. Upgrades preserve each existing connection’s upload method, including direct uploads for connections imported from TOML.

- **Via server** routes images through the forum server and uses its bandwidth. Browsers need no direct access to S3 or upload CORS configuration.
- **Direct browser upload** requires browser access to S3 and a bucket CORS policy allowing the site origin, `PUT` and the `Content-Type` header. Failed uploads do not automatically switch to server uploads.

Save the connection and click **Test connection** before switching the image destination. The server writes, reads and deletes a temporary object. In direct mode, the current browser also uploads a test object using a presigned URL, and the server checks and deletes it.

On upgrade, keep the existing `[storage]` and `[storage.s3]` sections until the first startup completes. The file database imports the connection as `legacy-s3` for existing S3 objects. Manage connections and new upload destinations in the admin console thereafter. Upgrade all instances before switching destinations. Back up the deployment secret and remote objects alongside the file database.

### [log] Logging

```toml
[log]
type = "stdout"                 # Output: stdout, file
path = "./storage/logs/run.log" # Log file path
maxage = 10                     # Maximum retention in days
maxsize = 256                   # Maximum file size in MB
maxBackUps = 30                 # Maximum number of backup log files
```

- `type`: `stdout` writes to the console; `file` writes to a file.
- File logging rotates automatically according to the size and retention settings.
- `maxage`: Rotated log files older than this number of days are removed.
- `maxsize`: Log files are rotated when they exceed this size.
- `maxBackUps`: Number of rotated log files to retain.

### OAuth Login

OAuth settings are stored in the database and managed under **Settings > OAuth** in the admin console. Built-in providers include GitHub, Google, and Discord. You can also add OpenID Connect providers that support Discovery.

The admin console displays the callback URL for each provider. A provider appears on the login and account linking pages only when it is enabled and both its Client ID and Client Secret are configured. Legacy `[github]` settings are migrated into the database on startup; remove them from `config.toml` after confirming that migration succeeded.

## Configuration Reloading

GooseForum supports configuration reloading. Changes to `config.toml` take effect without a restart, except for settings that require one.

Restart the service after changing:

- The listening port (`server.port`)
- Database connection settings (`db.*`)
- Logging settings (`log.*`)

## Security Recommendations

1. **Session storage**: Protect the database; only SHA-256 hashes of random login tokens are stored there.
2. **Database password**: Use a strong password and rotate it regularly.
3. **Mail password**: Use an application-specific password or authorization code.
4. **File permissions**: Restrict access to the configuration file; mode `600` is recommended.

```bash
chmod 600 config.toml
```

## Troubleshooting

### Common Problems

**The service does not start**

- Check whether the port is already in use.
- Check the configuration file for syntax errors.
- Read the logs for detailed error messages.

**The database connection fails**

- Check whether the database service is running.
- Verify the connection string.
- Check the database user's permissions.

**Email delivery fails**

- Check the SMTP settings in the admin console.
- Verify the mail username and password.
- Check network connectivity.

### Debug Mode

To explicitly enable debug mode:

```toml
[app]
env = "production"
debug = true

[log]
type = "stdout"
```

## Related Documentation

- [Quick Start](../README.md#quick-start)
- [Chinese Configuration Guide](configuration_ZH.md)
