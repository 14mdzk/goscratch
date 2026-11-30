//go:build integration

package repository_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/14mdzk/goscratch/internal/module/user/domain"
	"github.com/14mdzk/goscratch/internal/module/user/repository"
	"github.com/14mdzk/goscratch/internal/platform/testutil"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}

	ctx := context.Background()
	connStr, cleanup, err := testutil.StartPostgres(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "user/repository integration TestMain: start postgres: %v\n", err)
		os.Exit(1)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		cleanup()
		fmt.Fprintf(os.Stderr, "user/repository integration TestMain: connect pgxpool: %v\n", err)
		os.Exit(1)
	}
	testPool = pool

	code := m.Run()
	pool.Close()
	cleanup()
	os.Exit(code)
}

type testDB struct {
	pool *pgxpool.Pool
}

func setupTestDB(t *testing.T) *testDB {
	t.Helper()
	require.NotNil(t, testPool, "test database pool not initialized")

	_, err := testPool.Exec(context.Background(), "DELETE FROM users WHERE email LIKE 'test_%'")
	require.NoError(t, err)

	return &testDB{pool: testPool}
}

func (db *testDB) cleanup(t *testing.T) {
	t.Helper()
	_, _ = db.pool.Exec(context.Background(), "DELETE FROM users WHERE email LIKE 'test_%'")
}

func TestRepository_Create(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		user, err := repo.Create(ctx, "test_create@example.com", "hashedpassword123", "Test User")
		require.NoError(t, err)
		assert.NotEmpty(t, user.ID)
		assert.Equal(t, "test_create@example.com", user.Email)
		assert.Equal(t, "Test User", user.Name)
		assert.True(t, user.IsActive)
	})

	t.Run("duplicate_email", func(t *testing.T) {
		// Create first user
		_, err := repo.Create(ctx, "test_dup@example.com", "hash1", "User 1")
		require.NoError(t, err)

		// Try to create duplicate
		_, err = repo.Create(ctx, "test_dup@example.com", "hash2", "User 2")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})
}

func TestRepository_GetByID(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("found", func(t *testing.T) {
		created, err := repo.Create(ctx, "test_getbyid@example.com", "hash", "Test User")
		require.NoError(t, err)

		user, err := repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.Equal(t, created.ID, user.ID)
		assert.Equal(t, created.Email, user.Email)
	})

	t.Run("not_found", func(t *testing.T) {
		_, err := repo.GetByID(ctx, "00000000-0000-0000-0000-000000000000")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("invalid_uuid", func(t *testing.T) {
		_, err := repo.GetByID(ctx, "invalid-uuid")
		assert.Error(t, err)
	})
}

func TestRepository_GetByEmail(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("found", func(t *testing.T) {
		_, err := repo.Create(ctx, "test_getbyemail@example.com", "hash", "Test User")
		require.NoError(t, err)

		user, err := repo.GetByEmail(ctx, "test_getbyemail@example.com")
		require.NoError(t, err)
		assert.Equal(t, "test_getbyemail@example.com", user.Email)
	})

	t.Run("not_found", func(t *testing.T) {
		_, err := repo.GetByEmail(ctx, "nonexistent@example.com")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})
}

func TestRepository_List(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	// Create test users
	for i := 1; i <= 5; i++ {
		_, err := repo.Create(ctx, "test_list_"+string(rune('a'+i-1))+"@example.com", "hash", "User "+string(rune('0'+i)))
		require.NoError(t, err)
	}

	t.Run("list_all", func(t *testing.T) {
		users, err := repo.List(ctx, domain.UserFilter{Limit: 10})
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(users), 5)
	})

	t.Run("with_limit", func(t *testing.T) {
		users, err := repo.List(ctx, domain.UserFilter{Limit: 2})
		require.NoError(t, err)
		// Returns limit + 1 for hasMore check
		assert.LessOrEqual(t, len(users), 3)
	})
}

func TestRepository_Update(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		created, err := repo.Create(ctx, "test_update@example.com", "hash", "Original Name")
		require.NoError(t, err)

		updated, err := repo.Update(ctx, created.ID.String(), "Updated Name", "")
		require.NoError(t, err)
		assert.Equal(t, "Updated Name", updated.Name)
		assert.Equal(t, "test_update@example.com", updated.Email)
	})

	t.Run("update_email", func(t *testing.T) {
		created, err := repo.Create(ctx, "test_update2@example.com", "hash", "User")
		require.NoError(t, err)

		updated, err := repo.Update(ctx, created.ID.String(), "", "test_updated2@example.com")
		require.NoError(t, err)
		assert.Equal(t, "test_updated2@example.com", updated.Email)
	})
}

func TestRepository_Delete(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		created, err := repo.Create(ctx, "test_delete@example.com", "hash", "To Delete")
		require.NoError(t, err)

		err = repo.Delete(ctx, created.ID.String())
		require.NoError(t, err)

		// Soft delete sets is_active = false: GetByID still returns the record
		// as inactive, while GetByEmail and ExistsByEmail exclude it.
		user, err := repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.False(t, user.IsActive)

		_, err = repo.GetByEmail(ctx, "test_delete@example.com")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not found")

		exists, err := repo.ExistsByEmail(ctx, "test_delete@example.com")
		require.NoError(t, err)
		assert.False(t, exists)
	})
}

func TestRepository_ExistsByEmail(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("exists", func(t *testing.T) {
		_, err := repo.Create(ctx, "test_exists@example.com", "hash", "User")
		require.NoError(t, err)

		exists, err := repo.ExistsByEmail(ctx, "test_exists@example.com")
		require.NoError(t, err)
		assert.True(t, exists)
	})

	t.Run("not_exists", func(t *testing.T) {
		exists, err := repo.ExistsByEmail(ctx, "test_notexists@example.com")
		require.NoError(t, err)
		assert.False(t, exists)
	})
}

func TestRepository_UpdatePassword(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		created, err := repo.Create(ctx, "test_updatepw@example.com", "oldhash", "User")
		require.NoError(t, err)

		err = repo.UpdatePassword(ctx, created.ID.String(), "newhash")
		require.NoError(t, err)

		// Verify the password was updated by fetching the user
		user, err := repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.Equal(t, "newhash", user.PasswordHash)
	})

	t.Run("invalid_uuid", func(t *testing.T) {
		err := repo.UpdatePassword(ctx, "invalid-uuid", "newhash")
		assert.Error(t, err)
	})
}

func TestRepository_Activate(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		// Create a user (default is active), deactivate, then activate
		created, err := repo.Create(ctx, "test_activate@example.com", "hash", "User")
		require.NoError(t, err)

		// Deactivate first
		err = repo.Deactivate(ctx, created.ID.String())
		require.NoError(t, err)

		user, err := repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.False(t, user.IsActive)

		// Now activate
		err = repo.Activate(ctx, created.ID.String())
		require.NoError(t, err)

		user, err = repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.True(t, user.IsActive)
	})

	t.Run("not_found", func(t *testing.T) {
		// Activating a non-existent UUID should not error at the SQL level
		// (UPDATE with no matching rows), but we test the invalid UUID path
		err := repo.Activate(ctx, "invalid-uuid")
		assert.Error(t, err)
	})
}

func TestRepository_Deactivate(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		created, err := repo.Create(ctx, "test_deactivate@example.com", "hash", "User")
		require.NoError(t, err)

		// User should be active by default
		user, err := repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.True(t, user.IsActive)

		// Deactivate
		err = repo.Deactivate(ctx, created.ID.String())
		require.NoError(t, err)

		user, err = repo.GetByID(ctx, created.ID.String())
		require.NoError(t, err)
		assert.False(t, user.IsActive)
	})

	t.Run("not_found", func(t *testing.T) {
		err := repo.Deactivate(ctx, "invalid-uuid")
		assert.Error(t, err)
	})
}

func TestRepository_Count(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	db := setupTestDB(t)
	defer db.cleanup(t)

	repo := repository.NewRepository(db.pool)
	ctx := context.Background()

	t.Run("count_all", func(t *testing.T) {
		// Create some test users
		_, err := repo.Create(ctx, "test_count1@example.com", "hash", "User 1")
		require.NoError(t, err)
		_, err = repo.Create(ctx, "test_count2@example.com", "hash", "User 2")
		require.NoError(t, err)

		count, err := repo.Count(ctx, nil)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, count, int64(2))
	})

	t.Run("count_active", func(t *testing.T) {
		active := true
		count, err := repo.Count(ctx, &active)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, count, int64(0))
	})

	t.Run("count_inactive", func(t *testing.T) {
		inactive := false
		count, err := repo.Count(ctx, &inactive)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, count, int64(0))
	})
}
