package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestCreateAndGetCompany(t *testing.T) {
	s := openTestStore(t)
	got, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Stripe", ATSKind: store.Greenhouse, Slug: "stripe"})
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	want := store.Company{ID: got.ID, Name: "Stripe", ATSKind: store.Greenhouse, Slug: "stripe", Enabled: true}
	if got.ID == 0 || got != want {
		t.Errorf("CreateCompany = %+v, want %+v", got, want)
	}
	again, err := s.GetCompany(t.Context(), got.ID)
	if err != nil || again != got {
		t.Errorf("GetCompany = %+v, %v; want %+v", again, err, got)
	}
}

func TestDuplicateCompany(t *testing.T) {
	s := openTestStore(t)
	c := store.NewCompany{Name: "Stripe", ATSKind: store.Greenhouse, Slug: "stripe"}
	if _, err := s.CreateCompany(t.Context(), c); err != nil {
		t.Fatalf("first CreateCompany: %v", err)
	}
	if _, err := s.CreateCompany(t.Context(), c); !errors.Is(err, store.ErrDuplicate) {
		t.Errorf("second CreateCompany error = %v, want ErrDuplicate", err)
	}
	// The same slug on another ATS is a different company.
	if _, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Stripe", ATSKind: store.Lever, Slug: "stripe"}); err != nil {
		t.Errorf("same slug on Lever: %v", err)
	}
}

func TestCareersCompany(t *testing.T) {
	s := openTestStore(t)
	c := store.NewCompany{Name: "Acme", ATSKind: store.Careers, Slug: "careers.acme.com/sitemap.xml"}
	if _, err := s.CreateCompany(t.Context(), c); err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
}

func TestInvalidKind(t *testing.T) {
	s := openTestStore(t)
	_, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "X", ATSKind: "workday", Slug: "x"})
	if err == nil {
		t.Fatal("CreateCompany with an unknown kind succeeded, want error")
	}
	if errors.Is(err, store.ErrDuplicate) {
		t.Errorf("error = ErrDuplicate, want a CHECK constraint error")
	}
}

func TestGetCompanyNotFound(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.GetCompany(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetCompany(999) error = %v, want ErrNotFound", err)
	}
}

func TestListCompaniesOrderedByName(t *testing.T) {
	s := openTestStore(t)
	for _, name := range []string{"Zed", "Acme"} {
		if _, err := s.CreateCompany(t.Context(), store.NewCompany{Name: name, ATSKind: store.Ashby, Slug: name}); err != nil {
			t.Fatalf("CreateCompany %s: %v", name, err)
		}
	}
	got, err := s.ListCompanies(t.Context())
	if err != nil {
		t.Fatalf("ListCompanies: %v", err)
	}
	if len(got) != 2 || got[0].Name != "Acme" || got[1].Name != "Zed" {
		t.Errorf("ListCompanies = %+v, want Acme then Zed", got)
	}
}

func TestSetCompanyEnabledAndMaturity(t *testing.T) {
	s := openTestStore(t)
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Stripe", ATSKind: store.Greenhouse, Slug: "stripe"})
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	if err := s.SetCompanyEnabled(t.Context(), c.ID, false); err != nil {
		t.Fatalf("SetCompanyEnabled: %v", err)
	}
	if err := s.SetCompanyMaturity(t.Context(), c.ID, "growth"); err != nil {
		t.Fatalf("SetCompanyMaturity: %v", err)
	}
	got, err := s.GetCompany(t.Context(), c.ID)
	if err != nil {
		t.Fatalf("GetCompany: %v", err)
	}
	if got.Enabled || got.Maturity != "growth" {
		t.Errorf("company = %+v, want disabled with maturity growth", got)
	}
}

func TestSetCompanyMissing(t *testing.T) {
	s := openTestStore(t)
	if err := s.SetCompanyEnabled(t.Context(), 999, true); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetCompanyEnabled(999) error = %v, want ErrNotFound", err)
	}
	if err := s.SetCompanyMaturity(t.Context(), 999, "x"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetCompanyMaturity(999) error = %v, want ErrNotFound", err)
	}
}

func TestSeedCompaniesOnlyFillsAnEmptyList(t *testing.T) {
	s := openTestStore(t)
	list := []store.NewCompany{
		{Name: "One", ATSKind: store.Greenhouse, Slug: "one"},
		{Name: "Two", ATSKind: store.Lever, Slug: "two"},
	}
	for i, want := range []int{2, 0} {
		n, err := s.SeedCompanies(t.Context(), list)
		if err != nil || n != want {
			t.Fatalf("call %d: SeedCompanies = %d, %v, want %d", i, n, err, want)
		}
	}
	got, err := s.ListCompanies(t.Context())
	if err != nil || len(got) != 2 || !got[0].Enabled {
		t.Errorf("ListCompanies = %+v, %v, want two enabled", got, err)
	}
}

func TestSeedCompaniesAddsAllOrNone(t *testing.T) {
	s := openTestStore(t)
	c := store.NewCompany{Name: "One", ATSKind: store.Greenhouse, Slug: "one"}
	if _, err := s.SeedCompanies(t.Context(), []store.NewCompany{c, c}); !errors.Is(err, store.ErrDuplicate) {
		t.Fatalf("SeedCompanies = %v, want ErrDuplicate", err)
	}
	got, err := s.ListCompanies(t.Context())
	if err != nil || len(got) != 0 {
		t.Errorf("ListCompanies = %+v, %v, want none", got, err)
	}
}
