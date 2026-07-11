package provider

import (
	"context"
	"testing"
)

func TestLookupOllama(t *testing.T) {
	p, err := Lookup("ollama", "http://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID() != "ollama" {
		t.Fatalf("id = %q", p.ID())
	}
}

func TestLookupOpenAIStub(t *testing.T) {
	p, err := Lookup("openai", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID() != "openai" {
		t.Fatalf("id = %q", p.ID())
	}
	if err := p.Ping(context.Background()); err == nil {
		t.Fatal("expected stub ping error")
	}
}

func TestLookupUnknown(t *testing.T) {
	_, err := Lookup("nope", "")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLookupDefaultEmpty(t *testing.T) {
	p, err := Lookup("", "http://localhost:11434")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID() != "ollama" {
		t.Fatalf("id = %q", p.ID())
	}
}
