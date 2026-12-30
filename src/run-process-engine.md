---
description: How to run a process engine?
---

# Run a process engine

For running a process engine, only a connection to a PostgreSQL database is required. To configure a database connection, the environment variable `GO_BPMN_PG_DATABASE_URL` must be set - an example:

```sh
export GO_BPMN_PG_DATABASE_URL="postgres://username:password@127.0.0.1:5432/database?search_path=schema"
```

Connection string examples and connection pool variables can be found in the [pgxpool](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool@v5.9.2#ParseConfig) Go package documentation.

After a PostgreSQL database connection is configured, the daemon can be started:

```sh
go-bpmn-pgd run
```

## Configuration

A process engine daemon is configured via environment variables and/or environment variable files (so called `env` files).

Show available configuration options - see <a href="go-bpmn-pgd.html#list-conf-opts" target="_blank">output</a>

```sh
go-bpmn-pgd list-conf-opts
```

Print current configuration, considering environment variables and specified environment variable files -
see default <a href="go-bpmn-pgd.html#list-conf" target="_blank">output</a>

```sh
go-bpmn-pgd list-conf
```

::: tip How to create a custom configuration?

As a starting point, the daemon's default configuration can be used to create an `env` file.

:::

```sh
go-bpmn-pgd list-conf > go-bpmn-pgd.env

# edit go-bpmn-pgd.env

go-bpmn-pgd run --env-file go-bpmn-pgd.env
```
