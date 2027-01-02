package filer

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/scubadam/scans-ai-filer/internal/ai"
	"github.com/scubadam/scans-ai-filer/internal/notify"
	"github.com/scubadam/scans-ai-filer/internal/storage"
)

type mockStorage struct {
	files          []storage.InboxFile
	filedCalls     int
	encryptedCalls int
	lastMeta       storage.FileMetadata
	lastEncrypted  []byte
}

func (m *mockStorage) Name() string               { return "mock" }
func (m *mockStorage) Init(context.Context) error { return nil }
func (m *mockStorage) ListInbox(context.Context, int) ([]storage.InboxFile, error) {
	return m.files, nil
}
func (m *mockStorage) StillInInbox(context.Context, string) (bool, error) { return true, nil }
func (m *mockStorage) Download(context.Context, string) ([]byte, error)   { return []byte("pdf"), nil }
func (m *mockStorage) EnsureFolderPath(context.Context, string) (string, error) {
	return "dest-folder-1", nil
}
func (m *mockStorage) ResolveUniqueFilename(_ context.Context, _, name string) (string, error) {
	return name, nil
}
func (m *mockStorage) FileDocument(_ context.Context, _, _ string, meta storage.FileMetadata) error {
	m.filedCalls++
	m.lastMeta = meta
	return nil
}
func (m *mockStorage) FileEncryptedDocument(_ context.Context, _, _ string, encryptedBytes []byte, _ string, meta storage.FileMetadata) error {
	m.encryptedCalls++
	m.lastEncrypted = encryptedBytes
	m.lastMeta = meta
	return nil
}

type mockAI struct{}

func (m *mockAI) Name() string { return "mock-ai" }
func (m *mockAI) AnalyzeDocument(_ context.Context, _ ai.DocumentInput) (*ai.FilingMetadata, error) {
	return &ai.FilingMetadata{
		DocumentDate:        "2026-11-19",
		Organization:        "Example Energy",
		DocumentType:        "Utility Bill",
		Category:            "Utilities",
		Subcategory:         "Energy",
		Summary:             "Quarterly Statement",
		SuggestedFilename:   "2026-11-19 - Example Energy - Utility Bill - Quarterly Statement.pdf",
		SuggestedFolderPath: "Utilities/Energy/Example Energy/2026",
		IsTaxonomyMatch:     true,
	}, nil
}

type mockNotifier struct {
	sent int
}

func (m *mockNotifier) Send(_ context.Context, items []notify.FiledItem, _ int) error {
	m.sent += len(items)
	return nil
}

func TestFilerRunAndDryRun(t *testing.T) {
	store := &mockStorage{
		files: []storage.InboxFile{
			{ID: "f1", Name: "scan_2026-11-19.pdf", MimeType: "application/pdf", Size: 100, CreatedTime: time.Now()},
		},
	}
	notifier := &mockNotifier{}
	f := &Filer{Storage: store, AI: &mockAI{}, Notifier: notifier}

	// Dry run should not mutate storage or notify
	res, err := f.Run(context.Background(), Options{ScansFolderName: "Scans", BatchSize: 5, DryRun: true})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	if res.Succeeded != 1 || store.filedCalls != 0 || notifier.sent != 0 {
		t.Fatalf("DryRun mutated state: res=%+v filed=%d sent=%d", res, store.filedCalls, notifier.sent)
	}

	// Real run should file with sanitized metadata (no Details field) and notify
	res, err = f.Run(context.Background(), Options{ScansFolderName: "Scans", BatchSize: 5, DryRun: false})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Succeeded != 1 || store.filedCalls != 1 || notifier.sent != 1 {
		t.Fatalf("unexpected Run result: res=%+v filed=%d sent=%d", res, store.filedCalls, notifier.sent)
	}
	if strings.Contains(store.lastMeta.Description, "Details:") {
		t.Errorf("sanitized description must not include Details line: %s", store.lastMeta.Description)
	}
	if store.lastMeta.Properties["processed_by"] != "scans-ai-filer" {
		t.Errorf("unexpected properties: %+v", store.lastMeta.Properties)
	}
}

func TestNormalizeDateAndSanitizeFolderPath(t *testing.T) {
	if got := normalizeDocumentDate("2026-11-19", "2026-01-01"); got != "2026-11-19" {
		t.Errorf("expected ISO date preserved, got %q", got)
	}
	if got := normalizeDocumentDate("31/10/2018", "2026-01-01"); got != "2018-10-31" {
		t.Errorf("expected UK date coerced to ISO, got %q", got)
	}
	if got := normalizeDocumentDate("13-03-40", "2026-11-19"); got != "2026-11-19" {
		t.Errorf("expected ambiguous 2-digit year to fall back, got %q", got)
	}
	if got := sanitizeFolderPath("Personal/Identification/HMPO/{year}", "2026"); got != "Personal/Identification/HMPO/2026" {
		t.Errorf("expected {year} substituted, got %q", got)
	}
	if got := sanitizeFolderPath("Utilities/Energy/Octopus/YYYY", "2026"); got != "Utilities/Energy/Octopus/2026" {
		t.Errorf("expected YYYY substituted, got %q", got)
	}
	if got := sanitizeFolderPath("", "2026"); got != "Unsorted" {
		t.Errorf("expected empty path -> Unsorted, got %q", got)
	}
}

type recipientMockAI struct {
	metas []*ai.FilingMetadata
	idx   int
}

func (m *recipientMockAI) Name() string { return "mock-recipient-ai" }
func (m *recipientMockAI) AnalyzeDocument(_ context.Context, _ ai.DocumentInput) (*ai.FilingMetadata, error) {
	meta := m.metas[m.idx]
	m.idx++
	return meta, nil
}

type capturingStorage struct {
	mockStorage
	names []string
	descs []string
}

func (c *capturingStorage) FileDocument(_ context.Context, _, _ string, meta storage.FileMetadata) error {
	c.filedCalls++
	c.lastMeta = meta
	c.names = append(c.names, meta.NewName)
	c.descs = append(c.descs, meta.Description)
	return nil
}

func TestFilerPersonDisambiguationAndPrivacy(t *testing.T) {
	store := &capturingStorage{
		mockStorage: mockStorage{
			files: []storage.InboxFile{
				{ID: "f1", Name: "scan1.pdf", MimeType: "application/pdf", Size: 100, CreatedTime: time.Now()},
				{ID: "f2", Name: "scan2.pdf", MimeType: "application/pdf", Size: 100, CreatedTime: time.Now()},
			},
		},
	}
	aiMock := &recipientMockAI{
		metas: []*ai.FilingMetadata{
			{
				DocumentDate:        "2027-01-01",
				Organization:        "Barchester Healthcare Homes Limited",
				DocumentType:        "Invoice",
				Category:            "Healthcare",
				Subcategory:         "Residential Care",
				Summary:             "Monthly Care Fee Invoice",
				Recipient:           "Alice Morris",
				SuggestedFilename:   "2027-01-01 - Barchester Healthcare Homes Limited - Invoice - Monthly Care Fee Invoice.pdf",
				SuggestedFolderPath: "Healthcare/Residential Care/Barchester Healthcare Homes Limited/2027",
				IsTaxonomyMatch:     true,
			},
			{
				DocumentDate:        "2027-01-01",
				Organization:        "Barchester Healthcare Homes Limited",
				DocumentType:        "Invoice",
				Category:            "Healthcare",
				Subcategory:         "Residential Care",
				Summary:             "Monthly Care Fee Invoice",
				Recipient:           "Bob Morris",
				// Simulate AI accidentally embedding full name at end of suggested filename
				SuggestedFilename:   "2027-01-01 - Barchester Healthcare Homes Limited - Invoice - Monthly Care Fee Invoice - Bob Morris.pdf",
				SuggestedFolderPath: "Healthcare/Residential Care/Barchester Healthcare Homes Limited/2027",
				IsTaxonomyMatch:     true,
			},
		},
	}

	f := &Filer{Storage: store, AI: aiMock}
	res, err := f.Run(context.Background(), Options{
		ScansFolderName:    "Scans",
		BatchSize:          5,
		FilenamePersonMode: "initial_surname",
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Succeeded != 2 || len(store.names) != 2 {
		t.Fatalf("expected 2 filed docs, got res=%+v names=%v", res, store.names)
	}
	want0 := "2027-01-01 - Barchester Healthcare Homes Limited - Invoice - Monthly Care Fee Invoice - A Morris.pdf"
	want1 := "2027-01-01 - Barchester Healthcare Homes Limited - Invoice - Monthly Care Fee Invoice - B Morris.pdf"
	if store.names[0] != want0 {
		t.Errorf("doc 0 name = %q, want %q", store.names[0], want0)
	}
	if store.names[1] != want1 {
		t.Errorf("doc 1 name = %q, want %q", store.names[1], want1)
	}
	for i, desc := range store.descs {
		if strings.Contains(desc, "Morris") || strings.Contains(desc, "Alice") || strings.Contains(desc, "Bob") {
			t.Errorf("doc %d description leaked personal name: %s", i, desc)
		}
	}

	// With mode "none", recipient must be ignored
	storeNone := &capturingStorage{
		mockStorage: mockStorage{
			files: []storage.InboxFile{
				{ID: "f3", Name: "scan3.pdf", MimeType: "application/pdf", Size: 100, CreatedTime: time.Now()},
			},
		},
	}
	aiNone := &recipientMockAI{
		metas: []*ai.FilingMetadata{
			{
				DocumentDate:        "2027-01-01",
				Organization:        "Barchester Healthcare Homes Limited",
				DocumentType:        "Invoice",
				Category:            "Healthcare",
				Subcategory:         "Residential Care",
				Summary:             "Monthly Care Fee Invoice",
				Recipient:           "Alice Morris",
				SuggestedFilename:   "2027-01-01 - Barchester Healthcare Homes Limited - Invoice - Monthly Care Fee Invoice.pdf",
				SuggestedFolderPath: "Healthcare/Residential Care/Barchester Healthcare Homes Limited/2027",
				IsTaxonomyMatch:     true,
			},
		},
	}
	fNone := &Filer{Storage: storeNone, AI: aiNone}
	if _, err := fNone.Run(context.Background(), Options{ScansFolderName: "Scans", BatchSize: 5, FilenamePersonMode: "none"}); err != nil {
		t.Fatalf("Run(none) failed: %v", err)
	}
	wantNone := "2027-01-01 - Barchester Healthcare Homes Limited - Invoice - Monthly Care Fee Invoice.pdf"
	if storeNone.names[0] != wantNone {
		t.Errorf("mode none name = %q, want %q", storeNone.names[0], wantNone)
	}
}
