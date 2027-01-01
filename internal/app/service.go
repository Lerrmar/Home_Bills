package app

import (
	"context"
	"errors"
	"github.com/Lerrmar/Home_Bills/internal/analytics"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	"sync"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/storage"
)

type repository interface {
	Backup(context.Context, string) error
	Restore(context.Context, string) (string, error)
	Analytics(context.Context, analytics.Filter) (analytics.Report, error)
	RefreshNotifications(context.Context, time.Time) (domain.NotificationState, error)
	SaveReminderRule(context.Context, domain.ReminderRule, time.Time) error
	ReadNotification(context.Context, string, time.Time) error
	Reset(context.Context) error
	WatchSettings(context.Context) (domain.WatchSettings, error)
	SaveWatchSettings(context.Context, domain.WatchSettings) error
	ImportWatchedDocument(context.Context, string, []byte) (int64, bool, error)
	PendingWatched(context.Context) ([]int64, error)
	WatchedNames(context.Context) (map[string]string, error)
	DeleteArchived(context.Context, string, int64) error
	RetryDraftRouting(context.Context, int64, domain.Recognition, domain.QRAnalysis, string) error
	Preferences(context.Context) (domain.Preferences, error)
	SavePreferences(context.Context, domain.Preferences) error
	Catalog(context.Context) (domain.Catalog, error)
	SaveProperty(context.Context, domain.Property) (int64, error)
	SaveProvider(context.Context, domain.Provider) (int64, error)
	SaveAccount(context.Context, domain.Account) (int64, error)
	ImportDocument(context.Context, string, []byte) (int64, bool, error)
	Documents(context.Context) ([]domain.Document, error)
	DocumentBytes(context.Context, int64) ([]byte, error)
	LinkDocument(context.Context, domain.DocumentLink) error
	SetDocumentActive(context.Context, int64, bool) error
	SaveRecognition(context.Context, int64, domain.Recognition) error
	SaveRecognitionQR(context.Context, int64, domain.Recognition, domain.QRAnalysis) error
	RecognizeAndRoute(context.Context, int64, domain.Recognition, domain.QRAnalysis, string) error
	MergeProperties(context.Context, int64, int64) error
	Payments(context.Context) ([]domain.Payment, error)
	AddPayment(context.Context, domain.PaymentInput) (int64, error)
	VoidPayment(context.Context, int64, string) error
	AttachReceipt(context.Context, int64, string, []byte) error
	ReceiptBytes(context.Context, int64) (string, string, []byte, error)
}

// Service exposes local application operations. Native file dialogs are bound separately.
type Service struct {
	repo    repository
	watchMu sync.Mutex
	watcher importer.Watcher
}

func New(repo repository) *Service { return &Service{repo: repo} }

func (s *Service) Bootstrap() (domain.State, error) {
	if s.repo == nil {
		return domain.State{}, errors.New("Не удалось открыть локальную базу. Проверьте доступ к папке HomeBills и перезапустите приложение.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := s.repo.Preferences(ctx)
	if err != nil {
		return domain.State{}, errors.New("Не удалось прочитать локальные настройки")
	}
	return domain.State{Version: domain.Version, SchemaVersion: storage.SchemaVersion, Preferences: p, CurrentPeriod: time.Now().Format("2006-01")}, nil
}

func (s *Service) SavePreferences(p domain.Preferences) (domain.Preferences, error) {
	if err := p.Validate(); err != nil {
		return domain.Preferences{}, err
	}
	if s.repo == nil {
		return domain.Preferences{}, errors.New("Локальная база недоступна")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.SavePreferences(ctx, p); err != nil {
		return domain.Preferences{}, errors.New("Не удалось сохранить настройки")
	}
	return p, nil
}
