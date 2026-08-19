package projects_test

import (
	"context"
	"testing"

	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/memory"
)

// A fork says where it came from by naming it, and an account that has not
// chosen a username yet still owns projects other people can fork. The name is
// what a reader gets; who it belongs to is left for the page to word.
func TestForkNamesItsSourceEvenWithoutAUsername(t *testing.T) {
	dataStore := memory.New()
	service, err := projects.NewService(dataStore, nil)
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	ctx := context.Background()

	hash := "hash"
	author, err := dataStore.CreateUser(ctx, store.NewUser{
		Email: ptr("author@example.com"), PasswordHash: &hash, DisplayName: "Author",
	})
	if err != nil {
		t.Fatalf("create author: %v", err)
	}
	forker, err := dataStore.CreateUser(ctx, store.NewUser{
		Username: ptr("forker"), Email: ptr("forker@example.com"),
		PasswordHash: &hash, DisplayName: "Forker",
	})
	if err != nil {
		t.Fatalf("create forker: %v", err)
	}

	public := store.VisibilityPublic
	source, err := service.Create(ctx, author.ID, projects.CreateInput{
		Name:       "Community WHM",
		Visibility: &public,
		Framework:  store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if source.Source != nil {
		t.Errorf("source = %v, want none on a project nobody forked", source.Source)
	}

	fork, err := service.Fork(ctx, forker.ID, source.ID, nil)
	if err != nil {
		t.Fatalf("fork: %v", err)
	}
	if fork.Source == nil {
		t.Fatal("the fork does not say where it came from")
	}
	if fork.Source.ID != source.ID || fork.Source.Name != "Community WHM" {
		t.Errorf("source = %+v, want the project it was forked from", fork.Source)
	}
	if fork.Source.Owner.ID != author.ID {
		t.Errorf("source owner = %v, want %v", fork.Source.Owner.ID, author.ID)
	}
	if fork.Source.Owner.Username != nil {
		t.Errorf("source owner username = %v, want none", fork.Source.Owner.Username)
	}

	// And it survives being read back rather than only being right in the
	// answer to the fork itself.
	read, err := service.Get(ctx, forker.ID, fork.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if read.Source == nil || read.Source.Name != "Community WHM" {
		t.Errorf("source when read back = %+v", read.Source)
	}

	// A deleted source leaves the fork in place with nothing to point at.
	if err := service.Delete(ctx, author.ID, source.ID); err != nil {
		t.Fatalf("delete source: %v", err)
	}
	read, err = service.Get(ctx, forker.ID, fork.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if read.Source != nil {
		t.Errorf("source after the original was deleted = %+v, want none", read.Source)
	}
}

func ptr(s string) *string { return &s }
