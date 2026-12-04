package services

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-microservice/models"
)

func TestUserServiceCRUD(t *testing.T) {
	service := NewUserService()
	first := service.Create(models.User{Name: "Ivan", Email: "ivan@example.com"})
	second := service.Create(models.User{Name: "Maria", Email: "maria@example.com"})

	assert.Equal(t, 1, first.ID)
	assert.Equal(t, 2, second.ID)
	assert.Len(t, service.List(), 2)

	stored, err := service.Get(first.ID)
	require.NoError(t, err)
	assert.Equal(t, first, stored)

	updated, err := service.Update(first.ID, models.User{Name: "Ivan Petrov", Email: "petrov@example.com"})
	require.NoError(t, err)
	assert.Equal(t, first.ID, updated.ID)
	assert.Equal(t, "Ivan Petrov", updated.Name)

	require.NoError(t, service.Delete(first.ID))
	_, err = service.Get(first.ID)
	assert.ErrorIs(t, err, ErrUserNotFound)
	assert.ErrorIs(t, service.Delete(first.ID), ErrUserNotFound)
}

func TestUserServiceConcurrentCreate(t *testing.T) {
	service := NewUserService()
	const count = 100

	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			service.Create(models.User{Name: fmt.Sprintf("User %d", i), Email: "user@example.com"})
		}(i)
	}
	wg.Wait()

	users := service.List()
	require.Len(t, users, count)
	ids := make(map[int]bool, count)
	for _, user := range users {
		assert.False(t, ids[user.ID], "duplicate id %d", user.ID)
		ids[user.ID] = true
	}
}
