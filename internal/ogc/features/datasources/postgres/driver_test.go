package postgres

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestInitConnectionPoolWithReadOnlyRole(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "docker.io/imresamu/postgis:16-3.5-bookworm",
			Env:          map[string]string{"POSTGRES_USER": "postgres", "POSTGRES_PASSWORD": "postgres"},
			ExposedPorts: []string{"5432/tcp"},
			WaitingFor:   wait.ForListeningPort("5432/tcp"),
		},
		Started: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, container.Terminate(ctx))
	})

	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "5432/tcp")
	require.NoError(t, err)
	adminConnectionString := fmt.Sprintf(
		"postgres://postgres:postgres@%s/postgres?sslmode=disable",
		net.JoinHostPort(host, port.Port()),
	)

	adminConn, err := pgx.Connect(ctx, adminConnectionString)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, adminConn.Close(ctx))
	})

	_, err = adminConn.Exec(ctx, `create extension if not exists postgis`)
	require.NoError(t, err)

	// A writable setup role creates missing prerequisites.
	setupPool, err := InitConnectionPool(ctx, adminConnectionString)
	require.NoError(t, err)
	setupPool.Close()

	_, err = adminConn.Exec(ctx, `create role gokoala_reader login password 'reader'`)
	require.NoError(t, err)
	_, err = adminConn.Exec(ctx, `grant connect on database postgres to gokoala_reader`)
	require.NoError(t, err)
	_, err = adminConn.Exec(ctx, `grant usage on schema public to gokoala_reader`)
	require.NoError(t, err)
	_, err = adminConn.Exec(ctx, `revoke create on schema public from public`)
	require.NoError(t, err)

	readerConnectionString := fmt.Sprintf(
		"postgres://gokoala_reader:reader@%s/postgres?sslmode=disable",
		net.JoinHostPort(host, port.Port()),
	)

	// Existing prerequisites must not require DDL privileges.
	readerPool, err := InitConnectionPool(ctx, readerConnectionString)
	require.NoError(t, err)
	t.Cleanup(readerPool.Close)
	var transactionReadOnly string
	err = readerPool.QueryRow(ctx, `show transaction_read_only`).Scan(&transactionReadOnly)
	require.NoError(t, err)
	require.Equal(t, "on", transactionReadOnly)

	t.Run("collations in a later search path schema", func(t *testing.T) {
		_, err := adminConn.Exec(ctx, `
			create schema features_data;
			grant usage on schema features_data to gokoala_reader`)
		require.NoError(t, err)

		pool, err := InitConnectionPool(ctx, readerConnectionString+
			"&search_path=features_data,public&default_transaction_read_only=on")
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		var schema string
		require.NoError(t, pool.QueryRow(ctx, `select current_schema()`).Scan(&schema))
		require.Equal(t, "features_data", schema)
	})

	// Missing prerequisites still fail with instructions for provisioning them.
	_, err = adminConn.Exec(ctx, `drop collation public.nocase`)
	require.NoError(t, err)
	missingPool, err := InitConnectionPool(ctx, readerConnectionString)
	require.Nil(t, missingPool)
	require.ErrorContains(t, err, `required PostgreSQL collation "NOCASE" is missing`)
	require.ErrorContains(t, err, "create it beforehand")
}
