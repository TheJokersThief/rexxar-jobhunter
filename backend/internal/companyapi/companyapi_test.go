package companyapi_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1/companyv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// board serves every token with two postings, except the named failures.
type board struct {
	mu    sync.Mutex
	paths []string
}

func (b *board) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.paths = append(b.paths, r.URL.EscapedPath())
	switch r.URL.Path {
	case "/v1/boards/many/jobs":
		_, _ = w.Write([]byte(`{"jobs":[{"id":1,"title":"One"},{"id":2,"title":" "},{"id":3,"title":"Two"},` +
			`{"id":4,"title":"Three"},{"id":5,"title":"Four"},{"id":6,"title":"Five"},{"id":7,"title":"Six"}],"meta":{"total":7}}`))
	case "/v1/boards/missing/jobs":
		http.NotFound(w, r)
	case "/v1/boards/broken/jobs":
		http.Error(w, "boom", http.StatusInternalServerError)
	case "/v1/boards/busy/jobs":
		w.WriteHeader(http.StatusTooManyRequests)
	case "/v1/companies/nobody/postings":
		_, _ = w.Write([]byte(`{"totalFound":0,"content":[]}`))
	default:
		if strings.HasPrefix(r.URL.Path, "/api/v1/widget/") {
			_, _ = w.Write([]byte(`{"jobs":[{"shortcode":"A"},{"shortcode":"B"}]}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/companies/") {
			_, _ = w.Write([]byte(`{"totalFound":2,"content":[{"id":"1"},{"id":"2"}]}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/xml") {
			_, _ = w.Write([]byte(`<workzag-jobs>` +
				`<position><id>1</id><jobDescriptions><jobDescription><value>a</value></jobDescription></jobDescriptions></position>` +
				`<position><id>2</id><jobDescriptions><jobDescription><value>b</value></jobDescription></jobDescriptions></position>` +
				`</workzag-jobs>`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v0/postings/") {
			_, _ = w.Write([]byte(`[{"id":"1"},{"id":"2"}]`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/posting-api/") {
			_, _ = w.Write([]byte(`{"jobs":[{"id":"1"},{"id":"2"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"jobs":[{"id":1},{"id":2}],"meta":{"total":2}}`))
	}
}

func (b *board) requests() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.paths...)
}

func setup(t *testing.T) (companyv1connect.CompanyServiceClient, *store.Store, *board) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	b := &board{}
	boardServer := httptest.NewServer(b)
	t.Cleanup(boardServer.Close)

	mux := http.NewServeMux()
	mux.Handle(companyapi.Handler(db, &ats.Client{
		BaseURL: boardServer.URL, LeverURL: boardServer.URL, LeverEUURL: boardServer.URL, AshbyURL: boardServer.URL,
		PersonioURL: boardServer.URL + "/{slug}", WorkableURL: boardServer.URL, SmartRecruitersURL: boardServer.URL,
	}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return companyv1connect.NewCompanyServiceClient(server.Client(), server.URL), db, b
}

func add(t *testing.T, c companyv1connect.CompanyServiceClient, url, name string) (*companyv1.AddCompanyResponse, error) {
	t.Helper()
	res, err := c.AddCompany(t.Context(), connect.NewRequest(&companyv1.AddCompanyRequest{Url: url, Name: name}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func companies(t *testing.T, c companyv1connect.CompanyServiceClient) []*companyv1.Company {
	t.Helper()
	res, err := c.ListCompanies(t.Context(), connect.NewRequest(&companyv1.ListCompaniesRequest{}))
	if err != nil {
		t.Fatalf("ListCompanies: %v", err)
	}
	return res.Msg.GetCompanies()
}

func TestAddCompanyAcceptsBoardURLs(t *testing.T) {
	urls := []string{
		"https://boards.greenhouse.io/acme",
		"https://boards.greenhouse.io/acme/",
		"https://job-boards.greenhouse.io/acme",
		"https://job-boards.greenhouse.io/acme/?gh_src=x#top",
		"https://boards-api.greenhouse.io/v1/boards/acme",
		"https://boards-api.greenhouse.io/v1/boards/acme/",
		"https://boards-api.greenhouse.io/v1/boards/acme/jobs",
		"https://boards-api.greenhouse.io/v1/boards/acme/jobs/?content=true",
		"  https://boards.greenhouse.io/acme\n",
	}
	for _, url := range urls {
		t.Run(url, func(t *testing.T) {
			client, _, b := setup(t)
			res, err := add(t, client, url, "")
			if err != nil {
				t.Fatalf("AddCompany: %v", err)
			}
			got := res.GetCompany()
			if got.GetSlug() != "acme" || got.GetName() != "acme" || !got.GetEnabled() ||
				got.GetAtsKind() != companyv1.AtsKind_ATS_KIND_GREENHOUSE || got.GetId() == 0 {
				t.Errorf("company = %v", got)
			}
			if res.GetPostingsFound() != 2 {
				t.Errorf("postings found = %d, want 2", res.GetPostingsFound())
			}
			if paths := b.requests(); len(paths) != 1 || paths[0] != "/v1/boards/acme/jobs" {
				t.Errorf("board requests = %q", paths)
			}
		})
	}
}

func TestAddCompanyAcceptsLeverAndAshbyURLs(t *testing.T) {
	const lever, ashby = companyv1.AtsKind_ATS_KIND_LEVER, companyv1.AtsKind_ATS_KIND_ASHBY
	tests := []struct {
		url, slug, name, path string
		kind                  companyv1.AtsKind
	}{
		{"https://jobs.lever.co/acme", "acme", "acme", "/v0/postings/acme", lever},
		{"https://jobs.lever.co/Acme/?lever-source=x", "Acme", "Acme", "/v0/postings/Acme", lever},
		{"https://api.lever.co/v0/postings/acme?mode=json", "acme", "acme", "/v0/postings/acme", lever},
		{"https://jobs.eu.lever.co/acme", "eu:acme", "acme", "/v0/postings/acme", lever},
		{"https://api.eu.lever.co/v0/postings/acme/", "eu:acme", "acme", "/v0/postings/acme", lever},
		{"https://jobs.ashbyhq.com/Acme", "acme", "Acme", "/posting-api/job-board/acme", ashby},
		{"https://jobs.ashbyhq.com/Acme%20Labs/", "acme labs", "Acme Labs", "/posting-api/job-board/acme%20labs", ashby},
		{"https://jobs.ashbyhq.com/acme.io", "acme.io", "acme.io", "/posting-api/job-board/acme.io", ashby},
		{"https://api.ashbyhq.com/posting-api/job-board/acme?includeCompensation=true", "acme", "acme", "/posting-api/job-board/acme", ashby},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			client, _, b := setup(t)
			res, err := add(t, client, tt.url, "")
			if err != nil {
				t.Fatalf("AddCompany: %v", err)
			}
			got := res.GetCompany()
			if got.GetSlug() != tt.slug || got.GetName() != tt.name || got.GetAtsKind() != tt.kind {
				t.Errorf("company = %v", got)
			}
			if paths := b.requests(); len(paths) != 1 || paths[0] != tt.path {
				t.Errorf("board requests = %q, want %q", paths, tt.path)
			}
		})
	}
}

func TestAddCompanyAcceptsPersonio(t *testing.T) {
	const kind = companyv1.AtsKind_ATS_KIND_PERSONIO
	for _, in := range []*companyv1.AddCompanyRequest{
		{Url: "https://acme-gmbh.jobs.personio.de"},
		{Url: "https://Acme-GmbH.jobs.personio.com/"},
		{Url: "https://acme-gmbh.jobs.personio.de/xml?language=de"},
		{AtsKind: kind, Slug: " Acme-GmbH "},
	} {
		client, _, b := setup(t)
		res, err := client.AddCompany(t.Context(), connect.NewRequest(in))
		if err != nil {
			t.Fatalf("AddCompany(%v): %v", in, err)
		}
		got := res.Msg.GetCompany()
		if got.GetSlug() != "acme-gmbh" || got.GetName() != "acme-gmbh" || got.GetAtsKind() != kind {
			t.Errorf("company = %v", got)
		}
		if paths := b.requests(); len(paths) != 1 || paths[0] != "/acme-gmbh/xml" {
			t.Errorf("board requests = %q", paths)
		}
	}
}

func TestAddCompanyAcceptsMoreBoards(t *testing.T) {
	const (
		workable = companyv1.AtsKind_ATS_KIND_WORKABLE
		smart    = companyv1.AtsKind_ATS_KIND_SMARTRECRUITERS
	)
	for _, tt := range []struct {
		in         *companyv1.AddCompanyRequest
		kind       companyv1.AtsKind
		slug, name string
	}{
		{&companyv1.AddCompanyRequest{Url: "https://apply.workable.com/Acme-1/"}, workable, "acme-1", "acme-1"},
		{&companyv1.AddCompanyRequest{Url: "https://apply.workable.com/api/v1/widget/accounts/acme"}, workable, "acme", "acme"},
		{&companyv1.AddCompanyRequest{AtsKind: workable, Slug: "Acme"}, workable, "acme", "acme"},
		{&companyv1.AddCompanyRequest{Url: "https://jobs.smartrecruiters.com/Acme1"}, smart, "acme1", "acme1"},
		{&companyv1.AddCompanyRequest{Url: "https://careers.smartrecruiters.com/acme"}, smart, "acme", "acme"},
		{&companyv1.AddCompanyRequest{Url: "https://api.smartrecruiters.com/v1/companies/acme/postings"}, smart, "acme", "acme"},
	} {
		client, _, _ := setup(t)
		res, err := client.AddCompany(t.Context(), connect.NewRequest(tt.in))
		if err != nil {
			t.Fatalf("AddCompany(%v): %v", tt.in, err)
		}
		got := res.Msg.GetCompany()
		if got.GetSlug() != tt.slug || got.GetName() != tt.name || got.GetAtsKind() != tt.kind || res.Msg.GetPostingsFound() != 2 {
			t.Errorf("%v: company = %v", tt.in, got)
		}
	}
}

func TestAddCompanyRefusesAnEmptySmartRecruitersBoard(t *testing.T) {
	client, _, _ := setup(t)
	_, err := client.AddCompany(t.Context(), connect.NewRequest(&companyv1.AddCompanyRequest{
		Url: "https://jobs.smartrecruiters.com/nobody",
	}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("err = %v", err)
	}
}

func TestAddCompanyRejectsURLs(t *testing.T) {
	urls := []string{
		"",
		"acme",
		"boards.greenhouse.io/acme",
		"http://boards.greenhouse.io/acme",
		"ftp://boards.greenhouse.io/acme",
		"https://boards.greenhouse.io",
		"https://boards.greenhouse.io/",
		"https://boards.greenhouse.io@evil.com/x",
		"https://user:pass@boards.greenhouse.io/acme",
		"https://boards.greenhouse.io.evil.com/acme",
		"https://evilboards.greenhouse.io/acme",
		"https://boards.greenhouse.io./acme",
		"https://boards.greenhouse.io:8443/acme",
		"https://boards.greenhouse.io/..",
		"https://boards.greenhouse.io/.",
		"https://boards.greenhouse.io/%2e%2e",
		"https://boards.greenhouse.io/acme%2F..%2Fx",
		"https://boards.greenhouse.io/acme/../other",
		"https://boards.greenhouse.io//acme",
		"https://boards.greenhouse.io/acme%3Fx=1",
		"https://boards.greenhouse.io/acme/jobs/123",
		"https://boards-api.greenhouse.io/acme",
		"https://boards-api.greenhouse.io/v1/boards/",
		"https://boards-api.greenhouse.io/v1/boards/../jobs",
		"https://boards-api.greenhouse.io/v2/boards/acme",
		"https://boards-api.greenhouse.io/v1/boards/acme/departments",
		"http://jobs.lever.co/acme",
		"https://jobs.lever.co",
		"https://jobs.lever.co/..",
		"https://jobs.lever.co/%61cme",
		"https://jobs.lever.co/acme/11111111-aaaa",
		"https://jobs.lever.co.evil.com/acme",
		"https://jobs.us.lever.co/acme",
		"https://api.lever.co/acme",
		"https://api.lever.co/v0/postings/",
		"https://api.lever.co/v1/postings/acme",
		"https://jobs.ashbyhq.com",
		"https://jobs.ashbyhq.com/..",
		"https://jobs.ashbyhq.com/%2e%2e",
		"https://jobs.ashbyhq.com/.acme",
		"https://jobs.ashbyhq.com/acme.",
		"https://jobs.ashbyhq.com/a..b",
		"https://jobs.ashbyhq.com/%20acme",
		"https://jobs.ashbyhq.com/acme%2Fx",
		"https://jobs.ashbyhq.com/acme%252Fx",
		"https://jobs.ashbyhq.com/acme%3Fx",
		"https://jobs.ashbyhq.com/acme/123",
		"https://jobs.ashbyhq.com@evil.com/acme",
		"https://api.ashbyhq.com/acme",
		"https://api.ashbyhq.com/posting-api/job-board/../acme",
		"https://jobs.personio.de",
		"https://.jobs.personio.de",
		"https://a.b.jobs.personio.de",
		"https://a_b.jobs.personio.de",
		"https://-a.jobs.personio.de",
		"https://acme.jobs.personio.de.evil.com",
		"https://acme.jobs.personio.de:8443",
		"https://acme.jobs.personio.de@evil.com",
		"https://evil.com%2f.jobs.personio.de",
		"http://acme.jobs.personio.de",
		"https://acme.jobs.personio.de/job/1",
		"https://acme.jobs.personio.at",
		"https://apply.workable.com",
		"https://apply.workable.com/a/b",
		"https://apply.workable.com/..",
		"https://jobs.smartrecruiters.com/a.b",
		"https://jobs.smartrecruiters.com/acme/744000166420699",
		"https://127.0.0.1/acme",
		"https://boards.greenhouse.io/%zz",
	}
	client, _, b := setup(t)
	for _, url := range urls {
		t.Run(url, func(t *testing.T) {
			_, err := add(t, client, url, "")
			if code := connect.CodeOf(err); code != connect.CodeInvalidArgument {
				t.Errorf("code = %v (%v), want invalid_argument", code, err)
			}
		})
	}
	if paths := b.requests(); len(paths) != 0 {
		t.Errorf("board requests = %q, want none", paths)
	}
	if got := companies(t, client); len(got) != 0 {
		t.Errorf("companies = %v, want none", got)
	}
}

func TestAddCompanyErrors(t *testing.T) {
	tests := []struct {
		slug string
		want connect.Code
	}{
		{"missing", connect.CodeNotFound},
		{"broken", connect.CodeFailedPrecondition},
		{"busy", connect.CodeFailedPrecondition},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			client, db, _ := setup(t)
			_, err := add(t, client, "https://boards.greenhouse.io/"+tt.slug, "")
			if code := connect.CodeOf(err); code != tt.want {
				t.Errorf("code = %v (%v), want %v", code, err, tt.want)
			}
			if got := companies(t, client); len(got) != 0 {
				t.Errorf("companies = %v, want none", got)
			}
			_, err = db.ClaimWorkItem(t.Context(), []string{"poll"}, time.Now(), time.Minute)
			if err == nil {
				t.Error("a poll was queued")
			}
		})
	}
}

func TestAddCompanyDuplicateAndName(t *testing.T) {
	client, db, _ := setup(t)
	res, err := add(t, client, "https://boards.greenhouse.io/acme", "  Acme Corp  ")
	if err != nil {
		t.Fatalf("AddCompany: %v", err)
	}
	if got := res.GetCompany().GetName(); got != "Acme Corp" {
		t.Errorf("name = %q", got)
	}
	_, err = add(t, client, "https://job-boards.greenhouse.io/acme", "Again")
	if code := connect.CodeOf(err); code != connect.CodeAlreadyExists {
		t.Errorf("code = %v (%v), want already_exists", code, err)
	}

	item, err := db.ClaimWorkItem(t.Context(), []string{"poll"}, time.Now(), time.Minute)
	if err != nil {
		t.Fatalf("no poll queued: %v", err)
	}
	if item.Payload != `{"company_id":1}` {
		t.Errorf("payload = %s", item.Payload)
	}
	// The key is the scheduler's, so the two never queue the same poll twice.
	id, err := db.Enqueue(t.Context(), "poll", item.Payload, "poll:1", time.Now(), time.Now())
	if err != nil || id != 0 {
		t.Errorf("second enqueue = %d, %v, want a duplicate", id, err)
	}
}

func TestSetCompanyEnabled(t *testing.T) {
	client, _, _ := setup(t)
	res, err := add(t, client, "https://boards.greenhouse.io/acme", "")
	if err != nil {
		t.Fatalf("AddCompany: %v", err)
	}
	id := res.GetCompany().GetId()

	for _, enabled := range []bool{false, true} {
		got, err := client.SetCompanyEnabled(t.Context(), connect.NewRequest(&companyv1.SetCompanyEnabledRequest{Id: id, Enabled: enabled}))
		if err != nil {
			t.Fatalf("SetCompanyEnabled: %v", err)
		}
		if got.Msg.GetCompany().GetEnabled() != enabled || companies(t, client)[0].GetEnabled() != enabled {
			t.Errorf("enabled is not %t", enabled)
		}
	}

	_, err = client.SetCompanyEnabled(t.Context(), connect.NewRequest(&companyv1.SetCompanyEnabledRequest{Id: 999}))
	if code := connect.CodeOf(err); code != connect.CodeNotFound {
		t.Errorf("code = %v (%v), want not_found", code, err)
	}
}

// A web page can send these to another origin without a preflight request, so
// none of them may reach the service.
func TestAddCompanyRefusesSimpleCrossOriginRequests(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	path, handler := companyapi.Handler(db, &ats.Client{})

	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data"} {
		req := httptest.NewRequest(http.MethodPost, path+"AddCompany",
			strings.NewReader(`{"url":"https://boards.greenhouse.io/acme"}`))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusUnsupportedMediaType {
			t.Errorf("content type %q: status = %d, want 415", contentType, res.Code)
		}
	}
}

func TestSetCompanyMaturityAndPollStatus(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	c, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(companyapi.Handler(db, &ats.Client{}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := companyv1connect.NewCompanyServiceClient(server.Client(), server.URL)
	set := func(id int64, maturity string) (*companyv1.Company, error) {
		res, err := client.SetCompanyMaturity(t.Context(),
			connect.NewRequest(&companyv1.SetCompanyMaturityRequest{Id: id, Maturity: maturity}))
		if err != nil {
			return nil, err
		}
		return res.Msg.GetCompany(), nil
	}

	got, err := set(c.ID, "scale-up")
	if err != nil || got.GetMaturity() != "scale-up" || got.GetPollStatus() != nil {
		t.Fatalf("company = %v, %v", got, err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := db.RecordPoll(t.Context(), c.ID, at, 7, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordPoll(t.Context(), c.ID, at.Add(time.Hour), 0, "down"); err != nil {
		t.Fatal(err)
	}
	list, err := client.ListCompanies(t.Context(), connect.NewRequest(&companyv1.ListCompaniesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	st := list.Msg.GetCompanies()[0].GetPollStatus()
	if st.GetLastError() != "down" || st.GetConsecutiveFailures() != 1 || st.GetLastJobCount() != 7 ||
		!st.GetLastSuccessTime().AsTime().Equal(at) || !st.GetLastPollTime().AsTime().Equal(at.Add(time.Hour)) {
		t.Errorf("status = %v", st)
	}

	for _, tc := range []struct {
		id       int64
		maturity string
		code     connect.Code
	}{
		{0, "startup", connect.CodeInvalidArgument},
		{99, "startup", connect.CodeNotFound},
		{c.ID, "ancient", connect.CodeInvalidArgument},
	} {
		if _, err := set(tc.id, tc.maturity); connect.CodeOf(err) != tc.code {
			t.Errorf("%v: %v", tc, err)
		}
	}
}

func preview(t *testing.T, c companyv1connect.CompanyServiceClient, req *companyv1.PreviewCompanyRequest) (*companyv1.PreviewCompanyResponse, error) {
	t.Helper()
	res, err := c.PreviewCompany(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func TestPreviewCompanyCreatesNothing(t *testing.T) {
	client, db, _ := setup(t)
	req := &companyv1.PreviewCompanyRequest{Url: "https://jobs.eu.lever.co/acme"}
	res, err := preview(t, client, req)
	if err != nil {
		t.Fatalf("PreviewCompany: %v", err)
	}
	if res.GetAtsKind() != companyv1.AtsKind_ATS_KIND_LEVER || res.GetSlug() != "eu:acme" ||
		res.GetPostingsFound() != 2 || res.GetAlreadyExists() {
		t.Errorf("preview = %v", res)
	}
	if got := companies(t, client); len(got) != 0 {
		t.Errorf("companies = %v, want none", got)
	}
	if _, err := db.ClaimWorkItem(t.Context(), []string{"poll"}, time.Now(), time.Minute); err == nil {
		t.Error("a poll was queued")
	}
	if _, err := add(t, client, req.GetUrl(), ""); err != nil {
		t.Fatalf("AddCompany: %v", err)
	}
	if res, err = preview(t, client, req); err != nil || !res.GetAlreadyExists() {
		t.Errorf("preview = %v, %v, want already_exists", res, err)
	}
}

func TestPreviewCompanyGivesUpToFiveTitles(t *testing.T) {
	client, _, _ := setup(t)
	res, err := preview(t, client, &companyv1.PreviewCompanyRequest{Url: "https://boards.greenhouse.io/many"})
	if err != nil {
		t.Fatalf("PreviewCompany: %v", err)
	}
	want := []string{"One", "Two", "Three", "Four", "Five"}
	if res.GetPostingsFound() != 7 || !slices.Equal(res.GetTitles(), want) {
		t.Errorf("preview = %v, want titles %q", res, want)
	}
}

func TestCompanyByKindAndSlug(t *testing.T) {
	tests := []struct {
		kind       companyv1.AtsKind
		slug, want string
	}{
		{companyv1.AtsKind_ATS_KIND_GREENHOUSE, " acme ", "acme"},
		{companyv1.AtsKind_ATS_KIND_LEVER, "eu:acme", "eu:acme"},
		{companyv1.AtsKind_ATS_KIND_ASHBY, "Acme Inc", "acme inc"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			client, _, _ := setup(t)
			res, err := preview(t, client, &companyv1.PreviewCompanyRequest{AtsKind: tt.kind, Slug: tt.slug})
			if err != nil || res.GetSlug() != tt.want {
				t.Fatalf("preview = %v, %v", res, err)
			}
			added, err := client.AddCompany(t.Context(), connect.NewRequest(
				&companyv1.AddCompanyRequest{AtsKind: tt.kind, Slug: tt.slug}))
			if err != nil || added.Msg.GetCompany().GetSlug() != tt.want {
				t.Fatalf("AddCompany = %v, %v", added, err)
			}
		})
	}
}

func TestCompanyByKindAndSlugRejects(t *testing.T) {
	greenhouse := companyv1.AtsKind_ATS_KIND_GREENHOUSE
	tests := []*companyv1.PreviewCompanyRequest{
		{AtsKind: greenhouse},
		{Slug: "acme"},
		{AtsKind: 99, Slug: "acme"},
		{AtsKind: greenhouse, Slug: ".."},
		{AtsKind: greenhouse, Slug: "acme/x"},
		{AtsKind: greenhouse, Slug: "evil.com"},
		{AtsKind: greenhouse, Slug: "eu:acme"},
		{AtsKind: companyv1.AtsKind_ATS_KIND_LEVER, Slug: "eu:"},
		{AtsKind: companyv1.AtsKind_ATS_KIND_ASHBY, Slug: "a..b"},
		{AtsKind: greenhouse, Slug: "acme", Url: "https://boards.greenhouse.io/acme"},
	}
	client, _, b := setup(t)
	for _, req := range tests {
		if _, err := preview(t, client, req); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("preview(%v) = %v, want invalid_argument", req, err)
		}
		_, err := client.AddCompany(t.Context(), connect.NewRequest(
			&companyv1.AddCompanyRequest{AtsKind: req.GetAtsKind(), Slug: req.GetSlug(), Url: req.GetUrl()}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("add(%v) = %v, want invalid_argument", req, err)
		}
	}
	if paths := b.requests(); len(paths) != 0 {
		t.Errorf("board requests = %q, want none", paths)
	}
}

// careersSite answers each request of a careers site from a map of paths. A
// path that it does not have is not found.
type careersSite struct {
	pages  map[string]string
	status map[string]int
}

func (s careersSite) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	body, ok := s.pages[r.URL.Path]
	switch {
	case s.status[r.URL.Path] != 0:
		w.WriteHeader(s.status[r.URL.Path])
	case ok:
		_, _ = w.WriteString(body)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	return w.Result(), nil
}

const (
	jobPage = `<script type="application/ld+json">{"@type":"JobPosting","title":"Data Engineer",` +
		`"description":"<p>x</p>"}</script>`
	jobSitemap = `<urlset><url><loc>https://careers.acme.com/job/R1/Data-Engineer</loc></url></urlset>`
)

func setupCareers(t *testing.T, site careersSite) companyv1connect.CompanyServiceClient {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	mux.Handle(companyapi.Handler(db, &ats.Client{CareerSiteTransport: site}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return companyv1connect.NewCompanyServiceClient(server.Client(), server.URL)
}

func TestParseCareersURL(t *testing.T) {
	for _, tt := range []struct {
		in         *companyv1.AddCompanyRequest
		slug, name string
	}{
		{&companyv1.AddCompanyRequest{Url: "https://Careers.Acme.com/sitemap.xml"}, "careers.acme.com/sitemap.xml", "acme"},
		{&companyv1.AddCompanyRequest{Url: "https://jobs.acme.com/us/en/sitemap.xml"}, "jobs.acme.com/us/en/sitemap.xml", "acme"},
		{&companyv1.AddCompanyRequest{Url: "https://www.acme.io/Sitemap.xml"}, "www.acme.io/Sitemap.xml", "acme"},
		{
			&companyv1.AddCompanyRequest{AtsKind: companyv1.AtsKind_ATS_KIND_CAREERS, Slug: " Careers.Acme.com/sitemap.xml "},
			"careers.acme.com/sitemap.xml", "acme",
		},
	} {
		host, path, _ := strings.Cut(tt.slug, "/")
		client := setupCareers(t, careersSite{pages: map[string]string{
			"/" + path:              strings.ReplaceAll(jobSitemap, "careers.acme.com", host),
			"/job/R1/Data-Engineer": jobPage,
		}})
		res, err := client.AddCompany(t.Context(), connect.NewRequest(tt.in))
		if err != nil {
			t.Fatalf("AddCompany(%v): %v", tt.in, err)
		}
		got := res.Msg.GetCompany()
		if got.GetSlug() != tt.slug || got.GetName() != tt.name || got.GetAtsKind() != companyv1.AtsKind_ATS_KIND_CAREERS {
			t.Errorf("%v: company = %v", tt.in, got)
		}
	}
}

func TestWorkdayURLExplains(t *testing.T) {
	const want = "the server cannot read a Workday address, because Workday blocks automated access. " +
		"Give the sitemap address of the company's own careers site instead, such as https://careers.acme.com/sitemap.xml"
	for _, in := range []*companyv1.AddCompanyRequest{
		{Url: "https://acme.wd5.myworkdayjobs.com/en-US/External"},
		{Url: "https://acme.wd5.myworkdayjobs.com/en-US/jobs"},
		{Url: "https://Acme.wd1.MyWorkdayJobs.com/sitemap.xml"},
		{Url: "https://wd3.myworkdaysite.com/recruiting/acme/External"},
		{AtsKind: companyv1.AtsKind_ATS_KIND_CAREERS, Slug: "acme.wd5.myworkdayjobs.com/sitemap.xml"},
		{AtsKind: companyv1.AtsKind_ATS_KIND_TEAMTAILOR, Slug: "Acme.wd5.myworkdayjobs.com"},
	} {
		client := setupCareers(t, careersSite{})
		_, err := client.AddCompany(t.Context(), connect.NewRequest(in))
		if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("AddCompany(%v): %v", in, err)
		}
	}
}

func TestCareersURLRejected(t *testing.T) {
	client := setupCareers(t, careersSite{})
	for _, url := range []string{
		"http://careers.acme.com/sitemap.xml",
		"https://careers.acme.com/sitemap.xml?page=1",
		"https://careers.acme.com:8443/sitemap.xml",
		"https://user@careers.acme.com/sitemap.xml",
		"https://10.0.0.1/sitemap.xml",
		"https://boards.greenhouse.io/sitemap.xml",
	} {
		_, err := add(t, client, url, "")
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestAddCareersCompany(t *testing.T) {
	const sitemap, job = "/sitemap.xml", "/job/R1/Data-Engineer"
	for name, tt := range map[string]struct {
		site    careersSite
		code    connect.Code
		message string
	}{
		"success": {site: careersSite{pages: map[string]string{sitemap: jobSitemap, job: jobPage}}},
		"no job pages": {
			careersSite{pages: map[string]string{sitemap: `<urlset></urlset>`}},
			connect.CodeNotFound, "no job pages in this sitemap",
		},
		"pages without data": {
			careersSite{pages: map[string]string{sitemap: jobSitemap, job: `<p>hi</p>`}},
			connect.CodeFailedPrecondition, "the job pages have no job data that can be read",
		},
		"sitemap refused": {
			careersSite{status: map[string]int{sitemap: http.StatusForbidden}},
			connect.CodeFailedPrecondition, "the site does not allow automated access",
		},
		"job page refused": {
			careersSite{pages: map[string]string{sitemap: jobSitemap}, status: map[string]int{job: http.StatusForbidden}},
			connect.CodeFailedPrecondition, "the site does not allow automated access",
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := setupCareers(t, tt.site)
			res, err := add(t, client, "https://careers.acme.com/sitemap.xml", "")
			if tt.code == 0 {
				if err != nil || res.GetPostingsFound() != 1 {
					t.Fatalf("AddCompany = %v, %v", res, err)
				}
				return
			}
			if connect.CodeOf(err) != tt.code || !strings.HasSuffix(err.Error(), tt.message) {
				t.Errorf("err = %v, want %v %q", err, tt.code, tt.message)
			}
			if got := companies(t, client); len(got) != 0 {
				t.Errorf("companies = %v, want none", got)
			}
		})
	}
}
