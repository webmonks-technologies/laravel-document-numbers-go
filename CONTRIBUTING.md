# Contributing

Bug reports and pull requests are welcome. For a new feature, please open an issue first.

Before you send a pull request:

```bash
gofmt -l .
go vet ./...
go test ./...
```

The tests use SQLite in memory. To run them on another database, set `TEST_DATABASE_URL` to an empty test database:

```bash
TEST_DATABASE_URL='mysql://root@127.0.0.1:3306/test' go test ./...
TEST_DATABASE_URL='mariadb://root@127.0.0.1:3306/test' go test ./...
TEST_DATABASE_URL='postgres://postgres@127.0.0.1:5432/test' go test ./...
```

Add a test for what you change, and a line in `CHANGELOG.md`.
